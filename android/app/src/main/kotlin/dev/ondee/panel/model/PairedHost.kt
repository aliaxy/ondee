package dev.ondee.panel.model

import dev.ondee.panel.protocol.PairingCode
import dev.ondee.panel.protocol.ProtocolConstants
import org.json.JSONArray
import org.json.JSONObject

data class PairedHost(
    val hostId: String,
    val name: String,
    val os: String,
    val addresses: List<String>,
    val port: Int,
    val fingerprint: String,
    val token: String,
    val lastSeenEpochMs: Long = 0L,
) {
    val primaryAddress: String
        get() = addresses.firstOrNull().orEmpty()

    fun withDiscoveredEndpoint(
        address: String,
        port: Int = this.port,
        name: String = this.name,
        os: String = this.os,
        nowMs: Long = this.lastSeenEpochMs,
    ): PairedHost {
        val trimmed = address.trim()
        val updatedAddresses =
            if (trimmed.isEmpty()) {
                addresses
            } else {
                (listOf(trimmed) + addresses.filterNot { it == trimmed }).take(MAX_ADDRESSES)
            }
        return copy(
            name = name.trim().ifEmpty { this.name },
            os = os.trim().ifEmpty { this.os },
            addresses = updatedAddresses,
            port = if (port in 1..65535) port else this.port,
            lastSeenEpochMs = maxOf(this.lastSeenEpochMs, nowMs),
        )
    }

    companion object {
        const val MAX_ADDRESSES = 5
    }
}

object PairedHostCodec {
    fun encodeList(hosts: List<PairedHost>): String {
        val arr = JSONArray()
        for (h in hosts) {
            val addrArr = JSONArray()
            for (addr in h.addresses) {
                addrArr.put(addr)
            }
            arr.put(
                JSONObject()
                    .put("host_id", h.hostId)
                    .put("name", h.name)
                    .put("os", h.os)
                    .put("addresses", addrArr)
                    .put("port", h.port)
                    .put("fp", h.fingerprint)
                    .put("token", h.token)
                    .put("last_seen_ms", h.lastSeenEpochMs)
            )
        }
        return arr.toString()
    }

    fun decodeList(raw: String?): List<PairedHost> {
        if (raw.isNullOrBlank()) return emptyList()
        val arr =
            try {
                JSONArray(raw)
            } catch (_: Exception) {
                return emptyList()
            }
        val out = ArrayList<PairedHost>(arr.length())
        for (i in 0 until arr.length()) {
            val obj = arr.optJSONObject(i) ?: continue
            val hostId = obj.optString("host_id").trim()
            val fp = PairingCode.normalizeFingerprint(obj.optString("fp"))
            val token = obj.optString("token").trim()
            val port = obj.optInt("port", ProtocolConstants.DEFAULT_TLS_PORT)
            if (hostId.isEmpty() || fp.length != 64 || token.isEmpty() || port !in 1..65535) {
                continue
            }
            val addrArr = obj.optJSONArray("addresses")
            val addresses = ArrayList<String>()
            if (addrArr != null) {
                for (j in 0 until addrArr.length()) {
                    val a = addrArr.optString(j).trim()
                    if (a.isNotEmpty() && a !in addresses) {
                        addresses.add(a)
                    }
                }
            }
            if (addresses.isEmpty()) continue
            val name = obj.optString("name").trim().ifEmpty { hostId.take(8) }
            out.add(
                PairedHost(
                    hostId = hostId,
                    name = name,
                    os = obj.optString("os").trim(),
                    addresses = addresses.take(PairedHost.MAX_ADDRESSES),
                    port = port,
                    fingerprint = fp,
                    token = token,
                    lastSeenEpochMs = obj.optLong("last_seen_ms", 0L),
                )
            )
        }
        return out
    }
}
