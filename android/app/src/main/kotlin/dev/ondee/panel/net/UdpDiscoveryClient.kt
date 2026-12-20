package dev.ondee.panel.net

import dev.ondee.panel.protocol.ProtocolCodec
import dev.ondee.panel.protocol.ProtocolConstants
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.Inet4Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.SocketTimeoutException
import java.util.concurrent.atomic.AtomicBoolean

data class DiscoveredHost(
    val hostId: String,
    val name: String,
    val os: String,
    val address: String,
    val port: Int,
    val fingerprint: String,
    val seenAtMs: Long,
)

/**
 * Passive-server compatible UDP LAN discovery client (port 9092). Sends
 * {"type":"ondee.discover","v":1} probes and collects ondee.announce replies.
 */
class UdpDiscoveryClient(
    private val port: Int = ProtocolConstants.DEFAULT_DISCOVERY_PORT,
    private val explicitTargets: List<InetAddress>? = null,
) {
    /** Broadcasts a single discovery probe and collects all replies within [timeoutMs]. */
    fun probeOnce(timeoutMs: Int = 1_200): List<DiscoveredHost> {
        val found = LinkedHashMap<String, DiscoveredHost>()
        val probeBytes = ProtocolCodec.encodeDiscover().toByteArray(Charsets.UTF_8)
        val targets = explicitTargets ?: resolveBroadcastTargets()

        DatagramSocket().use { socket ->
            socket.broadcast = true
            socket.soTimeout = 250

            for (target in targets) {
                try {
                    socket.send(DatagramPacket(probeBytes, probeBytes.size, target, port))
                } catch (_: IOException) {
                    // Best-effort per interface.
                }
            }

            val deadline = System.currentTimeMillis() + timeoutMs
            val buf = ByteArray(1024)
            while (System.currentTimeMillis() < deadline) {
                val remaining = (deadline - System.currentTimeMillis()).toInt().coerceAtLeast(1)
                socket.soTimeout = remaining.coerceAtMost(250)
                val packet = DatagramPacket(buf, buf.size)
                try {
                    socket.receive(packet)
                } catch (_: SocketTimeoutException) {
                    continue
                } catch (_: IOException) {
                    break
                }
                val host = parsePacket(packet) ?: continue
                found[host.hostId] = host
            }
        }
        return found.values.toList()
    }

    /** Runs a cancellable discovery loop that re-broadcasts every [intervalMs] until stopped. */
    fun startContinuousScan(
        intervalMs: Long = 3_000L,
        onHostDiscovered: (DiscoveredHost) -> Unit,
    ): AutoCloseable {
        val running = AtomicBoolean(true)
        var activeSocket: DatagramSocket? = null

        val thread =
            Thread(
                    {
                        val probeBytes = ProtocolCodec.encodeDiscover().toByteArray(Charsets.UTF_8)
                        try {
                            DatagramSocket().use { socket ->
                                activeSocket = socket
                                socket.broadcast = true
                                socket.soTimeout = 400
                                val buf = ByteArray(1024)
                                var nextBroadcastAt = 0L

                                while (running.get()) {
                                    val now = System.currentTimeMillis()
                                    if (now >= nextBroadcastAt) {
                                        val targets = explicitTargets ?: resolveBroadcastTargets()
                                        for (target in targets) {
                                            try {
                                                socket.send(
                                                    DatagramPacket(
                                                        probeBytes,
                                                        probeBytes.size,
                                                        target,
                                                        port,
                                                    )
                                                )
                                            } catch (_: IOException) {}
                                        }
                                        nextBroadcastAt = now + intervalMs
                                    }

                                    val packet = DatagramPacket(buf, buf.size)
                                    try {
                                        socket.receive(packet)
                                        parsePacket(packet)?.let(onHostDiscovered)
                                    } catch (_: SocketTimeoutException) {
                                        // Loop to check running flag / next broadcast time.
                                    } catch (_: IOException) {
                                        if (!running.get()) break
                                    }
                                }
                            }
                        } catch (_: IOException) {
                            // Socket failed or closed.
                        }
                    },
                    "ondee-udp-discover",
                )
                .apply {
                    isDaemon = true
                    start()
                }

        return AutoCloseable {
            running.set(false)
            try {
                activeSocket?.close()
            } catch (_: Exception) {}
            thread.interrupt()
        }
    }

    private fun parsePacket(packet: DatagramPacket): DiscoveredHost? {
        val raw = String(packet.data, packet.offset, packet.length, Charsets.UTF_8)
        val announce = ProtocolCodec.decodeAnnounce(raw) ?: return null
        val address = packet.address?.hostAddress?.trim().orEmpty()
        if (address.isEmpty()) return null
        return DiscoveredHost(
            hostId = announce.hostId,
            name = announce.name,
            os = announce.os,
            address = address,
            port = announce.port,
            fingerprint = announce.fingerprint,
            seenAtMs = System.currentTimeMillis(),
        )
    }

    companion object {
        internal fun resolveBroadcastTargets(): List<InetAddress> {
            val targets = LinkedHashSet<InetAddress>()
            try {
                val ifaces = NetworkInterface.getNetworkInterfaces()
                while (ifaces != null && ifaces.hasMoreElements()) {
                    val iface = ifaces.nextElement()
                    if (!iface.isUp || iface.isLoopback) continue
                    for (ifaceAddr in iface.interfaceAddresses) {
                        val bcast = ifaceAddr.broadcast
                        if (bcast is Inet4Address) {
                            targets.add(bcast)
                        }
                    }
                }
            } catch (_: Exception) {}
            try {
                targets.add(InetAddress.getByName("255.255.255.255"))
            } catch (_: Exception) {}
            return targets.toList()
        }
    }
}
