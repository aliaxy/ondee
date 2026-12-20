package dev.ondee.panel.net

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.IOException
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class WebSocketFramingTest {
    @Test
    fun computeAcceptKeyMatchesRfc6455Vector() {
        // RFC 6455 Section 1.3 official example.
        assertEquals(
            "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=",
            WebSocketFraming.computeAcceptKey("dGhlIHNhbXBsZSBub25jZQ=="),
        )
    }

    @Test
    fun roundTripShortMediumAndLargeFramesMaskedAndUnmasked() {
        val sizes = listOf(0, 11, 125, 126, 300, 65_535, 70_000)
        for (size in sizes) {
            val payload = ByteArray(size) { (it * 31 + 7).toByte() }
            for (mask in listOf(true, false)) {
                val out = ByteArrayOutputStream()
                WebSocketFraming.writeFrame(
                    out = out,
                    opcode = WebSocketFraming.OPCODE_TEXT,
                    payload = payload,
                    mask = mask,
                    fin = true,
                )
                val frame = WebSocketFraming.readFrame(ByteArrayInputStream(out.toByteArray()))
                assertTrue(frame.fin)
                assertEquals(WebSocketFraming.OPCODE_TEXT, frame.opcode)
                assertArrayEquals("size=$size mask=$mask", payload, frame.payload)
            }
        }
    }

    @Test
    fun readFrameRejectsOversizedPayload() {
        val payload = ByteArray(2048)
        val out = ByteArrayOutputStream()
        WebSocketFraming.writeFrame(out, WebSocketFraming.OPCODE_TEXT, payload, mask = false)
        try {
            WebSocketFraming.readFrame(
                ByteArrayInputStream(out.toByteArray()),
                maxPayloadBytes = 1024,
            )
            fail("Expected IOException for oversized payload")
        } catch (_: IOException) {
            // Expected
        }
    }

    @Test
    fun backoffCalculatorProgressesAndCapsAt15Seconds() {
        assertEquals(1_000L, BackoffCalculator.delayMs(0))
        assertEquals(2_000L, BackoffCalculator.delayMs(1))
        assertEquals(4_000L, BackoffCalculator.delayMs(2))
        assertEquals(8_000L, BackoffCalculator.delayMs(3))
        assertEquals(15_000L, BackoffCalculator.delayMs(4))
        assertEquals(15_000L, BackoffCalculator.delayMs(10))
    }
}
