package dev.ondee.panel.data

import android.content.Context
import android.content.SharedPreferences
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.model.PairedHostCodec
import java.util.UUID

/**
 * Lightweight SharedPreferences-backed store for paired hosts, active selection, stable device
 * UUID, and standby clock preferences.
 */
class HostRepository(context: Context) {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    @Synchronized
    fun getOrCreateDeviceId(): String {
        val existing = prefs.getString(KEY_DEVICE_ID, null)?.trim()
        if (!existing.isNullOrEmpty()) return existing
        val created = UUID.randomUUID().toString()
        prefs.edit().putString(KEY_DEVICE_ID, created).apply()
        return created
    }

    @Synchronized
    fun getHosts(): List<PairedHost> = PairedHostCodec.decodeList(prefs.getString(KEY_HOSTS, null))

    @Synchronized
    fun saveHosts(hosts: List<PairedHost>) {
        prefs.edit().putString(KEY_HOSTS, PairedHostCodec.encodeList(hosts)).apply()
    }

    @Synchronized
    fun upsertHost(host: PairedHost): List<PairedHost> {
        val current = getHosts().toMutableList()
        val idx = current.indexOfFirst { it.hostId == host.hostId }
        if (idx >= 0) {
            current[idx] = host
        } else {
            current.add(host)
        }
        saveHosts(current)
        return current
    }

    @Synchronized
    fun removeHost(hostId: String): List<PairedHost> {
        val updated = getHosts().filterNot { it.hostId == hostId }
        saveHosts(updated)
        if (getActiveHostId() == hostId) {
            setActiveHostId(updated.firstOrNull()?.hostId)
        }
        return updated
    }

    @Synchronized
    fun mergeDiscoveredEndpoint(
        hostId: String,
        fingerprint: String,
        address: String,
        port: Int,
        name: String,
        os: String,
        nowMs: Long = System.currentTimeMillis(),
    ): PairedHost? {
        val current = getHosts().toMutableList()
        val idx = current.indexOfFirst {
            it.hostId == hostId && it.fingerprint.equals(fingerprint, ignoreCase = true)
        }
        if (idx < 0) return null
        val updated =
            current[idx].withDiscoveredEndpoint(
                address = address,
                port = port,
                name = name,
                os = os,
                nowMs = nowMs,
            )
        if (updated != current[idx]) {
            current[idx] = updated
            saveHosts(current)
        }
        return updated
    }

    @Synchronized
    fun getActiveHostId(): String? =
        prefs.getString(KEY_ACTIVE_HOST_ID, null)?.trim()?.ifEmpty { null }

    @Synchronized
    fun setActiveHostId(hostId: String?) {
        prefs.edit().putString(KEY_ACTIVE_HOST_ID, hostId.orEmpty()).apply()
    }

    @Synchronized
    fun isKeepClockAlwaysOn(): Boolean = prefs.getBoolean(KEY_KEEP_CLOCK_ALWAYS_ON, false)

    @Synchronized
    fun setKeepClockAlwaysOn(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_KEEP_CLOCK_ALWAYS_ON, enabled).apply()
    }

    companion object {
        private const val PREFS_NAME = "ondee_panel_prefs"
        private const val KEY_DEVICE_ID = "device_id"
        private const val KEY_HOSTS = "paired_hosts_json"
        private const val KEY_ACTIVE_HOST_ID = "active_host_id"
        private const val KEY_KEEP_CLOCK_ALWAYS_ON = "keep_clock_always_on"
    }
}
