package dev.ondee.panel.net

import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.protocol.ActionExecResponse
import dev.ondee.panel.protocol.LyricsPayload
import dev.ondee.panel.protocol.PairRequest
import dev.ondee.panel.protocol.PairResponse
import dev.ondee.panel.protocol.PairStatusResponse
import dev.ondee.panel.protocol.ProtocolCodec
import dev.ondee.panel.protocol.VolumeControlResponse
import dev.ondee.panel.protocol.decodeLyricsPayloadJson
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URL
import java.net.URLEncoder
import javax.net.ssl.HttpsURLConnection

data class PairStartResult(
    val response: PairResponse,
    val fingerprint: String,
)

class ApiException(
    val statusCode: Int,
    message: String,
) : IOException(message)

/**
 * Zero-dependency HTTPS client over Android's native HttpsURLConnection (Conscrypt/BoringSSL) with
 * strict leaf-certificate DER SHA-256 pinning.
 */
class OndeApiClient(
    private val connectTimeoutMs: Int = DEFAULT_CONNECT_TIMEOUT_MS,
    private val readTimeoutMs: Int = DEFAULT_READ_TIMEOUT_MS,
) {
    fun requestPairing(
        host: String,
        port: Int,
        expectedFingerprint: String?,
        request: PairRequest,
    ): PairStartResult {
        val url = buildUrl(host, port, "/api/v1/pair/request")
        val body = ProtocolCodec.encodePairRequest(request).toByteArray(Charsets.UTF_8)

        val conn = openBaseConnection(url, method = "POST")
        val capturedConfig: CapturingTlsConfig?
        if (expectedFingerprint != null) {
            val pinned = TlsPinning.createPinnedConfig(expectedFingerprint)
            conn.sslSocketFactory = pinned.sslContext.socketFactory
            conn.hostnameVerifier = pinned.hostnameVerifier
            capturedConfig = null
        } else {
            val capturing = TlsPinning.createCapturingConfig()
            conn.sslSocketFactory = capturing.sslContext.socketFactory
            conn.hostnameVerifier = capturing.hostnameVerifier
            capturedConfig = capturing
        }

        try {
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
            conn.doOutput = true
            conn.outputStream.use { it.write(body) }

            val code = conn.responseCode
            val respText = readResponseText(conn, code)
            if (code !in 200..299) {
                throw ApiException(code, extractErrorMessage(respText, "HTTP $code"))
            }
            val parsed =
                ProtocolCodec.decodePairResponse(respText)
                    ?: throw IOException("Malformed pair response")
            val fp =
                expectedFingerprint
                    ?: capturedConfig?.capturedFingerprint
                    ?: throw IOException("Missing peer TLS fingerprint")
            return PairStartResult(response = parsed, fingerprint = fp)
        } finally {
            conn.disconnect()
        }
    }

    fun pollPairStatus(
        host: String,
        port: Int,
        fingerprint: String,
        requestId: String,
    ): PairStatusResponse {
        val encodedId = URLEncoder.encode(requestId, "UTF-8")
        val url = buildUrl(host, port, "/api/v1/pair/status?request_id=$encodedId")
        val conn =
            openPinnedConnection(url, method = "GET", fingerprint = fingerprint, token = null)
        try {
            val code = conn.responseCode
            val respText = readResponseText(conn, code)
            if (code !in 200..299) {
                throw ApiException(code, extractErrorMessage(respText, "HTTP $code"))
            }
            return ProtocolCodec.decodePairStatus(respText)
                ?: throw IOException("Malformed pair status response")
        } finally {
            conn.disconnect()
        }
    }

    fun execAction(host: PairedHost, actionId: String): ActionExecResponse {
        var lastError: IOException? = null
        val payload = ProtocolCodec.encodeActionExec(actionId).toByteArray(Charsets.UTF_8)

        for (address in host.addresses) {
            val url = buildUrl(address, host.port, "/api/v1/actions/exec")
            val conn =
                openPinnedConnection(
                    url,
                    method = "POST",
                    fingerprint = host.fingerprint,
                    token = host.token,
                )
            try {
                conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                conn.doOutput = true
                conn.outputStream.use { it.write(payload) }

                val code = conn.responseCode
                val respText = readResponseText(conn, code)
                val parsed = ProtocolCodec.decodeActionExec(respText)
                if (parsed != null) {
                    return parsed
                }
                if (code !in 200..299) {
                    return ActionExecResponse(
                        ok = false,
                        error = extractErrorMessage(respText, "HTTP $code"),
                    )
                }
                return ActionExecResponse(ok = false, error = "Malformed response")
            } catch (e: IOException) {
                lastError = e
            } finally {
                conn.disconnect()
            }
        }
        throw lastError ?: IOException("No addresses configured for host ${host.name}")
    }

    fun controlVolume(
        host: PairedHost,
        op: String,
        step: Int? = null,
        level: Int? = null,
    ): VolumeControlResponse {
        var lastError: IOException? = null
        val payload = ProtocolCodec.encodeVolumeControl(op, step, level).toByteArray(Charsets.UTF_8)

        for (address in host.addresses) {
            val url = buildUrl(address, host.port, "/api/v1/system/volume")
            val conn =
                openPinnedConnection(
                    url,
                    method = "POST",
                    fingerprint = host.fingerprint,
                    token = host.token,
                )
            try {
                conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                conn.doOutput = true
                conn.outputStream.use { it.write(payload) }

                val code = conn.responseCode
                val respText = readResponseText(conn, code)
                val parsed = ProtocolCodec.decodeVolumeControl(respText)
                if (parsed != null) {
                    return parsed
                }
                if (code !in 200..299) {
                    return VolumeControlResponse(
                        ok = false,
                        error = extractErrorMessage(respText, "HTTP $code"),
                    )
                }
                return VolumeControlResponse(ok = false, error = "Malformed response")
            } catch (e: IOException) {
                lastError = e
            } finally {
                conn.disconnect()
            }
        }
        throw lastError ?: IOException("No addresses configured for host ${host.name}")
    }

    fun fetchIconPng(host: PairedHost, iconHash: String): ByteArray? =
        fetchPinnedBytes(host, "/api/v1/icons/$iconHash.png", iconHash, MAX_ICON_BYTES)

    fun fetchMediaArtJpg(host: PairedHost, artHash: String): ByteArray? =
        fetchPinnedBytes(host, "/api/v1/media/art/$artHash.jpg", artHash, MAX_ART_BYTES)

    fun fetchMediaLyrics(host: PairedHost, lyricsHash: String): LyricsPayload? {
        val raw =
            fetchPinnedBytes(
                host,
                "/api/v1/media/lyrics/$lyricsHash.json",
                lyricsHash,
                MAX_LYRICS_BYTES,
            ) ?: return null
        return decodeLyricsPayloadJson(raw.toString(Charsets.UTF_8))
    }

    fun fetchPhotoJpg(host: PairedHost, photoHash: String): ByteArray? =
        fetchPinnedBytes(host, "/api/v1/photos/$photoHash.jpg", photoHash, MAX_PHOTO_BYTES)

    fun controlMedia(host: PairedHost, op: String): Boolean =
        postPinnedJson(host, "/api/v1/media/control", ProtocolCodec.encodeMediaControl(op))

    fun markNotificationRead(host: PairedHost, id: String? = null, all: Boolean = false): Boolean =
        postPinnedJson(
            host,
            "/api/v1/notifications/read",
            ProtocolCodec.encodeNotificationRead(id, all),
        )

    fun clearNotifications(host: PairedHost, id: String? = null): Boolean =
        postPinnedJson(
            host,
            "/api/v1/notifications/clear",
            ProtocolCodec.encodeNotificationClear(id),
        )

    fun toggleNoteChecklist(host: PairedHost, cardId: String, lineIndex: Int): Boolean =
        postPinnedJson(
            host,
            "/api/v1/notes/toggle",
            ProtocolCodec.encodeNoteToggle(cardId, lineIndex),
        )

    private fun postPinnedJson(host: PairedHost, path: String, jsonBody: String): Boolean {
        val payload = jsonBody.toByteArray(Charsets.UTF_8)
        for (address in host.addresses) {
            val url = buildUrl(address, host.port, path)
            val conn =
                openPinnedConnection(
                    url,
                    method = "POST",
                    fingerprint = host.fingerprint,
                    token = host.token,
                )
            try {
                conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                conn.doOutput = true
                conn.outputStream.use { it.write(payload) }
                val code = conn.responseCode
                readResponseText(conn, code)
                return code in 200..299
            } catch (_: IOException) {
                // Try next address.
            } finally {
                conn.disconnect()
            }
        }
        return false
    }

    private fun fetchPinnedBytes(
        host: PairedHost,
        path: String,
        hash: String,
        maxBytes: Int,
    ): ByteArray? {
        if (!isSafeIconHash(hash)) return null
        for (address in host.addresses) {
            val url = buildUrl(address, host.port, path)
            val conn =
                openPinnedConnection(
                    url,
                    method = "GET",
                    fingerprint = host.fingerprint,
                    token = host.token,
                )
            try {
                val code = conn.responseCode
                if (code == 404) return null
                if (code !in 200..299) {
                    throw ApiException(code, "Binary fetch failed: HTTP $code")
                }
                return conn.inputStream.use { readBoundedBytes(it, maxBytes) }
            } catch (_: IOException) {
                // Try next address if available.
            } finally {
                conn.disconnect()
            }
        }
        return null
    }

    fun probeTcpReachable(
        address: String,
        port: Int,
        timeoutMs: Int = DEFAULT_PROBE_TIMEOUT_MS,
    ): Boolean =
        try {
            Socket().use { socket ->
                socket.connect(InetSocketAddress(address, port), timeoutMs)
                true
            }
        } catch (_: IOException) {
            false
        }

    private fun openPinnedConnection(
        url: URL,
        method: String,
        fingerprint: String,
        token: String?,
    ): HttpsURLConnection {
        val conn = openBaseConnection(url, method)
        val pinned = TlsPinning.createPinnedConfig(fingerprint)
        conn.sslSocketFactory = pinned.sslContext.socketFactory
        conn.hostnameVerifier = pinned.hostnameVerifier
        if (!token.isNullOrEmpty()) {
            conn.setRequestProperty("Authorization", "Bearer $token")
        }
        return conn
    }

    private fun openBaseConnection(url: URL, method: String): HttpsURLConnection {
        val conn = url.openConnection() as HttpsURLConnection
        conn.requestMethod = method
        conn.connectTimeout = connectTimeoutMs
        conn.readTimeout = readTimeoutMs
        conn.useCaches = false
        conn.instanceFollowRedirects = false
        conn.setRequestProperty("Accept", "application/json")
        return conn
    }

    private fun readResponseText(conn: HttpsURLConnection, statusCode: Int): String {
        val stream = if (statusCode in 200..299) conn.inputStream else conn.errorStream
        if (stream == null) return ""
        return stream.use { String(readBoundedBytes(it, MAX_JSON_BYTES), Charsets.UTF_8) }
    }

    private fun readBoundedBytes(input: InputStream, maxBytes: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buf = ByteArray(4096)
        var total = 0
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            total += n
            if (total > maxBytes) {
                throw IOException("Response exceeded max limit of $maxBytes bytes")
            }
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    private fun extractErrorMessage(body: String, fallback: String): String {
        return try {
            val err = org.json.JSONObject(body).optString("error").trim()
            err.ifEmpty { fallback }
        } catch (_: Exception) {
            fallback
        }
    }

    private fun buildUrl(host: String, port: Int, path: String): URL {
        val formattedHost = if (host.contains(':') && !host.startsWith('[')) "[$host]" else host
        return URL("https://$formattedHost:$port$path")
    }

    private fun isSafeIconHash(hash: String): Boolean =
        hash.length in 6..128 &&
            hash.all {
                it in '0'..'9' || it in 'a'..'f' || it in 'A'..'F' || it == '_' || it == '-'
            }

    companion object {
        const val DEFAULT_CONNECT_TIMEOUT_MS = 4_000
        const val DEFAULT_READ_TIMEOUT_MS = 5_000
        const val DEFAULT_PROBE_TIMEOUT_MS = 1_500
        private const val MAX_JSON_BYTES = 128 * 1024
        private const val MAX_ICON_BYTES = 256 * 1024
        private const val MAX_ART_BYTES = 256 * 1024
        private const val MAX_LYRICS_BYTES = 128 * 1024
        private const val MAX_PHOTO_BYTES = 512 * 1024
    }
}
