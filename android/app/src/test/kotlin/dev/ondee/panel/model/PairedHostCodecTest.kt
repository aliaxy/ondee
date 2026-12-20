package dev.ondee.panel.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PairedHostCodecTest {
    private val fpA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    private val fpB = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

    @Test
    fun roundTripMultipleHosts() {
        val hosts =
            listOf(
                PairedHost(
                    hostId = "win-1",
                    name = "ALIAXY-WIN10",
                    os = "windows",
                    addresses = listOf("192.168.1.20", "100.64.0.2"),
                    port = 9091,
                    fingerprint = fpA,
                    token = "tok-win",
                    lastSeenEpochMs = 1_700_000_000_000L,
                ),
                PairedHost(
                    hostId = "mac-1",
                    name = "ALIAXY-MAC",
                    os = "darwin",
                    addresses = listOf("192.168.1.30"),
                    port = 9091,
                    fingerprint = fpB,
                    token = "tok-mac",
                    lastSeenEpochMs = 1_700_000_100_000L,
                ),
            )

        val encoded = PairedHostCodec.encodeList(hosts)
        val decoded = PairedHostCodec.decodeList(encoded)
        assertEquals(hosts, decoded)
    }

    @Test
    fun mergeDiscoveredEndpointMovesNewestAddressToFrontAndCapsCount() {
        var host =
            PairedHost(
                hostId = "win-1",
                name = "OLD",
                os = "windows",
                addresses = listOf("10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.4", "10.0.0.5"),
                port = 9091,
                fingerprint = fpA,
                token = "tok",
            )
        host =
            host.withDiscoveredEndpoint(address = "10.0.0.6", name = "ALIAXY-WIN10", nowMs = 5000L)
        assertEquals(
            listOf("10.0.0.6", "10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.4"),
            host.addresses,
        )
        assertEquals("ALIAXY-WIN10", host.name)
        assertEquals(5000L, host.lastSeenEpochMs)

        // Existing address moves to front without duplication.
        host = host.withDiscoveredEndpoint(address = "10.0.0.3", nowMs = 6000L)
        assertEquals(
            listOf("10.0.0.3", "10.0.0.6", "10.0.0.1", "10.0.0.2", "10.0.0.4"),
            host.addresses,
        )
    }

    @Test
    fun decodeListIgnoresCorruptAndInvalidEntries() {
        assertTrue(PairedHostCodec.decodeList(null).isEmpty())
        assertTrue(PairedHostCodec.decodeList("broken").isEmpty())
        val raw =
            """[
            {"host_id":"bad-fp","fp":"123","token":"t","addresses":["1.2.3.4"],"port":9091},
            {"host_id":"no-addr","fp":"$fpA","token":"t","addresses":[],"port":9091},
            {"host_id":"ok","name":"PC","os":"windows","fp":"$fpA","token":"tok","addresses":["192.168.1.5"],"port":9091}
        ]"""
        val decoded = PairedHostCodec.decodeList(raw)
        assertEquals(1, decoded.size)
        assertEquals("ok", decoded[0].hostId)
    }
}
