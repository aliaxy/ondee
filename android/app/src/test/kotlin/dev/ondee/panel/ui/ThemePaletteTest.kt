package dev.ondee.panel.ui

import dev.ondee.panel.protocol.NightSchedule
import dev.ondee.panel.protocol.ProtocolCodec
import dev.ondee.panel.protocol.ServerMessage
import dev.ondee.panel.state.NightScheduleEvaluator
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ThemePaletteTest {
    @Test
    fun normalizeAndLookupAllSixPresetsAndLegacyAliases() {
        assertEquals(ThemePalette.ID_LUEUR, ThemePalette.normalizeId(""))
        assertEquals(ThemePalette.ID_LUEUR, ThemePalette.normalizeId("dark"))
        assertEquals(ThemePalette.ID_LUEUR, ThemePalette.normalizeId("moonlight"))
        assertEquals(ThemePalette.ID_AUBE, ThemePalette.normalizeId("light"))
        assertEquals(ThemePalette.ID_AUBE, ThemePalette.normalizeId("dawn"))
        assertEquals(ThemePalette.ID_BRUINE, ThemePalette.normalizeId("after_rain"))
        assertEquals(ThemePalette.ID_CREPUSCULE, ThemePalette.normalizeId("dusk_rain"))
        assertEquals(ThemePalette.ID_HEURE_BLEUE, ThemePalette.normalizeId("blue_hour"))
        assertEquals(ThemePalette.ID_SEREIN, ThemePalette.normalizeId("ink_rain"))

        assertTrue(ThemePalette.forId("aube").isLight)
        assertTrue(ThemePalette.forId("bruine").isLight)
        assertFalse(ThemePalette.forId("lueur").isLight)
        assertFalse(ThemePalette.forId("serein").isLight)
        assertEquals(0xFF000000.toInt(), ThemePalette.SEREIN.bgTop)
    }

    @Test
    fun lightThemeDarkensSemanticAndBrightCustomColors() {
        val aube = ThemePalette.AUBE
        // Built-in dark CPU mint maps directly to deepened Aube emerald.
        assertEquals(aube.semanticCpu, aube.adaptAccent(0xFF34D399.toInt()))
        // Overly bright custom pastel yellow gets clamped to darker luminance.
        val brightYellow = 0xFFFEF08A.toInt()
        val adapted = aube.adaptAccent(brightYellow)
        val r = (adapted shr 16) and 0xFF
        val g = (adapted shr 8) and 0xFF
        val b = adapted and 0xFF
        val lum = (0.2126f * r + 0.7152f * g + 0.0722f * b) / 255f
        assertTrue("Expected luminance <= 0.45 on light theme, got $lum", lum <= 0.45f)

        // Dark themes preserve custom colors unchanged.
        assertEquals(brightYellow, ThemePalette.LUEUR.adaptAccent(brightYellow))
    }

    @Test
    fun nightScheduleResolvesNightThemeLocally() {
        val sched =
            NightSchedule(
                enabled = true,
                start = "23:00",
                end = "07:00",
                mode = "dim",
                brightness = 5,
                theme = "serein",
            )
        assertEquals("serein", NightScheduleEvaluator.resolveNightTheme(sched, 23 * 60 + 15))
        assertEquals("serein", NightScheduleEvaluator.resolveNightTheme(sched, 3 * 60))
        assertNull(NightScheduleEvaluator.resolveNightTheme(sched, 12 * 60))
        assertNull(NightScheduleEvaluator.resolveNightTheme(sched.copy(theme = ""), 23 * 60 + 15))
    }

    @Test
    fun layoutCodecDecodesThemeAndNightTheme() {
        val json =
            """
            {
              "type": "layout",
              "rev": 7,
              "host": { "id": "h1", "name": "Desk", "os": "darwin" },
              "theme": "bruine",
              "actions": [],
              "standby": {
                "style": "flip",
                "night": {
                  "enabled": true,
                  "start": "22:30",
                  "end": "06:30",
                  "mode": "dim",
                  "brightness": 8,
                  "theme": "serein"
                }
              }
            }
            """
                .trimIndent()
        val msg = ProtocolCodec.decodeServerMessage(json) as ServerMessage.Layout
        assertEquals("bruine", msg.theme)
        assertEquals("serein", msg.standby?.night?.theme)
    }

    @Test
    fun frameCodecDecodesOptionalHostBattery() {
        val withBat =
            ProtocolCodec.decodeServerMessage(
                """{"type":"frame","rev":2,"ts":100,"host_battery":{"pct":88,"charging":true},"widgets":[]}"""
            ) as ServerMessage.Frame
        assertEquals(88, withBat.hostBattery?.pct)
        assertEquals(true, withBat.hostBattery?.charging)

        val desktop =
            ProtocolCodec.decodeServerMessage("""{"type":"frame","rev":3,"ts":101,"widgets":[]}""")
                as ServerMessage.Frame
        assertNull(desktop.hostBattery)
    }
}
