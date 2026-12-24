package dev.ondee.panel.ui

import dev.ondee.panel.protocol.LyricLine
import dev.ondee.panel.protocol.decodeLyricsPayloadJson
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MediaLyricsTest {
    @Test
    fun activeLineIndexBinarySearchHandlesBoundaries() {
        val lines =
            listOf(
                LyricLine(1_000L, "First"),
                LyricLine(5_000L, "Second"),
                LyricLine(12_500L, "Third"),
            )
        assertEquals(-1, LyricsSyncMath.activeLineIndex(lines, 500L))
        assertEquals(0, LyricsSyncMath.activeLineIndex(lines, 1_000L))
        assertEquals(0, LyricsSyncMath.activeLineIndex(lines, 4_999L))
        assertEquals(1, LyricsSyncMath.activeLineIndex(lines, 5_000L))
        assertEquals(2, LyricsSyncMath.activeLineIndex(lines, 20_000L))
        assertEquals(-1, LyricsSyncMath.activeLineIndex(emptyList(), 5_000L))
    }

    @Test
    fun decodeLyricsPayloadParsesLines() {
        val raw =
            """
            {
              "hash": "0123456789abcdef",
              "title": "Rain",
              "artist": "Onde",
              "synced": true,
              "lines": [
                { "time_ms": 1200, "text": "Soft rain" },
                { "time_ms": 4800, "text": "Clear sky" }
              ]
            }
            """
                .trimIndent()
        val parsed = decodeLyricsPayloadJson(raw)
        assertNotNull(parsed)
        assertTrue(parsed!!.synced)
        assertEquals(2, parsed.lines.size)
        assertEquals("Clear sky", parsed.lines[1].text)
    }
}
