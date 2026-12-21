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

    fun encodeClientState(page: PageState): String =
        JSONObject().put("type", "client.state").put("page", page.wireValue).toString()

    fun encodePing(): String = JSONObject().put("type", "ping").toString()

    fun decodeServerMessage(raw: String): ServerMessage? {
        val obj = parseObject(raw) ?: return null
        return when (val type = obj.optString("type").trim()) {
            "layout" -> decodeLayout(obj)
            "frame" -> decodeFrame(obj)
            "pong" -> ServerMessage.Pong(ts = obj.optLong("ts", 0L))
            "" -> null
            else -> ServerMessage.Unknown(type)
        }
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
            launcherGrid = launcherGrid,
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
        return ServerMessage.Frame(
            rev = obj.optLong("rev", 0L),
            ts = obj.optLong("ts", 0L),
            widgets = widgets,
            pages = pages,
        )
    }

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
                kind == WidgetKind.STATS_QUAD ||
                kind == WidgetKind.ACTION_GRID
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
            value = obj.optString("value"),
            unit = obj.optString("unit"),
            sub = obj.optString("sub"),
            progress = progress,
            level = MetricLevel.fromWire(obj.optString("level")),
            color = obj.optString("color").trim(),
            aLabel = obj.optString("a_label"),
            aValue = obj.optString("a_value"),
            bLabel = obj.optString("b_label"),
            bValue = obj.optString("b_value"),
            body = obj.optString("body"),
            items = decodeActions(obj.optJSONArray("items")),
            stats = decodeStatTiles(obj.optJSONArray("stats")),
            series = decodeIntSeries(obj.optJSONArray("series")),
            seriesB = decodeIntSeries(obj.optJSONArray("series_b")),
            showSeconds = obj.optBoolean("show_seconds", false),
            muted = obj.optBoolean("muted", false),
            available =
                if (obj.has("available") && !obj.isNull("available")) {
                    obj.optBoolean("available", true)
                } else {
                    true
                },
        )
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
            out.add(
                StatTile(
                    label = lbl,
                    value = v,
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

    private fun parseObject(raw: String): JSONObject? =
        try {
            JSONObject(raw)
        } catch (_: Exception) {
            null
        }
}
