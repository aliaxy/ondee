package dev.ondee.panel.protocol

import org.json.JSONArray
import org.json.JSONObject

object ProtocolCodec {
    fun encodeDiscover(): String =
        JSONObject().put("type", "ondee.discover").put("v", ProtocolConstants.VERSION).toString()

    fun decodeAnnounce(raw: String): AnnounceMessage? {
        val obj = parseObject(raw) ?: return null
        if (obj.optString("type") != "ondee.announce") return null
        val version = obj.optInt("v", -1)
        if (version != ProtocolConstants.VERSION) return null
        val hostId = obj.optString("host_id").trim()
        val fp = PairingCode.normalizeFingerprint(obj.optString("fp"))
        val port = obj.optInt("port", ProtocolConstants.DEFAULT_TLS_PORT)
        if (hostId.isEmpty() || fp.length != 64 || port !in 1..65535) return null
        val name = obj.optString("name").trim().ifEmpty { hostId.take(8) }
        val os = obj.optString("os").trim()
        return AnnounceMessage(
            version = version,
            hostId = hostId,
            name = name,
            os = os,
            port = port,
            fingerprint = fp,
        )
    }

    fun encodePairRequest(req: PairRequest): String =
        JSONObject()
            .put("device_id", req.deviceId)
            .put("device_name", req.deviceName)
            .put("client_nonce", req.clientNonce)
            .toString()

    fun decodePairResponse(raw: String): PairResponse? {
        val obj = parseObject(raw) ?: return null
        val requestId = obj.optString("request_id").trim()
        val serverNonce = obj.optString("server_nonce").trim()
        if (requestId.isEmpty() || serverNonce.isEmpty()) return null
        return PairResponse(requestId = requestId, serverNonce = serverNonce)
    }

    fun decodePairStatus(raw: String): PairStatusResponse? {
        val obj = parseObject(raw) ?: return null
        val status = PairStatus.fromWire(obj.optString("status").trim()) ?: return null
        return PairStatusResponse(
            status = status,
            hostId = obj.optString("host_id").trim(),
            hostName = obj.optString("host_name").trim(),
            os = obj.optString("os").trim(),
            token = obj.optString("token").trim(),
        )
    }

    fun encodeActionExec(actionId: String): String =
        JSONObject().put("action_id", actionId).toString()

    fun decodeActionExec(raw: String): ActionExecResponse? {
        val obj = parseObject(raw) ?: return null
        if (!obj.has("ok")) return null
        return ActionExecResponse(
            ok = obj.optBoolean("ok", false),
            mode = obj.optString("mode").trim(),
            error = obj.optString("error").trim(),
        )
    }

    fun encodeVolumeControl(op: String, step: Int? = null, level: Int? = null): String {
        val obj = JSONObject().put("op", op)
        if (step != null) obj.put("step", step)
        if (level != null) obj.put("level", level)
        return obj.toString()
    }

    fun decodeVolumeControl(raw: String): VolumeControlResponse? {
        val obj = parseObject(raw) ?: return null
        if (!obj.has("ok")) return null
        return VolumeControlResponse(
            ok = obj.optBoolean("ok", false),
            volume = obj.optInt("volume", 0).coerceIn(0, 100),
            muted = obj.optBoolean("muted", false),
            available = obj.optBoolean("available", false),
            error = obj.optString("error").trim(),
        )
    }

    fun encodeClientState(
        page: PageState,
        pageId: String? = null,
        appVersion: String? = null,
    ): String {
        val obj = JSONObject().put("type", "client.state").put("page", page.wireValue)
        if (!pageId.isNullOrBlank()) {
            obj.put("page_id", pageId)
        }
        if (!appVersion.isNullOrBlank()) {
            obj.put("app_version", appVersion.trim())
        }
        return obj.toString()
    }

    fun encodePing(): String = JSONObject().put("type", "ping").toString()

    fun decodeServerMessage(raw: String): ServerMessage? {
        val obj = parseObject(raw) ?: return null
        return when (val type = obj.optString("type").trim()) {
            "layout" -> decodeLayout(obj)
            "frame" -> decodeFrame(obj)
            "weather" ->
                ServerMessage.Weather(weather = decodeWeatherInfo(obj.optJSONObject("weather")))
            "pong" -> ServerMessage.Pong(ts = obj.optLong("ts", 0L))
            "" -> null
            else -> ServerMessage.Unknown(type)
        }
    }

