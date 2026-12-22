package dev.ondee.panel.state

import dev.ondee.panel.protocol.NightSchedule
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NightScheduleEvaluatorTest {
    @Test
    fun overnightWrapWindowEvaluatesInLocalMinuteOfDay() {
        val dimNight =
            NightSchedule(
                enabled = true,
                start = "23:00",
                end = "07:00",
                mode = "dim",
                brightness = 5,
            )

        assertEquals(
            NightAction.None,
            NightScheduleEvaluator.evaluate(
                dimNight,
                minuteOfDay = 22 * 60 + 59,
                nowMs = 1000L,
                temporaryWakeUntilMs = null,
            ),
        )
        assertEquals(
            NightAction.Dim(0.05f),
            NightScheduleEvaluator.evaluate(
                dimNight,
                minuteOfDay = 23 * 60,
                nowMs = 1000L,
                temporaryWakeUntilMs = null,
            ),
        )
        assertEquals(
            NightAction.Dim(0.05f),
            NightScheduleEvaluator.evaluate(
                dimNight,
                minuteOfDay = 2 * 60 + 30,
                nowMs = 1000L,
                temporaryWakeUntilMs = null,
            ),
        )
        assertEquals(
            NightAction.None,
            NightScheduleEvaluator.evaluate(
                dimNight,
                minuteOfDay = 7 * 60,
                nowMs = 1000L,
                temporaryWakeUntilMs = null,
            ),
        )
    }

    @Test
    fun startEqualsEndAndDisabledReturnNone() {
        val equalWindow =
            NightSchedule(
                enabled = true,
                start = "23:00",
                end = "23:00",
                mode = "sleep",
                brightness = 5,
            )
        assertFalse(NightScheduleEvaluator.isInsideWindow("23:00", "23:00", 23 * 60))
        assertEquals(
            NightAction.None,
            NightScheduleEvaluator.evaluate(
                equalWindow,
                minuteOfDay = 23 * 60,
                nowMs = 0L,
                temporaryWakeUntilMs = null,
            ),
        )

        val disabled =
            NightSchedule(
                enabled = false,
                start = "23:00",
                end = "07:00",
                mode = "sleep",
                brightness = 5,
            )
        assertFalse(NightScheduleEvaluator.isNightSleepActive(disabled, minuteOfDay = 0))
    }

    @Test
    fun sleepModeAndThreeMinuteTemporaryWakeOverride() {
        val sleepNight =
            NightSchedule(
                enabled = true,
                start = "23:00",
                end = "07:00",
                mode = "sleep",
                brightness = 10,
            )
        assertTrue(NightScheduleEvaluator.isNightSleepActive(sleepNight, minuteOfDay = 1 * 60))

        val wakeUntil = 10_000L + NightScheduleEvaluator.TEMP_WAKE_DURATION_MS
        assertEquals(
            NightAction.None,
            NightScheduleEvaluator.evaluate(
                sleepNight,
                minuteOfDay = 1 * 60,
                nowMs = wakeUntil - 1L,
                temporaryWakeUntilMs = wakeUntil,
            ),
        )
        assertEquals(
            NightAction.Sleep,
            NightScheduleEvaluator.evaluate(
                sleepNight,
                minuteOfDay = 1 * 60,
                nowMs = wakeUntil,
                temporaryWakeUntilMs = wakeUntil,
            ),
        )
    }
}
