package dev.ondee.panel.protocol

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PairingCodeTest {
    @Test
    fun deriveCodeMatchesGoServerGoldenVectors() {
        // Matches server/internal/pairing/manager_test.go TestDeriveCodeDeterministic
        val code1 =
            PairingCode.deriveCode(
                fp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
                clientNonce = "Y2xpZW50LW5vbmNlLTE2Yg",
                serverNonce = "c2VydmVyLW5vbmNlLTE2Yg",
            )
        assertEquals("494432", code1)

        // High-bit digest byte (0xd5 >= 0x80) verifies unsigned 32-bit big-endian arithmetic.
        val codeHighBit =
            PairingCode.deriveCode(
                fp = "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789",
                clientNonce = "clientA",
                serverNonce = "serverB",
            )
        assertEquals("349751", codeHighBit)
    }

    @Test
    fun formatCodeForDisplaySplitsIntoTwoGroups() {
        assertEquals("494 432", PairingCode.formatCodeForDisplay("494432"))
        assertEquals("000 007", PairingCode.formatCodeForDisplay("000007"))
    }

    @Test
    fun sha256HexAndNormalizeFingerprint() {
        val hex = PairingCode.sha256Hex("ondee".toByteArray(Charsets.UTF_8))
        assertEquals(64, hex.length)
        assertEquals(hex.lowercase(), hex)
        assertEquals(
            "0123456789abcdef",
            PairingCode.normalizeFingerprint("01:23:45:67:89:AB:CD:EF"),
        )
        assertEquals("", PairingCode.normalizeFingerprint("not-hex!"))
    }

    @Test
    fun generateNonceProducesUnpaddedBase64Url() {
        val n1 = PairingCode.generateNonce()
        val n2 = PairingCode.generateNonce()
        assertEquals(22, n1.length)
        assertTrue(n1.all { it.isLetterOrDigit() || it == '-' || it == '_' })
        assertNotEquals(n1, n2)
    }

    @Test
    fun parseHostPortHandlesIpv4Ipv6SchemeAndInvalidInputs() {
        assertEquals(HostEndpoint("192.168.1.10", 9091), PairingCode.parseHostPort("192.168.1.10"))
        assertEquals(
            HostEndpoint("192.168.1.10", 9443),
            PairingCode.parseHostPort("192.168.1.10:9443"),
        )
        assertEquals(
            HostEndpoint("100.64.0.5", 9091),
            PairingCode.parseHostPort("https://100.64.0.5:9091/api"),
        )
        assertEquals(HostEndpoint("::1", 9091), PairingCode.parseHostPort("[::1]"))
        assertEquals(HostEndpoint("::1", 8443), PairingCode.parseHostPort("[::1]:8443"))
        assertEquals(HostEndpoint("my-pc.local", 9091), PairingCode.parseHostPort("my-pc.local"))

        assertNull(PairingCode.parseHostPort(""))
        assertNull(PairingCode.parseHostPort("192.168.1.10:0"))
        assertNull(PairingCode.parseHostPort("192.168.1.10:70000"))
        assertNull(PairingCode.parseHostPort("192.168.1.10:abc"))
        assertNull(PairingCode.parseHostPort("[::1"))
    }
}