    fun encodeWeatherInfo(info: WeatherInfo): String =
        JSONObject()
            .put("temp", info.temp)
            .put("unit", info.unit)
            .put("code", info.code)
            .put("icon", info.icon)
            .put("condition", info.condition)
            .put("hi", info.hi)
            .put("lo", info.lo)
            .put("feels_like", info.feelsLike)
            .put("city", info.city)
            .put("fetched_at", info.fetchedAt)
            .toString()

    fun decodeWeatherInfoJson(raw: String?): WeatherInfo? {
        if (raw.isNullOrBlank()) return null
        return decodeWeatherInfo(parseObject(raw))
    }

    fun encodeStandbySettings(settings: StandbySettings): String =
        JSONObject()
            .put("style", settings.style)
            .put(
                "night",
                JSONObject()
                    .put("enabled", settings.night.enabled)
                    .put("start", settings.night.start)
                    .put("end", settings.night.end)
                    .put("mode", settings.night.mode)
                    .put("brightness", settings.night.brightness.coerceIn(1, 100))
                    .put("theme", settings.night.theme),
            )
            .toString()

    fun decodeStandbySettingsJson(raw: String?): StandbySettings? {
        if (raw.isNullOrBlank()) return null
        return decodeStandbySettings(parseObject(raw))
    }

    private fun decodeLayout(obj: JSONObject): ServerMessage.Layout? {
        val hostObj = obj.optJSONObject("host") ?: return null
        val host =
            HostInfo(
                id = hostObj.optString("id").trim(),
                name = hostObj.optString("name").trim(),
                os = hostObj.optString("os").trim(),
            )
        val actions = decodeActions(obj.optJSONArray("actions"))
        val launcherObj = obj.optJSONObject("launcher")
        val launcherGrid =
            if (launcherObj != null) {
                val c = launcherObj.optInt("cols", 0)
                val r = launcherObj.optInt("rows", 0)
                if (c in 2..6 && r in 1..4) LauncherGrid(cols = c, rows = r) else null
            } else {
                null
            }
        return ServerMessage.Layout(
            rev = obj.optLong("rev", 0L),
            host = host,
            actions = actions,
            theme = obj.optString("theme").trim().lowercase(),
            launcherGrid = launcherGrid,
            standby = decodeStandbySettings(obj.optJSONObject("standby")),
        )
    }

    private fun decodeFrame(obj: JSONObject): ServerMessage.Frame {
        val widgets = decodeWidgets(obj.optJSONArray("widgets"))
        val pagesArr = obj.optJSONArray("pages")
        val pages = ArrayList<MonitorPageData>(pagesArr?.length() ?: 0)
        if (pagesArr != null) {
            for (i in 0 until pagesArr.length()) {
                val pObj = pagesArr.optJSONObject(i) ?: continue
                val pWidgets = decodeWidgets(pObj.optJSONArray("widgets"))
                pages.add(
                    MonitorPageData(
                        id = pObj.optString("id").trim().ifEmpty { "page-$i" },
                        title = pObj.optString("title").trim(),
                        template = MonitorTemplate.fromWire(pObj.optString("template").trim()),
                        cols = pObj.optInt("cols", 0),
                        rows = pObj.optInt("rows", 0),
                        widgets = pWidgets,
                    )
                )
            }
        }
        val batObj = obj.optJSONObject("host_battery")
        val hostBattery = batObj?.let {
            BatteryInfo(
                pct = it.optInt("pct", 0).coerceIn(0, 100),
                charging = it.optBoolean("charging", false),
            )
        }
        return ServerMessage.Frame(
            rev = obj.optLong("rev", 0L),
            ts = obj.optLong("ts", 0L),
            widgets = widgets,
            pages = pages,
            unreadNotifications = obj.optInt("unread_notifications", 0).coerceAtLeast(0),
            hostBattery = hostBattery,
        )
    }

    fun encodeMediaControl(op: String): String = JSONObject().put("op", op).toString()

    fun encodeNotificationRead(id: String? = null, all: Boolean = false): String =
        JSONObject()
            .apply {
                if (!id.isNullOrBlank()) put("id", id)
                if (all) put("all", true)
            }
            .toString()

