package dev.ondee.panel.net

import dev.ondee.panel.protocol.PairingCode
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.Certificate
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSession
import javax.net.ssl.SSLSocket
import javax.net.ssl.X509TrustManager

data class PinnedTlsConfig(
    val sslContext: SSLContext,
    val hostnameVerifier: HostnameVerifier,
    val expectedFingerprint: String,
)

data class CapturingTlsConfig(
    val sslContext: SSLContext,
    val hostnameVerifier: HostnameVerifier,
    private val capturedRef: AtomicReference<String?>,
) {
    val capturedFingerprint: String?
        get() = capturedRef.get()
}

object TlsPinning {
    private val secureRandom = SecureRandom()

    fun leafFingerprint(cert: Certificate): String = PairingCode.sha256Hex(cert.encoded)

    fun fingerprintsEqual(a: String, b: String): Boolean {
        val na = PairingCode.normalizeFingerprint(a)
        val nb = PairingCode.normalizeFingerprint(b)
        if (na.length != 64 || nb.length != 64) return false
        return MessageDigest.isEqual(
            na.toByteArray(Charsets.US_ASCII),
            nb.toByteArray(Charsets.US_ASCII),
        )
    }

    /**
     * Builds a strict leaf-certificate DER SHA-256 pinning SSLContext and HostnameVerifier.
     * Self-signed certs served over LAN IPs are accepted ONLY when the peer's leaf DER SHA-256
     * matches [expectedFingerprint].
     */
    fun createPinnedConfig(expectedFingerprint: String): PinnedTlsConfig {
        val normalized = PairingCode.normalizeFingerprint(expectedFingerprint)
        require(normalized.length == 64) { "Expected 64-char SHA-256 hex fingerprint" }

        val trustManager =
            object : X509TrustManager {
                override fun checkClientTrusted(
                    chain: Array<out X509Certificate>?,
                    authType: String?,
                ) {
                    throw CertificateException("Client certificates are not supported")
                }

                override fun checkServerTrusted(
                    chain: Array<out X509Certificate>?,
                    authType: String?,
                ) {
                    if (chain.isNullOrEmpty()) {
                        throw CertificateException("Server presented no certificate chain")
                    }
                    val actual = leafFingerprint(chain[0])
                    if (!fingerprintsEqual(actual, normalized)) {
                        throw CertificateException(
                            "TLS leaf fingerprint mismatch: expected=$normalized actual=$actual"
                        )
                    }
                }

                override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
            }

        val sslContext = SSLContext.getInstance("TLS")
        sslContext.init(null, arrayOf(trustManager), secureRandom)

        val verifier = HostnameVerifier { _, session ->
            verifySessionFingerprint(session, normalized)
        }

        return PinnedTlsConfig(
            sslContext = sslContext,
            hostnameVerifier = verifier,
            expectedFingerprint = normalized,
        )
    }

    /**
     * Used exclusively during manual IP:port initial /api/v1/pair/request so the client can capture
     * the peer's leaf certificate fingerprint and bind it into the 6-digit pairing code. Subsequent
     * /api/v1/pair/status polls MUST switch to [createPinnedConfig] with the captured fp.
     */
    fun createCapturingConfig(): CapturingTlsConfig {
        val capturedRef = AtomicReference<String?>(null)

        val trustManager =
            object : X509TrustManager {
                override fun checkClientTrusted(
                    chain: Array<out X509Certificate>?,
                    authType: String?,
                ) {
                    throw CertificateException("Client certificates are not supported")
                }

                override fun checkServerTrusted(
                    chain: Array<out X509Certificate>?,
                    authType: String?,
                ) {
                    if (chain.isNullOrEmpty()) {
                        throw CertificateException("Server presented no certificate chain")
                    }
                    val fp = leafFingerprint(chain[0])
                    if (fp.length != 64) {
                        throw CertificateException("Invalid leaf certificate fingerprint")
                    }
                    capturedRef.set(fp)
                }

                override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
            }

        val sslContext = SSLContext.getInstance("TLS")
        sslContext.init(null, arrayOf(trustManager), secureRandom)

        val verifier = HostnameVerifier { _, session ->
            val captured = capturedRef.get() ?: return@HostnameVerifier false
            verifySessionFingerprint(session, captured)
        }

        return CapturingTlsConfig(
            sslContext = sslContext,
            hostnameVerifier = verifier,
            capturedRef = capturedRef,
        )
    }

    fun verifySessionFingerprint(session: SSLSession, expectedFingerprint: String): Boolean {
        val certs =
            try {
                session.peerCertificates
            } catch (_: Exception) {
                return false
            }
        if (certs.isNullOrEmpty()) return false
        return fingerprintsEqual(leafFingerprint(certs[0]), expectedFingerprint)
    }

    fun configureTls12Plus(socket: SSLSocket) {
        val supported = socket.supportedProtocols.orEmpty()
        val allowed = supported.filter { it == "TLSv1.3" || it == "TLSv1.2" }
        if (allowed.isNotEmpty()) {
            socket.enabledProtocols = allowed.toTypedArray()
        }
    }
}
