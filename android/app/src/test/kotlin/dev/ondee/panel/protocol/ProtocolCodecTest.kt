package dev.ondee.panel.protocol

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ProtocolCodecTest {
    private val validFp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

    @Test
    fun encodeDiscoverAndDecodeAnnounce() {
        val discoverObj = JSONObject(ProtocolCodec.encodeDiscover())
        assertEquals("ondee.discover", discoverObj.getString("type"))
        assertEquals(1, discoverObj.getInt("v"))

        val announce =
            ProtocolCodec.decodeAnnounce(
                """{"type":"ondee.announce","v":1,"host_id":"h-1","name":"ALIAXY-WIN10","os":"windows","port":9091,"fp":"$validFp"}"""
            )
        assertNotNull(announce)
        assertEquals("h-1", announce!!.hostId)
        assertEquals("ALIAXY-WIN10", announce.name)
        assertEquals("windows", announce.os)
        assertEquals(9091, announce.port)
        assertEquals(validFp, announce.fingerprint)

        // Wrong version or short fingerprint rejected.
        assertNull(
            ProtocolCodec.decodeAnnounce(
                """{"type":"ondee.announce","v":2,"host_id":"h-1","fp":"$validFp"}"""
            )
        )
        assertNull(
            ProtocolCodec.decodeAnnounce(
                """{"type":"ondee.announce","v":1,"host_id":"h-1","fp":"short"}"""
            )
        )
    }

    @Test
    fun pairingAndActionCodecs() {
        val reqJson =
            JSONObject(
                ProtocolCodec.encodePairRequest(
                    PairRequest(
                        deviceId = "dev-1",
                        deviceName = "Xiaomi LX04",
                        clientNonce = "cn-12345678",
                    )
                )
            )
        assertEquals("dev-1", reqJson.getString("device_id"))
        assertEquals("Xiaomi LX04", reqJson.getString("device_name"))
        assertEquals("cn-12345678", reqJson.getString("client_nonce"))

        val pairResp =
            ProtocolCodec.decodePairResponse("""{"request_id":"r-1","server_nonce":"sn-1234"}""")
        assertEquals(PairResponse("r-1", "sn-1234"), pairResp)

        val status =
            ProtocolCodec.decodePairStatus(
                """{"status":"approved","host_id":"h-1","host_name":"MAC","os":"darwin","token":"tok-abc"}"""
            )
        assertEquals(PairStatus.APPROVED, status!!.status)
        assertEquals("tok-abc", status.token)
        assertEquals("MAC", status.hostName)

        val execReq = JSONObject(ProtocolCodec.encodeActionExec("vscode"))
        assertEquals("vscode", execReq.getString("action_id"))

        val execOk = ProtocolCodec.decodeActionExec("""{"ok":true,"mode":"focused"}""")
        assertTrue(execOk!!.ok)
        assertEquals("focused", execOk.mode)

        val execErr = ProtocolCodec.decodeActionExec("""{"ok":false,"error":"unknown action_id"}""")
        assertFalse(execErr!!.ok)
        assertEquals("unknown action_id", execErr.error)
    }

    @Test
    fun clientMessagesAndServerFrames() {
        val stateObj = JSONObject(ProtocolCodec.encodeClientState(PageState.LAUNCHER))
        assertEquals("client.state", stateObj.getString("type"))
        assertEquals("launcher", stateObj.getString("page"))

        val pingObj = JSONObject(ProtocolCodec.encodePing())
        assertEquals("ping", pingObj.getString("type"))

        val layoutMsg =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"layout","rev":3,
                "host":{"id":"h-1","name":"ALIAXY-WIN10","os":"windows"},
                "launcher":{"cols":3,"rows":3},
                "actions":[{"id":"vscode","label":"VS Code","icon":"a1b2c3d4","color":"#007ACC"}]
            }"""
            ) as ServerMessage.Layout
        assertEquals(3L, layoutMsg.rev)
        assertEquals("ALIAXY-WIN10", layoutMsg.host.name)
        assertEquals(LauncherGrid(3, 3), layoutMsg.launcherGrid)
        assertEquals(1, layoutMsg.actions.size)
        assertEquals("a1b2c3d4", layoutMsg.actions[0].icon)

        val frameMsg =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":12,"ts":1734567890,
                "widgets":[
                    {"id":"cpu","kind":"metric","label":"CPU","value":"34","unit":"%","sub":"62°C","progress":0.34,"level":"ok"},
                    {"id":"gpu","kind":"ring","label":"GPU","value":"88","unit":"%","sub":"74°C · 6.2/12 GB","progress":1.5,"level":"crit","color":"#34D399"},
                    {"id":"net","kind":"stat_pair","label":"NET","a_label":"↑","a_value":"1.2 MB/s","b_label":"↓","b_value":"12.4 MB/s"},
                    {"id":"note","kind":"text","label":"WEATHER","body":"Clear 18°C","level":"warn"},
                    {"id":"spark","kind":"sparkline","label":"CPU","value":"34","unit":"%","series":[10,20,34],"series_b":[5,12,25]},
                    {"id":"blank","kind":"empty"},
                    {"id":"future","kind":"future_widget","label":"IGNORED"}
                ],
                "pages":[
                    {
                        "id":"overview","title":"Core","template":"hero_left_3",
                        "widgets":[
                            {"id":"p0_0_cpu","kind":"sparkline","label":"CPU","value":"34","unit":"%","series":[10,34]},
                            {"id":"p0_1_empty","kind":"empty"}
                        ]
                    }
                ]
            }"""
            ) as ServerMessage.Frame
        assertEquals(12L, frameMsg.rev)
        assertEquals(6, frameMsg.widgets.size)
        assertEquals(0.34f, frameMsg.widgets[0].progress!!, 0.0001f)
        assertEquals(1.0f, frameMsg.widgets[1].progress!!, 0.0001f) // clamped
        assertEquals(WidgetKind.RING, frameMsg.widgets[1].kind)
        assertEquals("#34D399", frameMsg.widgets[1].color)
        assertEquals(MetricLevel.CRIT, frameMsg.widgets[1].level)
        assertEquals(WidgetKind.STAT_PAIR, frameMsg.widgets[2].kind)
        assertEquals("1.2 MB/s", frameMsg.widgets[2].aValue)
        assertEquals(WidgetKind.TEXT, frameMsg.widgets[3].kind)
        assertEquals("Clear 18°C", frameMsg.widgets[3].body)
        assertEquals(WidgetKind.SPARKLINE, frameMsg.widgets[4].kind)
        assertEquals(listOf(10, 20, 34), frameMsg.widgets[4].series)
        assertEquals(listOf(5, 12, 25), frameMsg.widgets[4].seriesB)
        assertEquals(WidgetKind.EMPTY, frameMsg.widgets[5].kind)
        assertEquals(1, frameMsg.pages.size)
        assertEquals(MonitorTemplate.HERO_LEFT_3, frameMsg.pages[0].template)
        assertEquals(2, frameMsg.pages[0].widgets.size)

        val pong =
            ProtocolCodec.decodeServerMessage("""{"type":"pong","ts":1734567899}""")
                as ServerMessage.Pong
        assertEquals(1734567899L, pong.ts)

        val unknown =
            ProtocolCodec.decodeServerMessage("""{"type":"future.event"}""")
                as ServerMessage.Unknown
        assertEquals("future.event", unknown.type)
        assertNull(ProtocolCodec.decodeServerMessage("not-json"))
    }

    @Test
    fun v030BentoHomeAndVolumeCodecs() {
        val homeState = JSONObject(ProtocolCodec.encodeClientState(PageState.HOME))
        assertEquals("home", homeState.getString("page"))

        val volReq = JSONObject(ProtocolCodec.encodeVolumeControl("up", step = 5))
        assertEquals("up", volReq.getString("op"))
        assertEquals(5, volReq.getInt("step"))

        val volResp =
            ProtocolCodec.decodeVolumeControl(
                """{"ok":true,"volume":72,"muted":false,"available":true}"""
            )
        assertNotNull(volResp)
        assertTrue(volResp!!.ok)
        assertEquals(72, volResp.volume)
        assertFalse(volResp.muted)
        assertTrue(volResp.available)

        val frame =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":20,"ts":1734567999,"widgets":[],
                "pages":[{
                    "id":"home","title":"Home","template":"bento_4x2","cols":4,"rows":2,
                    "widgets":[
                        {"id":"c1","kind":"clock","x":0,"y":0,"w":2,"h":1,"show_seconds":true},
                        {"id":"s1","kind":"stats_quad","x":0,"y":1,"w":2,"h":1,"stats":[{"label":"CPU","value":"34%","level":"ok"},{"label":"NET","value":"↓5M"}]},
                        {"id":"v1","kind":"volume","x":2,"y":0,"w":2,"h":1,"label":"VOLUME","value":"65","unit":"%","progress":0.65,"muted":false,"available":true},
                        {"id":"a1","kind":"action_grid","x":2,"y":1,"w":2,"h":1,"items":[{"id":"sys:lock_screen","label":"Lock","icon":"sys:lock_screen"}]}
                    ]
                }]
            }"""
            ) as ServerMessage.Frame
        assertEquals(1, frame.pages.size)
        val home = frame.pages[0]
        assertEquals(MonitorTemplate.BENTO_4X2, home.template)
        assertEquals(4, home.cols)
        assertEquals(2, home.rows)
        assertEquals(4, home.widgets.size)
        assertEquals(WidgetKind.CLOCK, home.widgets[0].kind)
        assertTrue(home.widgets[0].showSeconds)
        assertEquals(2, home.widgets[0].w)
        assertEquals(WidgetKind.STATS_QUAD, home.widgets[1].kind)
        assertEquals(2, home.widgets[1].stats.size)
        assertEquals("CPU", home.widgets[1].stats[0].label)
        assertEquals(WidgetKind.VOLUME, home.widgets[2].kind)
        assertEquals("65", home.widgets[2].value)
        assertEquals(WidgetKind.ACTION_GRID, home.widgets[3].kind)
        assertEquals("sys:lock_screen", home.widgets[3].items[0].icon)
    }

    @Test
    fun v040StorageRamWeatherAndStandbyCodecs() {
        val layout =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"layout","rev":4,
                "host":{"id":"h-1","name":"RIG","os":"windows"},
                "standby":{"style":"info","night":{"enabled":true,"start":"23:00","end":"07:00","mode":"sleep","brightness":8}},
                "actions":[]
            }"""
            ) as ServerMessage.Layout
        assertNotNull(layout.standby)
        assertEquals("info", layout.standby!!.style)
        assertTrue(layout.standby!!.night.enabled)
        assertEquals("23:00", layout.standby!!.night.start)
        assertEquals("sleep", layout.standby!!.night.mode)
        assertEquals(8, layout.standby!!.night.brightness)

        val wxMsg =
            ProtocolCodec.decodeServerMessage(
                """{"type":"weather","weather":{"temp":23.5,"unit":"c","code":0,"icon":"sun","condition":"Clear","hi":27,"lo":18,"feels_like":24,"city":"Shanghai","fetched_at":1735000000}}"""
            ) as ServerMessage.Weather
        assertNotNull(wxMsg.weather)
        assertEquals("sun", wxMsg.weather!!.icon)
        assertEquals("Shanghai", wxMsg.weather!!.city)
        assertEquals(1735000000L, wxMsg.weather!!.fetchedAt)

        // Roundtrip persistence codecs.
        val rtWx =
            ProtocolCodec.decodeWeatherInfoJson(ProtocolCodec.encodeWeatherInfo(wxMsg.weather!!))
        assertEquals(wxMsg.weather, rtWx)
        val rtSb =
            ProtocolCodec.decodeStandbySettingsJson(
                ProtocolCodec.encodeStandbySettings(layout.standby!!)
            )
        assertEquals(layout.standby, rtSb)

        val frame =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":21,"ts":1735000000,"widgets":[],
                "pages":[{
                    "id":"overview","title":"Overview","template":"grid_2x2",
                    "widgets":[
                        {"id":"cpu","kind":"sparkline","label":"CPU","meta":"Ryzen 7 7800X3D","badge":"69°C · 48W","value":"34","unit":"%","sub":"4.8GHz","color":"#34D399","series":[30,34]},
                        {"id":"sr","kind":"storage_ram","label":"RAM & DISK","meta":"UP 5h","bars":[{"label":"RAM","value":"14/32G","progress":0.44,"color":"#A78BFA","group":"mem"},{"label":"C:","value":"68%","progress":0.68,"color":"#94A3B8","group":"disk"}]},
                        {"id":"net","kind":"sparkline","label":"NET","sub":"Ping 18ms · 0%","color":"#38BDF8","color_b":"#F59E0B","a_label":"↑","a_value":"1 MB/s","b_label":"↓","b_value":"8 MB/s","series":[10],"series_b":[80]},
                        {"id":"wx","kind":"weather","borderless":true,"weather":{"temp":22,"unit":"c","icon":"moon","condition":"Clear","fetched_at":1735000000}}
                    ]
                }]
            }"""
            ) as ServerMessage.Frame
        val ws = frame.pages[0].widgets
        assertEquals(4, ws.size)
        assertEquals("Ryzen 7 7800X3D", ws[0].meta)
        assertEquals("69°C · 48W", ws[0].badge)
        assertEquals(WidgetKind.STORAGE_RAM, ws[1].kind)
        assertEquals(2, ws[1].bars.size)
        assertEquals("disk", ws[1].bars[1].group)
        assertEquals("#F59E0B", ws[2].colorB)
        assertEquals(WidgetKind.WEATHER, ws[3].kind)
        assertTrue(ws[3].borderless)
        assertEquals("moon", ws[3].weather!!.icon)

        // 3-hour weather freshness boundary.
        val t0 = 1_735_000_000L
        assertTrue(dev.ondee.panel.data.HostRepository.isWeatherFresh(t0, t0 + 10_800L))
        assertFalse(dev.ondee.panel.data.HostRepository.isWeatherFresh(t0, t0 + 10_801L))
        assertFalse(dev.ondee.panel.data.HostRepository.isWeatherFresh(0L, t0))
    }

    @Test
    fun v050CanvasPageIdDensityAndActionTileCodecs() {
        val stateObj = JSONObject(ProtocolCodec.encodeClientState(PageState.CANVAS, "page-home"))
        assertEquals("client.state", stateObj.getString("type"))
        assertEquals("canvas", stateObj.getString("page"))
        assertEquals("page-home", stateObj.getString("page_id"))

        val stateNoId = JSONObject(ProtocolCodec.encodeClientState(PageState.CLOCK))
        assertFalse(stateNoId.has("page_id"))

        val frame =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":30,"ts":1735000100,"widgets":[],
                "pages":[{
                    "id":"home","title":"Home","template":"canvas","cols":12,"rows":4,
                    "widgets":[
                        {"id":"ag1","kind":"action_grid","x":0,"y":0,"w":12,"h":2,"density":"compact","items":[{"id":"app1","label":"VS Code"}]},
                        {"id":"at1","kind":"action_tile","x":0,"y":2,"w":3,"h":1,"items":[{"id":"sys:lock_screen","label":"Lock","icon":"sys:lock_screen"}]}
                    ]
                }]
            }"""
            ) as ServerMessage.Frame
        assertEquals(1, frame.pages.size)
        val p = frame.pages[0]
        assertEquals(MonitorTemplate.CANVAS, p.template)
        assertEquals(12, p.cols)
        assertEquals(4, p.rows)
        assertEquals(2, p.widgets.size)
        assertEquals(WidgetKind.ACTION_GRID, p.widgets[0].kind)
        assertEquals("compact", p.widgets[0].density)
        assertEquals(WidgetKind.ACTION_TILE, p.widgets[1].kind)
        assertEquals("sys:lock_screen", p.widgets[1].items[0].icon)
    }

    @Test
    fun v060MediaPomodoroNotePhotoAndNotificationCodecs() {
        val mediaCtrl = JSONObject(ProtocolCodec.encodeMediaControl("play_pause"))
        assertEquals("play_pause", mediaCtrl.getString("op"))

        val readOne = JSONObject(ProtocolCodec.encodeNotificationRead(id = "n-1", all = false))
        assertEquals("n-1", readOne.getString("id"))
        assertFalse(readOne.has("all"))

        val readAll = JSONObject(ProtocolCodec.encodeNotificationRead(id = null, all = true))
        assertTrue(readAll.getBoolean("all"))

        val clearAll = JSONObject(ProtocolCodec.encodeNotificationClear(null))
        assertFalse(clearAll.has("id"))

        val clearOne = JSONObject(ProtocolCodec.encodeNotificationClear("n-2"))
        assertEquals("n-2", clearOne.getString("id"))

        val frame =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":40,"ts":1736000000,"unread_notifications":2,"widgets":[],
                "pages":[{
                    "id":"desk","title":"Desk","template":"canvas","cols":12,"rows":4,
                    "widgets":[
                        {"id":"m1","kind":"media","x":0,"y":0,"w":6,"h":2,"label":"Midnight City","sub":"M83","available":true,"media":{"playing":true,"position_ms":95000,"duration_ms":243000,"updated_at_ms":1736000000000,"art":"abcdef012345","can_control":true}},
                        {"id":"p1","kind":"pomodoro","x":6,"y":0,"w":3,"h":2,"label":"FOCUS","pomodoro":{"focus_min":25,"break_min":5}},
                        {"id":"nt1","kind":"note","x":9,"y":0,"w":3,"h":2,"label":"TODO","body":"- [x] Ship\n- [ ] Test","align":"center","font_size":"lg"},
                        {"id":"ph1","kind":"photo","x":0,"y":2,"w":6,"h":2,"photo":{"interval_sec":20,"fit":"contain","shuffle":true,"items":[{"hash":"0123456789ab","w":400,"h":300}]}},
                        {"id":"nc1","kind":"notification_center","x":6,"y":2,"w":6,"h":2,"label":"INBOX","unread_count":2,"notifications":[{"id":"n-1","title":"Build OK","body":"All green","source":"ci","level":"ok","ts":1736000000,"read":false}]}
                    ]
                }]
            }"""
            ) as ServerMessage.Frame
        assertEquals(2, frame.unreadNotifications)
        val ws = frame.pages[0].widgets
        assertEquals(5, ws.size)

        assertEquals(WidgetKind.MEDIA, ws[0].kind)
        assertEquals("Midnight City", ws[0].label)
        assertEquals("M83", ws[0].sub)
        assertTrue(ws[0].media!!.playing)
        assertEquals("abcdef012345", ws[0].media!!.art)
        assertEquals(243_000L, ws[0].media!!.durationMs)
        assertEquals(95_000L, ws[0].media!!.positionMs)
        assertTrue(ws[0].media!!.canControl)

        assertEquals(WidgetKind.POMODORO, ws[1].kind)
        assertEquals(25, ws[1].pomodoro!!.focusMin)
        assertEquals(5, ws[1].pomodoro!!.breakMin)

        assertEquals(WidgetKind.NOTE, ws[2].kind)
        assertEquals("center", ws[2].align)
        assertEquals("lg", ws[2].fontSize)
        assertTrue(ws[2].body.contains("- [x] Ship"))

        assertEquals(WidgetKind.PHOTO, ws[3].kind)
        assertEquals(20, ws[3].photo!!.intervalSec)
        assertEquals("contain", ws[3].photo!!.fit)
        assertTrue(ws[3].photo!!.shuffle)
        assertEquals(1, ws[3].photo!!.items.size)
        assertEquals("0123456789ab", ws[3].photo!!.items[0].hash)

        assertEquals(WidgetKind.NOTIFICATION_CENTER, ws[4].kind)
        assertEquals(2, ws[4].unreadCount)
        assertEquals(1, ws[4].notifications.size)
        assertEquals("Build OK", ws[4].notifications[0].title)
        assertEquals("ok", ws[4].notifications[0].level)
        assertFalse(ws[4].notifications[0].read)
    }

    @Test
    fun v060PolishWeatherHostClockAndVolumeCodecs() {
        val volSet = JSONObject(ProtocolCodec.encodeVolumeControl("set", level = 68))
        assertEquals("set", volSet.getString("op"))
        assertEquals(68, volSet.getInt("level"))
        assertFalse(volSet.has("step"))

        val frame =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":41,"ts":1736000100,"widgets":[],
                "pages":[{
                    "id":"home","title":"Home","template":"canvas","cols":12,"rows":4,
                    "widgets":[
                        {
                            "id":"clk","kind":"clock","x":0,"y":0,"w":6,"h":2,
                            "show_seconds":true,"show_host_bar":true,"sub":"aliaxy-Mac · ↑ 5d 11h · BAT 80%"
                        },
                        {
                            "id":"host","kind":"host","x":6,"y":0,"w":6,"h":2,
                            "label":"HOST","value":"aliaxy-Mac","sub":"macOS 15.4",
                            "b_label":"BAT","b_value":"80%",
                            "kv_items":[
                                {"key":"CPU","value":"Apple M4","color":"#34D399"},
                                {"key":"IP","value":"192.168.1.20"}
                            ]
                        },
                        {
                            "id":"sr","kind":"storage_ram","x":0,"y":2,"w":6,"h":2,
                            "label":"RAM & DISK","meta":"Swap 2/4G",
                            "bars":[
                                {"label":"RAM","tag":"2.7G Free","value":"13.3/16G","progress":0.83,"group":"mem"},
                                {"label":"VRAM","tag":"Apple M4","value":"1.1 GB","progress":0.14,"group":"mem"}
                            ]
                        },
                        {
                            "id":"sq","kind":"stats_quad","x":6,"y":2,"w":3,"h":2,
                            "stats":[{"label":"CPU","value":"42%","sub":"58°C","progress":0.42,"level":"ok"}]
                        },
                        {
                            "id":"wx","kind":"weather","x":9,"y":2,"w":3,"h":2,
                            "weather_mode":"forecast",
                            "weather":{
                                "temp":19.0,"unit":"c","code":1,"icon":"sun","condition":"Clear",
                                "hi":23.0,"lo":12.0,"feels_like":18.5,"city":"Shanghai","fetched_at":1736000000,
                                "humidity":55,"wind_speed":11.5,"uv_index":4.2,
                                "sunrise":"06:12","sunset":"18:24",
                                "aqi":32,"aqi_label":"Good","pm25":8.4,"pm10":16.2,
                                "hourly":[{"time":"14:00","temp":20.5,"icon":"sun","pop":10}],
                                "daily":[{"date":"Tue","hi":24.0,"lo":13.0,"icon":"cloud","pop":25}]
                            }
                        }
                    ]
                }]
            }"""
            ) as ServerMessage.Frame
        val ws = frame.pages[0].widgets
        assertEquals(5, ws.size)

        assertTrue(ws[0].showHostBar)
        assertEquals("aliaxy-Mac · ↑ 5d 11h · BAT 80%", ws[0].sub)

        assertEquals(2, ws[1].kvItems.size)
        assertEquals("CPU", ws[1].kvItems[0].key)
        assertEquals("Apple M4", ws[1].kvItems[0].value)
        assertEquals("#34D399", ws[1].kvItems[0].color)

        assertEquals("2.7G Free", ws[2].bars[0].tag)
        assertEquals("Apple M4", ws[2].bars[1].tag)

        assertEquals("58°C", ws[3].stats[0].sub)
        assertEquals(0.42f, ws[3].stats[0].progress!!, 0.0001f)

        assertEquals("forecast", ws[4].weatherMode)
        val wx = ws[4].weather!!
        assertEquals(55, wx.humidity)
        assertEquals(11.5, wx.windSpeed, 0.001)
        assertEquals(4.2, wx.uvIndex, 0.001)
        assertEquals("06:12", wx.sunrise)
        assertEquals("18:24", wx.sunset)
        assertEquals(32, wx.aqi)
        assertEquals("Good", wx.aqiLabel)
        assertEquals(8.4, wx.pm25, 0.001)
        assertEquals(16.2, wx.pm10, 0.001)
        assertEquals(1, wx.hourly.size)
        assertEquals("14:00", wx.hourly[0].time)
        assertEquals(10, wx.hourly[0].pop)
        assertEquals(1, wx.daily.size)
        assertEquals("Tue", wx.daily[0].date)
        assertEquals(25, wx.daily[0].pop)
    }

    @Test
    fun v060FlexGridActionGridOverrideAndBorderlessCodecs() {
        val frame =
            ProtocolCodec.decodeServerMessage(
                """{
                "type":"frame","rev":42,"ts":1736000200,"widgets":[],
                "pages":[{
                    "id":"flex","title":"Flex","template":"canvas","cols":8,"rows":6,
                    "widgets":[
                        {"id":"ag1","kind":"action_grid","x":0,"y":0,"w":8,"h":2,"borderless":true,"density":"auto","grid_cols":5,"grid_rows":1,"items":[{"id":"a1","label":"Term"}]},
                        {"id":"wx1","kind":"weather","x":0,"y":2,"w":8,"h":1,"borderless":true,"weather_mode":"forecast"}
                    ]
                }]
            }"""
            ) as ServerMessage.Frame
        val p = frame.pages[0]
        assertEquals(8, p.cols)
        assertEquals(6, p.rows)
        assertTrue(p.widgets[0].borderless)
        assertEquals(5, p.widgets[0].gridCols)
        assertEquals(1, p.widgets[0].gridRows)
        assertTrue(p.widgets[1].borderless)

        val (cols, rows, cap) =
            dev.ondee.panel.ui.CanvasGridMath.actionGridCapacity(
                w12 = 6,
                h4 = 2,
                density = "auto",
                gridCols = 5,
                gridRows = 1,
            )
        assertEquals(5, cols)
        assertEquals(1, rows)
        assertEquals(5, cap)
    }
}
