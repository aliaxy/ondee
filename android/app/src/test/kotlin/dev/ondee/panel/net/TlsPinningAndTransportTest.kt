package dev.ondee.panel.net

import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.protocol.PageState
import dev.ondee.panel.protocol.PairRequest
import dev.ondee.panel.protocol.PairStatus
import dev.ondee.panel.protocol.ServerMessage
import java.io.BufferedInputStream
import java.io.BufferedOutputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileInputStream
import java.io.InputStream
import java.security.KeyStore
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLHandshakeException
import javax.net.ssl.SSLServerSocket
import javax.net.ssl.SSLSocket
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class TlsPinningAndTransportTest {
    @get:Rule val tempFolder = TemporaryFolder()

    private lateinit var serverSocket: SSLServerSocket
    private lateinit var serverFp: String
    private lateinit var wrongFp: String
    private lateinit var acceptThread: Thread
    private val running = AtomicBoolean(true)

    private val expectedToken = "secret-bearer-token-32bytes"
    private val samplePng = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A)
    private val receivedWsClientMsgs = CopyOnWriteArrayList<String>()
    private val receivedWsPongPayload = AtomicReference<ByteArray?>()

    @Before
    fun setUp() {
        val keystoreFile = File(tempFolder.root, "ephemeral-p256.p12")
        val keytool = File(System.getProperty("java.home"), "bin/keytool").absolutePath
        val proc =
            ProcessBuilder(
                    keytool,
                    "-genkeypair",
                    "-alias",
                    "ondee-test",
                    "-keyalg",
                    "EC",
                    "-groupname",
                    "secp256r1",
                    "-sigalg",
                    "SHA256withECDSA",
                    "-dname",
                    "CN=ondee-test-host,O=ondee",
                    "-validity",
                    "1",
                    "-storetype",
                    "PKCS12",
                    "-keystore",
                    keystoreFile.absolutePath,
                    "-storepass",
                    "changeit",
                    "-keypass",
                    "changeit",
                )
                .redirectErrorStream(true)
                .start()
        val output = proc.inputStream.bufferedReader().readText()
        assertEquals("keytool failed: $output", 0, proc.waitFor())

        val ks = KeyStore.getInstance("PKCS12")
        FileInputStream(keystoreFile).use { ks.load(it, "changeit".toCharArray()) }
        val cert = ks.getCertificate("ondee-test")
        serverFp = TlsPinning.leafFingerprint(cert)
        wrongFp =
            if (serverFp.startsWith("0")) "1" + serverFp.substring(1)
            else "0" + serverFp.substring(1)

        val kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
        kmf.init(ks, "changeit".toCharArray())
        val serverCtx = SSLContext.getInstance("TLS")
        serverCtx.init(kmf.keyManagers, null, null)

        serverSocket = serverCtx.serverSocketFactory.createServerSocket(0) as SSLServerSocket
        acceptThread =
            Thread(::acceptLoop, "test-tls-server").apply {
                isDaemon = true
                start()
            }
    }

    @After
    fun tearDown() {
        running.set(false)
        try {
            serverSocket.close()
        } catch (_: Exception) {}
        acceptThread.join(1_000)
    }

    @Test
    fun apiClientPinsFingerprintRejectsMitmAndExecutesEndpoints() {
        val api = OndeApiClient(connectTimeoutMs = 2_000, readTimeoutMs = 2_000)
        val port = serverSocket.localPort

        // 1. Manual pairing captures leaf cert fingerprint.
        val manualPair =
            api.requestPairing(
                host = "127.0.0.1",
                port = port,
                expectedFingerprint = null,
                request = PairRequest("dev-lx04", "Xiaomi LX04", "client-nonce-12345"),
            )
        assertEquals(serverFp, manualPair.fingerprint)
        assertEquals("req-1", manualPair.response.requestId)
        assertEquals("srv-nonce-99", manualPair.response.serverNonce)

        // 2. UDP-pinned pairing succeeds with exact fp and rejects wrong fp.
        val pinnedPair =
            api.requestPairing(
                host = "127.0.0.1",
                port = port,
                expectedFingerprint = serverFp,
                request = PairRequest("dev-lx04", "Xiaomi LX04", "client-nonce-12345"),
            )
        assertEquals(serverFp, pinnedPair.fingerprint)

        try {
            api.requestPairing(
                host = "127.0.0.1",
                port = port,
                expectedFingerprint = wrongFp,
                request = PairRequest("dev-lx04", "Xiaomi LX04", "client-nonce-12345"),
            )
            fail("Expected SSLHandshakeException when fingerprint does not match")
        } catch (_: SSLHandshakeException) {
            // Expected
        }

        // 3. Poll pair status pinned to captured fp.
        val status = api.pollPairStatus("127.0.0.1", port, serverFp, "req-1")
        assertEquals(PairStatus.APPROVED, status.status)
        assertEquals(expectedToken, status.token)
        assertEquals("ALIAXY-WIN10", status.hostName)

        // 4. Authenticated action exec & icon fetch & TCP probe.
        val paired =
            PairedHost(
                hostId = "host-1",
                name = "ALIAXY-WIN10",
                os = "windows",
                addresses = listOf("127.0.0.1"),
                port = port,
                fingerprint = serverFp,
                token = expectedToken,
            )
        val exec = api.execAction(paired, "vscode")
        assertTrue(exec.ok)
        assertEquals("focused", exec.mode)

        val png = api.fetchIconPng(paired, "a1b2c3d4")
        assertNotNull(png)
        assertArrayEquals(samplePng, png)

        assertTrue(api.probeTcpReachable("127.0.0.1", port))
        assertFalse(api.probeTcpReachable("127.0.0.1", 1, timeoutMs = 200))
    }

    @Test
    fun webSocketClientRejectsWrongPinAndUnauthorizedToken() {
        val port = serverSocket.localPort

        // Wrong TLS fingerprint must fail before HTTP Upgrade.
        val pinErr = AtomicReference<Throwable?>()
        val pinLatch = CountDownLatch(1)
        val wrongPinClient = OndeWebSocketClient("127.0.0.1", port, wrongFp, expectedToken)
        Thread {
                wrongPinClient.connectAndRun(
                    object : OndeWebSocketClient.Listener {
                        override fun onOpen() {}

                        override fun onTextMessage(text: String) {}

                        override fun onClosed(reason: String) {
                            pinLatch.countDown()
                        }

                        override fun onFailure(error: Throwable) {
                            pinErr.set(error)
                            pinLatch.countDown()
                        }
                    }
                )
            }
            .start()
        assertTrue(pinLatch.await(3, TimeUnit.SECONDS))
        assertTrue(
            "Expected SSLHandshakeException, got ${pinErr.get()}",
            pinErr.get() is SSLHandshakeException,
        )

        // Wrong bearer token must surface UnauthorizedWebSocketException.
        val authErr = AtomicReference<Throwable?>()
        val authLatch = CountDownLatch(1)
        val badAuthClient = OndeWebSocketClient("127.0.0.1", port, serverFp, "revoked-token")
        Thread {
                badAuthClient.connectAndRun(
                    object : OndeWebSocketClient.Listener {
                        override fun onOpen() {}

                        override fun onTextMessage(text: String) {}

                        override fun onClosed(reason: String) {
                            authLatch.countDown()
                        }

                        override fun onFailure(error: Throwable) {
                            authErr.set(error)
                            authLatch.countDown()
                        }
                    }
                )
            }
            .start()
        assertTrue(authLatch.await(3, TimeUnit.SECONDS))
        assertTrue(
            "Expected UnauthorizedWebSocketException, got ${authErr.get()}",
            authErr.get() is UnauthorizedWebSocketException,
        )
    }

    @Test
    fun hostSessionManagerStreamsFramesHandlesFragmentationPingAndReportsPageState() {
        val port = serverSocket.localPort
        val host =
            PairedHost(
                hostId = "host-1",
                name = "ALIAXY-WIN10",
                os = "windows",
                addresses = listOf("127.0.0.1"),
                port = port,
                fingerprint = serverFp,
                token = expectedToken,
            )

        val connectedLatch = CountDownLatch(1)
        val messagesLatch = CountDownLatch(2)
        val receivedMessages = CopyOnWriteArrayList<ServerMessage>()

        val session =
            HostSessionManager(
                callback =
                    object : HostSessionManager.Callback {
                        override fun onConnecting(hostId: String) {}

                        override fun onConnected(hostId: String) {
                            connectedLatch.countDown()
                        }

                        override fun onDisconnected(
                            hostId: String,
                            unauthorized: Boolean,
                            reason: String,
                        ) {}

                        override fun onMessage(hostId: String, message: ServerMessage) {
                            receivedMessages.add(message)
                            messagesLatch.countDown()
                        }
                    },
                heartbeatIntervalMs = 60_000L,
                staleTimeoutMs = 120_000L,
            )

        try {
            // Start on LAUNCHER page so initial client.state must immediately report "launcher".
            session.connect(host, initialPage = PageState.LAUNCHER)
            assertTrue(connectedLatch.await(3, TimeUnit.SECONDS))
            assertTrue(messagesLatch.await(3, TimeUnit.SECONDS))

            assertTrue(
                receivedMessages.any {
                    it is ServerMessage.Layout && it.host.name == "ALIAXY-WIN10"
                }
            )
            assertTrue(
                receivedMessages.any {
                    it is ServerMessage.Frame && it.widgets.size == 1 && it.widgets[0].id == "cpu"
                }
            )

            // Verify RFC 6455 PING was automatically answered with PONG.
            val deadline = System.currentTimeMillis() + 2_000
            while (receivedWsPongPayload.get() == null && System.currentTimeMillis() < deadline) {
                Thread.sleep(20)
            }
            assertArrayEquals("hi".toByteArray(), receivedWsPongPayload.get())

            // Verify client.state = launcher was sent right after connect.
            val stateDeadline = System.currentTimeMillis() + 2_000
            while (receivedWsClientMsgs.isEmpty() && System.currentTimeMillis() < stateDeadline) {
                Thread.sleep(20)
            }
            assertTrue(
                receivedWsClientMsgs.any { it.contains("client.state") && it.contains("launcher") }
            )
        } finally {
            session.shutdown()
        }
    }

    private fun acceptLoop() {
        while (running.get()) {
            val socket =
                try {
                    serverSocket.accept() as SSLSocket
                } catch (_: Exception) {
                    break
                }
            Thread { handleClient(socket) }
                .apply {
                    isDaemon = true
                    start()
                }
        }
    }

    private fun handleClient(socket: SSLSocket) {
        socket.use { s ->
            try {
                s.startHandshake()
                val input = BufferedInputStream(s.inputStream)
                val out = BufferedOutputStream(s.outputStream)

                val reqLine = readLine(input) ?: return
                val parts = reqLine.split(' ')
                if (parts.size < 2) return
                val method = parts[0]
                val path = parts[1]

                val headers = HashMap<String, String>()
                while (true) {
                    val line = readLine(input) ?: return
                    if (line.isEmpty()) break
                    val idx = line.indexOf(':')
                    if (idx > 0) {
                        headers[line.substring(0, idx).trim().lowercase()] =
                            line.substring(idx + 1).trim()
                    }
                }

                val contentLen = headers["content-length"]?.toIntOrNull() ?: 0
                if (contentLen > 0) {
                    val body = ByteArray(contentLen)
                    var read = 0
                    while (read < contentLen) {
                        val n = input.read(body, read, contentLen - read)
                        if (n < 0) break
                        read += n
                    }
                }

                when {
                    method == "POST" && path == "/api/v1/pair/request" -> {
                        writeHttpJson(
                            out,
                            200,
                            """{"request_id":"req-1","server_nonce":"srv-nonce-99"}""",
                        )
                    }
                    method == "GET" && path.startsWith("/api/v1/pair/status") -> {
                        writeHttpJson(
                            out,
                            200,
                            """{"status":"approved","host_id":"host-1","host_name":"ALIAXY-WIN10","os":"windows","token":"$expectedToken"}""",
                        )
                    }
                    method == "POST" && path == "/api/v1/actions/exec" -> {
                        if (headers["authorization"] != "Bearer $expectedToken") {
                            writeHttpJson(out, 401, """{"error":"invalid bearer token"}""")
                        } else {
                            writeHttpJson(out, 200, """{"ok":true,"mode":"focused"}""")
                        }
                    }
                    method == "GET" && path == "/api/v1/icons/a1b2c3d4.png" -> {
                        if (headers["authorization"] != "Bearer $expectedToken") {
                            writeHttpJson(out, 401, """{"error":"invalid bearer token"}""")
                        } else {
                            val respHeaders =
                                "HTTP/1.1 200 OK\r\nContent-Type: image/png\r\nContent-Length: ${samplePng.size}\r\nConnection: close\r\n\r\n"
                            out.write(respHeaders.toByteArray(Charsets.US_ASCII))
                            out.write(samplePng)
                            out.flush()
                        }
                    }
                    method == "GET" && path == "/api/v1/ws" -> {
                        if (headers["authorization"] != "Bearer $expectedToken") {
                            writeHttpJson(out, 401, """{"error":"invalid bearer token"}""")
                            return
                        }
                        val key = headers["sec-websocket-key"] ?: return
                        val accept = WebSocketFraming.computeAcceptKey(key)
                        val upgrade =
                            "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: $accept\r\n\r\n"
                        out.write(upgrade.toByteArray(Charsets.US_ASCII))
                        out.flush()

                        // Send layout as normal text frame.
                        val layoutJson =
                            """{"type":"layout","rev":1,"host":{"id":"host-1","name":"ALIAXY-WIN10","os":"windows"},"actions":[]}"""
                        WebSocketFraming.writeFrame(
                            out,
                            WebSocketFraming.OPCODE_TEXT,
                            layoutJson.toByteArray(),
                            mask = false,
                        )

                        // Send RFC 6455 PING interleaved between fragmented frame parts.
                        val frameJson =
                            """{"type":"frame","rev":2,"ts":1734567890,"widgets":[{"id":"cpu","kind":"metric","label":"CPU","value":"42","unit":"%","progress":0.42,"level":"ok"}]}"""
                        val part1 = frameJson.substring(0, 35).toByteArray()
                        val part2 = frameJson.substring(35).toByteArray()
                        WebSocketFraming.writeFrame(
                            out,
                            WebSocketFraming.OPCODE_TEXT,
                            part1,
                            mask = false,
                            fin = false,
                        )
                        WebSocketFraming.writeFrame(
                            out,
                            WebSocketFraming.OPCODE_PING,
                            "hi".toByteArray(),
                            mask = false,
                            fin = true,
                        )
                        WebSocketFraming.writeFrame(
                            out,
                            WebSocketFraming.OPCODE_CONTINUATION,
                            part2,
                            mask = false,
                            fin = true,
                        )

                        // Read client frames (client.state + PONG).
                        s.soTimeout = 2_000
                        while (running.get()) {
                            val frame =
                                try {
                                    WebSocketFraming.readFrame(input)
                                } catch (_: Exception) {
                                    break
                                }
                            when (frame.opcode) {
                                WebSocketFraming.OPCODE_TEXT ->
                                    receivedWsClientMsgs.add(String(frame.payload, Charsets.UTF_8))
                                WebSocketFraming.OPCODE_PONG ->
                                    receivedWsPongPayload.set(frame.payload)
                                WebSocketFraming.OPCODE_CLOSE -> break
                            }
                        }
                    }
                    else -> writeHttpJson(out, 404, """{"error":"not found"}""")
                }
            } catch (_: Exception) {
                // Expected on rejected handshakes / disconnects.
            }
        }
    }

    private fun writeHttpJson(out: BufferedOutputStream, status: Int, json: String) {
        val bytes = json.toByteArray(Charsets.UTF_8)
        val header =
            "HTTP/1.1 $status OK\r\nContent-Type: application/json\r\nContent-Length: ${bytes.size}\r\nConnection: close\r\n\r\n"
        out.write(header.toByteArray(Charsets.US_ASCII))
        out.write(bytes)
        out.flush()
    }

    private fun readLine(input: InputStream): String? {
        val buf = ByteArrayOutputStream()
        while (true) {
            val b = input.read()
            if (b < 0) return if (buf.size() == 0) null else buf.toString(Charsets.US_ASCII.name())
            if (b == '\n'.code) {
                val arr = buf.toByteArray()
                val end =
                    if (arr.isNotEmpty() && arr[arr.size - 1] == '\r'.code.toByte()) arr.size - 1
                    else arr.size
                return String(arr, 0, end, Charsets.US_ASCII)
            }
            buf.write(b)
        }
    }
}
