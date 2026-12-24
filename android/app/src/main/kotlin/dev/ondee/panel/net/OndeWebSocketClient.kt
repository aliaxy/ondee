package dev.ondee.panel.net

import java.io.BufferedInputStream
import java.io.BufferedOutputStream
import java.io.ByteArrayOutputStream
import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.net.InetSocketAddress
import java.net.Socket
import java.util.concurrent.atomic.AtomicBoolean
import javax.net.ssl.SSLHandshakeException
import javax.net.ssl.SSLSocket

class UnauthorizedWebSocketException(message: String) : IOException(message)

/**
 * Minimal RFC 6455 WSS client directly on top of a leaf-certificate-pinned [SSLSocket]. Runs its
 * blocking read loop on the caller-supplied thread; [sendText] and [close] are thread-safe.
 */
class OndeWebSocketClient(
    private val host: String,
    private val port: Int,
    private val fingerprint: String,
    private val token: String,
    private val appVersion: String = "",
    private val connectTimeoutMs: Int = 4_000,
    private val readTimeoutMs: Int = 40_000,
) {
    interface Listener {
        fun onOpen()

        fun onTextMessage(text: String)

        fun onClosed(reason: String)

        fun onFailure(error: Throwable)
    }

    private val writeLock = Any()
    private val closed = AtomicBoolean(false)

    @Volatile private var socket: SSLSocket? = null

    @Volatile private var output: BufferedOutputStream? = null

    /**
     * Connects, completes TLS pinning + HTTP/1.1 WebSocket Upgrade, notifies [Listener.onOpen], and
     * blocks in the RFC 6455 frame read loop until closed or an I/O error occurs.
     */
    fun connectAndRun(listener: Listener) {
        var opened = false
        try {
            val pinned = TlsPinning.createPinnedConfig(fingerprint)
            val rawSocket = Socket()
            rawSocket.connect(InetSocketAddress(host, port), connectTimeoutMs)
            val sslSocket =
                pinned.sslContext.socketFactory.createSocket(
                    rawSocket,
                    host,
                    port,
                    true,
                ) as SSLSocket
            TlsPinning.configureTls12Plus(sslSocket)
            sslSocket.soTimeout = connectTimeoutMs
            sslSocket.tcpNoDelay = true
            sslSocket.startHandshake()

            if (!TlsPinning.verifySessionFingerprint(sslSocket.session, fingerprint)) {
                sslSocket.close()
                throw SSLHandshakeException("Peer TLS leaf certificate fingerprint mismatch")
            }

            val input = BufferedInputStream(sslSocket.inputStream, 8192)
            val out = BufferedOutputStream(sslSocket.outputStream, 4096)
            performHandshake(input, out)

            sslSocket.soTimeout = readTimeoutMs
            this.socket = sslSocket
            this.output = out

            if (closed.get()) {
                closeSocketQuietly()
                return
            }

            opened = true
            listener.onOpen()
            readLoop(input, listener)
            if (closed.compareAndSet(false, true)) {
                listener.onClosed("normal")
            }
        } catch (t: Throwable) {
            if (!closed.get()) {
                closed.set(true)
                if (opened && t is EOFException) {
                    listener.onClosed("eof")
                } else {
                    listener.onFailure(t)
                }
            }
        } finally {
            closeSocketQuietly()
        }
    }

    fun sendText(text: String): Boolean {
        if (closed.get()) return false
        val payload = text.toByteArray(Charsets.UTF_8)
        return sendFrame(WebSocketFraming.OPCODE_TEXT, payload)
    }

    fun close() {
        if (!closed.compareAndSet(false, true)) return
        try {
            val out = output
            if (out != null) {
                synchronized(writeLock) {
                    WebSocketFraming.writeFrame(
                        out,
                        WebSocketFraming.OPCODE_CLOSE,
                        ByteArray(0),
                        mask = true,
                    )
                }
            }
        } catch (_: Exception) {
            // Best-effort close frame.
        } finally {
            closeSocketQuietly()
        }
    }

    private fun performHandshake(input: InputStream, out: BufferedOutputStream) {
        val wsKey = WebSocketFraming.generateWebSocketKey()
        val formattedHost = if (host.contains(':') && !host.startsWith('[')) "[$host]" else host
        val request =
            buildString(256) {
                append("GET /api/v1/ws HTTP/1.1\r\n")
                append("Host: ").append(formattedHost).append(':').append(port).append("\r\n")
                append("Upgrade: websocket\r\n")
                append("Connection: Upgrade\r\n")
                append("Authorization: Bearer ").append(token).append("\r\n")
                if (appVersion.isNotBlank()) {
                    append("X-Ondee-Version: ").append(appVersion.trim()).append("\r\n")
                }
                append("Sec-WebSocket-Key: ").append(wsKey).append("\r\n")
                append("Sec-WebSocket-Version: 13\r\n")
                append("\r\n")
            }
        out.write(request.toByteArray(Charsets.US_ASCII))
        out.flush()

        val statusLine =
            readHeaderLine(input) ?: throw EOFException("Empty response during WebSocket handshake")
        val statusCode = parseStatusCode(statusLine)
        if (statusCode == 401 || statusCode == 403) {
            throw UnauthorizedWebSocketException("WebSocket rejected: $statusLine")
        }
        if (statusCode != 101) {
            throw IOException("Unexpected WebSocket upgrade response: $statusLine")
        }

        val headers = HashMap<String, String>()
        var headerCount = 0
        while (true) {
            val line = readHeaderLine(input) ?: throw EOFException("Truncated WebSocket headers")
            if (line.isEmpty()) break
            headerCount++
            if (headerCount > MAX_RESPONSE_HEADERS) {
                throw IOException("Too many WebSocket upgrade headers")
            }
            val colon = line.indexOf(':')
            if (colon > 0) {
                val name = line.substring(0, colon).trim().lowercase()
                val value = line.substring(colon + 1).trim()
                headers[name] = value
            }
        }

        val expectedAccept = WebSocketFraming.computeAcceptKey(wsKey)
        val actualAccept = headers["sec-websocket-accept"]
        if (actualAccept != expectedAccept) {
            throw IOException("Invalid Sec-WebSocket-Accept header")
        }
    }

    private fun readLoop(input: InputStream, listener: Listener) {
        var textBuffer: ByteArrayOutputStream? = null

        while (!closed.get()) {
            val frame = WebSocketFraming.readFrame(input)
            when (frame.opcode) {
                WebSocketFraming.OPCODE_TEXT -> {
                    if (frame.fin && textBuffer == null) {
                        listener.onTextMessage(String(frame.payload, Charsets.UTF_8))
                    } else {
                        val buf = ByteArrayOutputStream(frame.payload.size * 2)
                        buf.write(frame.payload)
                        if (frame.fin) {
                            listener.onTextMessage(buf.toString(Charsets.UTF_8.name()))
                            textBuffer = null
                        } else {
                            textBuffer = buf
                        }
                    }
                }
                WebSocketFraming.OPCODE_CONTINUATION -> {
                    val buf = textBuffer ?: continue
                    if (
                        buf.size() + frame.payload.size > WebSocketFraming.DEFAULT_MAX_PAYLOAD_BYTES
                    ) {
                        throw IOException("Fragmented WebSocket message exceeded size limit")
                    }
                    buf.write(frame.payload)
                    if (frame.fin) {
                        listener.onTextMessage(buf.toString(Charsets.UTF_8.name()))
                        textBuffer = null
                    }
                }
                WebSocketFraming.OPCODE_PING -> {
                    sendFrame(WebSocketFraming.OPCODE_PONG, frame.payload)
                }
                WebSocketFraming.OPCODE_PONG -> {
                    // Keep-alive confirmed.
                }
                WebSocketFraming.OPCODE_CLOSE -> {
                    if (closed.compareAndSet(false, true)) {
                        try {
                            sendFrame(WebSocketFraming.OPCODE_CLOSE, ByteArray(0))
                        } catch (_: Exception) {}
                        listener.onClosed("server_close")
                    }
                    return
                }
                else -> {
                    // Ignore binary/reserved frames gracefully.
                }
            }
        }
    }

    private fun sendFrame(opcode: Int, payload: ByteArray): Boolean {
        val out = output ?: return false
        return try {
            synchronized(writeLock) {
                WebSocketFraming.writeFrame(out, opcode, payload, mask = true)
            }
            true
        } catch (_: IOException) {
            false
        }
    }

    private fun closeSocketQuietly() {
        val s = socket
        socket = null
        output = null
        try {
            s?.close()
        } catch (_: Exception) {}
    }

    private fun readHeaderLine(input: InputStream): String? {
        val buf = ByteArrayOutputStream(128)
        while (true) {
            val b = input.read()
            if (b < 0) {
                return if (buf.size() == 0) null else buf.toString(Charsets.US_ASCII.name())
            }
            if (b == '\n'.code) {
                val bytes = buf.toByteArray()
                val end =
                    if (bytes.isNotEmpty() && bytes[bytes.size - 1] == '\r'.code.toByte()) {
                        bytes.size - 1
                    } else {
                        bytes.size
                    }
                return String(bytes, 0, end, Charsets.US_ASCII)
            }
            if (buf.size() >= MAX_HEADER_LINE_BYTES) {
                throw IOException("HTTP header line too long")
            }
            buf.write(b)
        }
    }

    private fun parseStatusCode(statusLine: String): Int {
        val parts = statusLine.split(' ')
        if (parts.size < 2) return -1
        return parts[1].toIntOrNull() ?: -1
    }

    companion object {
        private const val MAX_HEADER_LINE_BYTES = 4096
        private const val MAX_RESPONSE_HEADERS = 64
    }
}
