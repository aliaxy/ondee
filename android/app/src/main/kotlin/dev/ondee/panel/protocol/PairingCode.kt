package dev.ondee.panel.protocol

import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import java.util.Locale

data class HostEndpoint(
    val host: String,
    val port: Int,
)

object PairingCode {
    private val secureRandom = SecureRandom()
    private val hexChars = "0123456789abcdef".toCharArray()

    /**
     * Computes the 6-digit pairing confirmation code matching server/internal/pairing/manager.go:
     * digest = SHA256(fp || "|" || client_nonce || "|" || server_nonce) code = format("%06d",
     * uint32_be(digest[0:4]) % 1_000_000)
     */
    fun deriveCode(fp: String, clientNonce: String, serverNonce: String): String {
        val input = "${normalizeFingerprint(fp)}|$clientNonce|$serverNonce"
        val digest = MessageDigest.getInstance("SHA-256").digest(input.toByteArray(Charsets.UTF_8))
        val u32 =
            ((digest[0].toLong() and 0xFFL) shl 24) or
                ((digest[1].toLong() and 0xFFL) shl 16) or
                ((digest[2].toLong() and 0xFFL) shl 8) or
                (digest[3].toLong() and 0xFFL)
        return String.format(Locale.US, "%06d", u32 % 1_000_000L)
    }

    fun formatCodeForDisplay(code: String): String =
        if (code.length == 6) "${code.substring(0, 3)} ${code.substring(3)}" else code

    fun sha256Hex(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
        val out = CharArray(digest.size * 2)
        for (i in digest.indices) {
            val v = digest[i].toInt() and 0xFF
            out[i * 2] = hexChars[v ushr 4]
            out[i * 2 + 1] = hexChars[v and 0x0F]
        }
        return String(out)
    }

    fun normalizeFingerprint(fp: String): String =
        buildString(64) {
            for (ch in fp) {
                when {
                    ch in '0'..'9' || ch in 'a'..'f' -> append(ch)
                    ch in 'A'..'F' -> append(ch.lowercaseChar())
                    ch == ':' || ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' -> Unit
                    else -> return ""
                }
            }
        }

    fun generateNonce(byteCount: Int = 16): String {
        val bytes = ByteArray(byteCount)
        secureRandom.nextBytes(bytes)
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)
    }

    fun parseHostPort(
        raw: String,
        defaultPort: Int = ProtocolConstants.DEFAULT_TLS_PORT,
    ): HostEndpoint? {
        var s = raw.trim()
        if (s.isEmpty()) return null
        for (prefix in listOf("https://", "http://", "wss://", "ws://")) {
            if (s.startsWith(prefix, ignoreCase = true)) {
                s = s.substring(prefix.length)
                break
            }
        }
        val slashIdx = s.indexOf('/')
        if (slashIdx >= 0) {
            s = s.substring(0, slashIdx)
        }
        s = s.trim()
        if (s.isEmpty()) return null

        val host: String
        val port: Int
        if (s.startsWith("[")) {
            val closeIdx = s.indexOf(']')
            if (closeIdx <= 1) return null
            host = s.substring(1, closeIdx).trim()
            val rest = s.substring(closeIdx + 1)
            port =
                when {
                    rest.isEmpty() -> defaultPort
                    rest.startsWith(":") -> rest.substring(1).toIntOrNull() ?: return null
                    else -> return null
                }
        } else {
            val firstColon = s.indexOf(':')
            val lastColon = s.lastIndexOf(':')
            if (firstColon >= 0 && firstColon == lastColon) {
                host = s.substring(0, firstColon).trim()
                port = s.substring(firstColon + 1).trim().toIntOrNull() ?: return null
            } else if (firstColon < 0) {
                host = s
                port = defaultPort
            } else {
                // Unbracketed IPv6 literal with no explicit port.
                host = s
                port = defaultPort
            }
        }

        if (host.isEmpty() || host.any(Char::isWhitespace) || port !in 1..65535) return null
        return HostEndpoint(host = host, port = port)
    }
}
