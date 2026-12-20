package dev.ondee.panel.net

import dev.ondee.panel.protocol.ProtocolCodec
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class UdpDiscoveryClientTest {
    private val validFp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

    @Test
    fun probeOnceAndContinuousScanReceiveAnnounce() {
        DatagramSocket(0, InetAddress.getByName("127.0.0.1")).use { server ->
            server.soTimeout = 2_000
            val port = server.localPort
            val serverThread =
                Thread {
                        val buf = ByteArray(512)
                        repeat(2) {
                            try {
                                val req = DatagramPacket(buf, buf.size)
                                server.receive(req)
                                val raw = String(req.data, req.offset, req.length, Charsets.UTF_8)
                                if (raw.contains("ondee.discover")) {
                                    val reply =
                                        """{"type":"ondee.announce","v":1,"host_id":"host-win","name":"ALIAXY-WIN10","os":"windows","port":9091,"fp":"$validFp"}"""
                                            .toByteArray(Charsets.UTF_8)
                                    server.send(
                                        DatagramPacket(reply, reply.size, req.address, req.port)
                                    )
                                }
                            } catch (_: Exception) {
                                return@Thread
                            }
                        }
                    }
                    .apply {
                        isDaemon = true
                        start()
                    }

            val client =
                UdpDiscoveryClient(
                    port = port,
                    explicitTargets = listOf(InetAddress.getByName("127.0.0.1")),
                )

            // 1. Single-shot probeOnce
            val found = client.probeOnce(timeoutMs = 800)
            assertEquals(1, found.size)
            assertEquals("host-win", found[0].hostId)
            assertEquals("ALIAXY-WIN10", found[0].name)
            assertEquals("127.0.0.1", found[0].address)
            assertEquals(validFp, found[0].fingerprint)

            // 2. Continuous scan
            val latch = CountDownLatch(1)
            val discoveredRef = AtomicReference<DiscoveredHost?>()
            client
                .startContinuousScan(intervalMs = 500L) { host ->
                    discoveredRef.set(host)
                    latch.countDown()
                }
                .use {
                    assertTrue(latch.await(2, TimeUnit.SECONDS))
                    assertEquals("host-win", discoveredRef.get()?.hostId)
                }

            serverThread.join(1_000)
            assertTrue(ProtocolCodec.encodeDiscover().contains("ondee.discover"))
        }
    }
}
