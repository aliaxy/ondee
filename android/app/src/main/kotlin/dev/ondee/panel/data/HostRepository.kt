package dev.ondee.panel.data

import android.content.Context
import android.content.SharedPreferences
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.model.PairedHostCodec
import dev.ondee.panel.protocol.ProtocolCodec
import dev.ondee.panel.protocol.StandbySettings
import dev.ondee.panel.protocol.WeatherInfo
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
        prefs
            .edit()
            .remove(weatherKey(hostId))
            .remove(standbyKey(hostId))
            .remove(standbyStyleOverrideKey(hostId))
            .remove(themeKey(hostId))
            .apply()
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

    @Synchronized
    fun saveWeather(hostId: String, info: WeatherInfo) {
        if (hostId.isBlank()) return
        prefs.edit().putString(weatherKey(hostId), ProtocolCodec.encodeWeatherInfo(info)).apply()
    }

    @Synchronized
    fun getFreshWeather(
        hostId: String?,
        nowEpochSec: Long = System.currentTimeMillis() / 1000L,
        maxAgeSec: Long = WEATHER_CACHE_TTL_SEC,
    ): WeatherInfo? {
        if (hostId.isNullOrBlank()) return null
        val cached =
            ProtocolCodec.decodeWeatherInfoJson(prefs.getString(weatherKey(hostId), null))
                ?: return null
        return if (isWeatherFresh(cached.fetchedAt, nowEpochSec, maxAgeSec)) cached else null
    }

    @Synchronized
    fun saveStandbySettings(hostId: String, settings: StandbySettings) {
        if (hostId.isBlank()) return
        prefs
            .edit()
            .putString(standbyKey(hostId), ProtocolCodec.encodeStandbySettings(settings))
            .apply()
    }

    @Synchronized
    fun getStandbySettings(hostId: String?): StandbySettings {
        if (hostId.isNullOrBlank()) return StandbySettings()
        return ProtocolCodec.decodeStandbySettingsJson(prefs.getString(standbyKey(hostId), null))
            ?: StandbySettings()
    }

    @Synchronized
    fun getLocalStandbyStyle(hostId: String?): String? {
        if (hostId.isNullOrBlank()) return null
        return prefs.getString(standbyStyleOverrideKey(hostId), null)?.trim()?.ifEmpty { null }
    }

    @Synchronized
    fun setLocalStandbyStyle(hostId: String, style: String?) {
        if (hostId.isBlank()) return
        val editor = prefs.edit()
        if (style.isNullOrBlank()) {
            editor.remove(standbyStyleOverrideKey(hostId))
        } else {
            editor.putString(standbyStyleOverrideKey(hostId), style.trim().lowercase())
        }
        editor.apply()
    }

    @Synchronized
    fun getEffectiveStandbyStyle(hostId: String?): String =
        getLocalStandbyStyle(hostId) ?: getStandbySettings(hostId).style

    @Synchronized
    fun savePanelTheme(hostId: String, themeId: String) {
        if (hostId.isBlank()) return
        val clean = themeId.trim().lowercase()
        if (clean.isEmpty()) return
        prefs.edit().putString(themeKey(hostId), clean).apply()
    }

    @Synchronized
    fun getPanelTheme(hostId: String?): String {
        if (hostId.isNullOrBlank()) return "lueur"
        return prefs.getString(themeKey(hostId), null)?.trim()?.lowercase()?.ifEmpty { "lueur" }
            ?: "lueur"
    }

    private fun weatherKey(hostId: String): String = "weather_cache_$hostId"

    private fun standbyKey(hostId: String): String = "standby_cfg_$hostId"

    private fun standbyStyleOverrideKey(hostId: String): String = "standby_style_override_$hostId"

    private fun themeKey(hostId: String): String = "panel_theme_$hostId"

    companion object {
        const val WEATHER_CACHE_TTL_SEC = 3L * 3600L

        private const val PREFS_NAME = "ondee_panel_prefs"
        private const val KEY_DEVICE_ID = "device_id"
        private const val KEY_HOSTS = "paired_hosts_json"
        private const val KEY_ACTIVE_HOST_ID = "active_host_id"
        private const val KEY_KEEP_CLOCK_ALWAYS_ON = "keep_clock_always_on"

        fun isWeatherFresh(
            fetchedAtEpochSec: Long,
            nowEpochSec: Long,
            maxAgeSec: Long = WEATHER_CACHE_TTL_SEC,
        ): Boolean {
            if (fetchedAtEpochSec <= 0L) return false
            val age = nowEpochSec - fetchedAtEpochSec
            return age in 0L..maxAgeSec
        }
    }
}