    fun encodeNotificationClear(id: String? = null): String =
        JSONObject()
            .apply {
                if (!id.isNullOrBlank()) put("id", id)
            }
            .toString()

    fun encodeNoteToggle(cardId: String, lineIndex: Int): String =
        JSONObject().put("card_id", cardId).put("line_index", lineIndex).toString()

    private fun decodeWidgets(arr: JSONArray?): List<Widget> {
        if (arr == null || arr.length() == 0) return emptyList()
        val widgets = ArrayList<Widget>(arr.length())
        for (i in 0 until arr.length()) {
            val wObj = arr.optJSONObject(i) ?: continue
            decodeWidget(wObj)?.let(widgets::add)
        }
        return widgets
    }

    private fun decodeWidget(obj: JSONObject): Widget? {
        val id = obj.optString("id").trim()
        val label = obj.optString("label").trim()
        val kind = WidgetKind.fromWire(obj.optString("kind").trim()) ?: return null
        if (id.isEmpty()) return null
        if (kind == WidgetKind.EMPTY) {
            return Widget(id = id, kind = WidgetKind.EMPTY)
        }
        val allowEmptyLabel =
            kind == WidgetKind.CLOCK ||
                kind == WidgetKind.WEATHER ||
                kind == WidgetKind.STATS_QUAD ||
                kind == WidgetKind.ACTION_GRID ||
                kind == WidgetKind.ACTION_TILE ||
                kind == WidgetKind.MEDIA ||
                kind == WidgetKind.POMODORO ||
                kind == WidgetKind.NOTE ||
                kind == WidgetKind.PHOTO ||
                kind == WidgetKind.NOTIFICATION_CENTER
        if (!allowEmptyLabel && label.isEmpty()) return null

        val progress: Float? =
            if (obj.has("progress") && !obj.isNull("progress")) {
                val d = obj.optDouble("progress", Double.NaN)
                if (d.isFinite()) d.toFloat().coerceIn(0f, 1f) else null
            } else {
                null
            }

        return Widget(
            id = id,
            kind = kind,
            x = obj.optInt("x", 0).coerceAtLeast(0),
            y = obj.optInt("y", 0).coerceAtLeast(0),
            w = obj.optInt("w", 1).coerceAtLeast(1),
            h = obj.optInt("h", 1).coerceAtLeast(1),
            label = label,
            meta = obj.optString("meta").trim(),
            badge = obj.optString("badge").trim(),
            value = obj.optString("value"),
            unit = obj.optString("unit"),
            sub = obj.optString("sub"),
            progress = progress,
            level = MetricLevel.fromWire(obj.optString("level")),
            color = obj.optString("color").trim(),
            colorB = obj.optString("color_b").trim(),
            borderless = obj.optBoolean("borderless", false),
            aLabel = obj.optString("a_label"),
            aValue = obj.optString("a_value"),
            bLabel = obj.optString("b_label"),
            bValue = obj.optString("b_value"),
            body = obj.optString("body"),
            align = obj.optString("align").trim().lowercase(),
            fontSize = obj.optString("font_size").trim().lowercase(),
            items = decodeActions(obj.optJSONArray("items")),
            density = obj.optString("density").trim().lowercase(),
            gridCols = obj.optInt("grid_cols", 0).coerceIn(0, 8),
            gridRows = obj.optInt("grid_rows", 0).coerceIn(0, 6),
            stats = decodeStatTiles(obj.optJSONArray("stats")),
            kvItems = decodeKVItems(obj.optJSONArray("kv_items")),
            bars = decodeCapacityBars(obj.optJSONArray("bars")),
            weather = decodeWeatherInfo(obj.optJSONObject("weather")),
            weatherMode = obj.optString("weather_mode").trim().lowercase(),
            media = decodeMediaInfoExt(obj.optJSONObject("media")),
            pomodoro = decodePomodoroInfo(obj.optJSONObject("pomodoro")),
            photo = decodePhotoInfo(obj.optJSONObject("photo")),
            notifications = decodeNotifications(obj.optJSONArray("notifications")),
            unreadCount = obj.optInt("unread_count", 0).coerceAtLeast(0),
            series = decodeIntSeries(obj.optJSONArray("series")),
            seriesB = decodeIntSeries(obj.optJSONArray("series_b")),
            showSeconds = obj.optBoolean("show_seconds", false),
            showHostBar = obj.optBoolean("show_host_bar", false),
            muted = obj.optBoolean("muted", false),
            available =
                if (obj.has("available") && !obj.isNull("available")) {
                    obj.optBoolean("available", true)
                } else {
                    true
                },
        )
    }

