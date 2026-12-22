package dev.ondee.panel.ui

import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.protocol.WidgetKind
import org.junit.Assert.assertEquals
import org.junit.Test

class CanvasGridMathTest {
    @Test
    fun actionGridCapacityMatchesServerAndWebMatrix() {
        assertEquals(Triple(4, 2, 8), CanvasGridMath.actionGridCapacity(12, 4, "comfortable"))
        assertEquals(Triple(4, 3, 12), CanvasGridMath.actionGridCapacity(12, 4, "auto"))
        assertEquals(Triple(5, 3, 15), CanvasGridMath.actionGridCapacity(12, 4, "compact"))
        assertEquals(Triple(2, 1, 2), CanvasGridMath.actionGridCapacity(6, 2, "comfortable"))
        assertEquals(Triple(2, 2, 4), CanvasGridMath.actionGridCapacity(6, 2, "auto"))
        assertEquals(Triple(3, 2, 6), CanvasGridMath.actionGridCapacity(6, 2, "compact"))
        assertEquals(Triple(4, 2, 8), CanvasGridMath.actionGridCapacity(12, 2, "auto"))
        assertEquals(Triple(1, 1, 1), CanvasGridMath.actionGridCapacity(3, 1, "compact"))
    }

    @Test
    fun portraitRowsOrdersByReadingOrderAndPairsHalfWidthCards() {
        val widgets =
            listOf(
                Widget(id = "bot-r", kind = WidgetKind.METRIC, x = 6, y = 2, w = 6, h = 2),
                Widget(id = "top-wide", kind = WidgetKind.CLOCK, x = 0, y = 0, w = 12, h = 2),
                Widget(id = "bot-l", kind = WidgetKind.VOLUME, x = 0, y = 2, w = 6, h = 2),
            )
        val rows = CanvasGridMath.portraitRows(widgets, cols = 12)
        assertEquals(2, rows.size)
        assertEquals(listOf("top-wide"), rows[0].map { it.id })
        assertEquals(listOf("bot-l", "bot-r"), rows[1].map { it.id })
    }
}
