package dev.ondee.panel.protocol

import org.json.JSONArray
import org.json.JSONObject

internal fun decodeWeatherHours(arr: JSONArray?): List<WeatherHour> {
    if (arr == null || arr.length() == 0) return emptyList()
    val limit = arr.length().coerceAtMost(8)
    val out = ArrayList<WeatherHour>(limit)
    for (i in 0 until limit) {
        val it = arr.optJSONObject(i) ?: continue
        val t = it.optDouble("temp", Double.NaN)
        if (!t.isFinite()) continue
        out.add(
            WeatherHour(
                time = it.optString("time").trim(),
                temp = t,
                icon = it.optString("icon").trim().ifEmpty { "cloud" },
                pop = it.optInt("pop", 0).coerceIn(0, 100),
            )
        )
    }
    return out
}

internal fun decodeWeatherDays(arr: JSONArray?): List<WeatherDay> {
    if (arr == null || arr.length() == 0) return emptyList()
    val limit = arr.length().coerceAtMost(7)
    val out = ArrayList<WeatherDay>(limit)
    for (i in 0 until limit) {
        val it = arr.optJSONObject(i) ?: continue
        val hi = it.optDouble("hi", Double.NaN)
        val lo = it.optDouble("lo", Double.NaN)
        if (!hi.isFinite() || !lo.isFinite()) continue
        out.add(
            WeatherDay(
                date = it.optString("date").trim(),
                hi = hi,
                lo = lo,
                icon = it.optString("icon").trim().ifEmpty { "cloud" },
                pop = it.optInt("pop", 0).coerceIn(0, 100),
            )
        )
    }
    return out
}

internal fun decodeKVItems(arr: JSONArray?): List<KVItem> {
    if (arr == null || arr.length() == 0) return emptyList()
    val limit = arr.length().coerceAtMost(12)
    val out = ArrayList<KVItem>(limit)
    for (i in 0 until limit) {
        val item = arr.optJSONObject(i) ?: continue
        val k = item.optString("key").trim()
        val v = item.optString("value").trim()
        if (k.isEmpty() || v.isEmpty()) continue
        out.add(KVItem(key = k, value = v, color = item.optString("color").trim()))
    }
    return out
}

internal fun decodeMediaInfoExt(obj: JSONObject?): MediaInfo? {
    if (obj == null) return null
    return MediaInfo(
        playing = obj.optBoolean("playing", false),
        positionMs = obj.optLong("position_ms", 0L).coerceAtLeast(0L),
        durationMs = obj.optLong("duration_ms", 0L).coerceAtLeast(0L),
        updatedAtMs = obj.optLong("updated_at_ms", 0L).coerceAtLeast(0L),
        art = obj.optString("art").trim(),
        canControl = obj.optBoolean("can_control", true),
        showLyrics = obj.optBoolean("show_lyrics", false),
        lyricsHash = obj.optString("lyrics_hash").trim(),
    )
}

internal fun decodeLyricsPayloadJson(raw: String?): LyricsPayload? {
    if (raw.isNullOrBlank()) return null
    val obj =
        try {
            JSONObject(raw)
        } catch (_: Exception) {
            return null
        }
    val hash = obj.optString("hash").trim()
    val synced = obj.optBoolean("synced", false)
    val arr = obj.optJSONArray("lines")
    val lines = ArrayList<LyricLine>(arr?.length() ?: 0)
    if (arr != null) {
        val limit = arr.length().coerceAtMost(400)
        for (i in 0 until limit) {
            val item = arr.optJSONObject(i) ?: continue
            val text = item.optString("text").trim()
            if (text.isEmpty()) continue
            lines.add(
                LyricLine(timeMs = item.optLong("time_ms", 0L).coerceAtLeast(0L), text = text)
            )
        }
    }
    return LyricsPayload(
        hash = hash,
        title = obj.optString("title").trim(),
        artist = obj.optString("artist").trim(),
        synced = synced,
        lines = lines,
    )
}