    private fun decodeCapacityBars(arr: JSONArray?): List<CapacityBar> {
        if (arr == null || arr.length() == 0) return emptyList()
        val limit = arr.length().coerceAtMost(8)
        val out = ArrayList<CapacityBar>(limit)
        for (i in 0 until limit) {
            val item = arr.optJSONObject(i) ?: continue
            val lbl = item.optString("label").trim()
            val v = item.optString("value").trim()
            if (lbl.isEmpty() || v.isEmpty()) continue
            val prog = item.optDouble("progress", 0.0)
            out.add(
                CapacityBar(
                    label = lbl,
                    tag = item.optString("tag").trim(),
                    value = v,
                    progress = if (prog.isFinite()) prog.toFloat().coerceIn(0f, 1f) else 0f,
                    level = MetricLevel.fromWire(item.optString("level")),
                    color = item.optString("color").trim(),
                    group = item.optString("group").trim().ifEmpty { "mem" },
                )
            )
        }
        return out
    }

    private fun decodeWeatherInfo(obj: JSONObject?): WeatherInfo? {
        if (obj == null) return null
        val temp = obj.optDouble("temp", Double.NaN)
        if (!temp.isFinite()) return null
        val hi = obj.optDouble("hi", temp).let { if (it.isFinite()) it else temp }
        val lo = obj.optDouble("lo", temp).let { if (it.isFinite()) it else temp }
        val feels = obj.optDouble("feels_like", temp).let { if (it.isFinite()) it else temp }
        val wind = obj.optDouble("wind_speed", 0.0).let { if (it.isFinite()) it else 0.0 }
        val uv = obj.optDouble("uv_index", 0.0).let { if (it.isFinite()) it else 0.0 }
        val pm25 = obj.optDouble("pm25", 0.0).let { if (it.isFinite()) it else 0.0 }
        val pm10 = obj.optDouble("pm10", 0.0).let { if (it.isFinite()) it else 0.0 }
        return WeatherInfo(
            temp = temp,
            unit = obj.optString("unit").trim().lowercase().ifEmpty { "c" },
            code = obj.optInt("code", 0),
            icon = obj.optString("icon").trim().ifEmpty { "cloud" },
            condition = obj.optString("condition").trim(),
            hi = hi,
            lo = lo,
            feelsLike = feels,
            city = obj.optString("city").trim(),
            fetchedAt = obj.optLong("fetched_at", 0L),
            humidity = obj.optInt("humidity", 0).coerceIn(0, 100),
            windSpeed = wind.coerceAtLeast(0.0),
            uvIndex = uv.coerceAtLeast(0.0),
            sunrise = obj.optString("sunrise").trim(),
            sunset = obj.optString("sunset").trim(),
            aqi = obj.optInt("aqi", 0).coerceAtLeast(0),
            aqiLabel = obj.optString("aqi_label").trim(),
            pm25 = pm25.coerceAtLeast(0.0),
            pm10 = pm10.coerceAtLeast(0.0),
            hourly = decodeWeatherHours(obj.optJSONArray("hourly")),
            daily = decodeWeatherDays(obj.optJSONArray("daily")),
        )
    }

    private fun decodeStandbySettings(obj: JSONObject?): StandbySettings? {
        if (obj == null) return null
        val style = obj.optString("style").trim().lowercase().ifEmpty { "minimal" }
        val nightObj = obj.optJSONObject("night")
        val night =
            if (nightObj != null) {
                NightSchedule(
                    enabled = nightObj.optBoolean("enabled", false),
                    start = nightObj.optString("start").trim().ifEmpty { "23:00" },
                    end = nightObj.optString("end").trim().ifEmpty { "07:00" },
                    mode = nightObj.optString("mode").trim().lowercase().ifEmpty { "dim" },
                    brightness = nightObj.optInt("brightness", 5).coerceIn(1, 100),
                    theme = nightObj.optString("theme").trim().lowercase(),
                )
            } else {
                NightSchedule()
            }
        return StandbySettings(style = style, night = night)
    }

    private fun decodeStatTiles(arr: JSONArray?): List<StatTile> {
        if (arr == null || arr.length() == 0) return emptyList()
        val limit = arr.length().coerceAtMost(4)
        val out = ArrayList<StatTile>(limit)
        for (i in 0 until limit) {
            val item = arr.optJSONObject(i) ?: continue
            val lbl = item.optString("label").trim()
            val v = item.optString("value").trim()
            if (lbl.isEmpty() || v.isEmpty()) continue
            val prog: Float? =
                if (item.has("progress") && !item.isNull("progress")) {
                    val d = item.optDouble("progress", Double.NaN)
                    if (d.isFinite()) d.toFloat().coerceIn(0f, 1f) else null
                } else {
                    null
                }
            out.add(
                StatTile(
                    label = lbl,
                    value = v,
                    sub = item.optString("sub").trim(),
                    progress = prog,
                    level = MetricLevel.fromWire(item.optString("level")),
                    color = item.optString("color").trim(),
                )
            )
        }
        return out
    }

    private fun decodeIntSeries(arr: JSONArray?): List<Int> {
        if (arr == null || arr.length() == 0) return emptyList()
        val limit = arr.length().coerceAtMost(120)
        val out = ArrayList<Int>(limit)
        for (i in 0 until limit) {
            out.add(arr.optInt(i, 0).coerceIn(0, 100))
        }
        return out
    }

    private fun decodeActions(arr: JSONArray?): List<LayoutAction> {
        if (arr == null || arr.length() == 0) return emptyList()
        val out = ArrayList<LayoutAction>(arr.length())
        for (i in 0 until arr.length()) {
            val item = arr.optJSONObject(i) ?: continue
            val id = item.optString("id").trim()
            val label = item.optString("label").trim()
            if (id.isEmpty() || label.isEmpty()) continue
            out.add(
                LayoutAction(
                    id = id,
                    label = label,
                    icon = item.optString("icon").trim(),
                    color = item.optString("color").trim(),
                )
            )
        }
        return out
    }

    private fun decodePomodoroInfo(obj: JSONObject?): PomodoroInfo? {
        if (obj == null) return null
        return PomodoroInfo(
            focusMin = obj.optInt("focus_min", 25).coerceIn(1, 180),
            breakMin = obj.optInt("break_min", 5).coerceIn(1, 60),
        )
    }

    private fun decodePhotoInfo(obj: JSONObject?): PhotoInfo? {
        if (obj == null) return null
        val arr = obj.optJSONArray("items")
        val items = ArrayList<PhotoItem>(arr?.length() ?: 0)
        if (arr != null) {
            val limit = arr.length().coerceAtMost(60)
            for (i in 0 until limit) {
                val it = arr.optJSONObject(i) ?: continue
                val hash = it.optString("hash").trim()
                if (hash.isEmpty()) continue
                items.add(
                    PhotoItem(
                        hash = hash,
                        w = it.optInt("w", 0).coerceAtLeast(0),
                        h = it.optInt("h", 0).coerceAtLeast(0),
                    )
                )
            }
        }
        return PhotoInfo(
            items = items,
            intervalSec = obj.optInt("interval_sec", 15).coerceIn(5, 3600),
            fit = obj.optString("fit").trim().lowercase().ifEmpty { "cover" },
            shuffle = obj.optBoolean("shuffle", false),
            error = obj.optString("error").trim(),
        )
    }

    private fun decodeNotifications(arr: JSONArray?): List<NotificationItem> {
        if (arr == null || arr.length() == 0) return emptyList()
        val limit = arr.length().coerceAtMost(30)
        val out = ArrayList<NotificationItem>(limit)
        for (i in 0 until limit) {
            val it = arr.optJSONObject(i) ?: continue
            val id = it.optString("id").trim()
            val title = it.optString("title").trim()
            if (id.isEmpty() || title.isEmpty()) continue
            out.add(
                NotificationItem(
                    id = id,
                    title = title,
                    body = it.optString("body").trim(),
                    source = it.optString("source").trim(),
                    level = it.optString("level").trim().lowercase().ifEmpty { "info" },
                    ts = it.optLong("ts", 0L).coerceAtLeast(0L),
                    read = it.optBoolean("read", false),
                )
            )
        }
        return out
    }

    private fun parseObject(raw: String): JSONObject? =
        try {
            JSONObject(raw)
        } catch (_: Exception) {
            null
        }
}
