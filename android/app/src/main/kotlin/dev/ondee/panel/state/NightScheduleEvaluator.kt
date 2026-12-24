package dev.ondee.panel.state

import android.os.Handler
import dev.ondee.panel.data.HostRepository
import dev.ondee.panel.protocol.NightSchedule
import java.util.Calendar

sealed interface NightAction {
    data object None : NightAction

    data class Dim(val brightnessFraction: Float) : NightAction

    data object Sleep : NightAction
}

/**
 * Pure deterministic evaluator for scheduled night dimming / auto-sleep windows in the panel's
 * local timezone. Supports overnight wrap-around (e.g. 23:00-07:00), rejects start == end, and
 * honors a 3-minute tap-to-wake temporary override.
 */
object NightScheduleEvaluator {
    const val TEMP_WAKE_DURATION_MS = 3L * 60L * 1_000L

    fun parseMinuteOfDay(hhmm: String): Int? {
        val trimmed = hhmm.trim()
        val parts = trimmed.split(":")
        if (parts.size != 2 || parts[0].length != 2 || parts[1].length != 2) return null
        val h = parts[0].toIntOrNull() ?: return null
        val m = parts[1].toIntOrNull() ?: return null
        if (h !in 0..23 || m !in 0..59) return null
        return h * 60 + m
    }

    fun currentLocalMinuteOfDay(): Int {
        val cal = Calendar.getInstance()
        return cal.get(Calendar.HOUR_OF_DAY) * 60 + cal.get(Calendar.MINUTE)
    }

    fun isInsideWindow(startHHMM: String, endHHMM: String, minuteOfDay: Int): Boolean {
        val start = parseMinuteOfDay(startHHMM) ?: return false
        val end = parseMinuteOfDay(endHHMM) ?: return false
        if (start == end) return false
        val m = ((minuteOfDay % 1440) + 1440) % 1440
        return if (start < end) {
            m in start until end
        } else {
            m >= start || m < end
        }
    }

    fun evaluate(
        schedule: NightSchedule,
        minuteOfDay: Int,
        nowMs: Long,
        temporaryWakeUntilMs: Long?,
    ): NightAction {
        if (!schedule.enabled) return NightAction.None
        if (temporaryWakeUntilMs != null && nowMs < temporaryWakeUntilMs) return NightAction.None
        if (!isInsideWindow(schedule.start, schedule.end, minuteOfDay)) return NightAction.None
        return when (schedule.mode.trim().lowercase()) {
            "sleep" -> NightAction.Sleep
            else -> NightAction.Dim(schedule.brightness.coerceIn(1, 100) / 100f)
        }
    }

    fun isNightSleepActive(
        schedule: NightSchedule,
        minuteOfDay: Int = currentLocalMinuteOfDay(),
    ): Boolean =
        schedule.enabled &&
            schedule.mode.trim().equals("sleep", ignoreCase = true) &&
            isInsideWindow(schedule.start, schedule.end, minuteOfDay)

    /**
     * Returns the configured night theme ID while the night window is active (regardless of
     * temporary tap-to-wake brightness override), or null outside the window / when unset.
     */
    fun resolveNightTheme(
        schedule: NightSchedule,
        minuteOfDay: Int = currentLocalMinuteOfDay(),
    ): String? {
        if (!schedule.enabled) return null
        val t = schedule.theme.trim().lowercase()
        if (t.isEmpty()) return null
        return if (isInsideWindow(schedule.start, schedule.end, minuteOfDay)) t else null
    }
}

/** Coordinates night schedule evaluation and 3-minute tap-to-wake temporary overrides. */
class NightScheduleController(
    private val mainHandler: Handler,
    private val hostRepo: HostRepository,
    private val getActiveHostId: () -> String?,
    private val nowMs: () -> Long,
    private val onStateChanged: (NightAction) -> Unit,
) {
    private var temporaryWakeUntilMs: Long? = null
    private var wakeExpiryRunnable: Runnable? = null

    var currentAction: NightAction = NightAction.None
        private set

    fun onTouchDown() {
        val standby = hostRepo.getStandbySettings(getActiveHostId())
        val raw =
            NightScheduleEvaluator.evaluate(
                schedule = standby.night,
                minuteOfDay = NightScheduleEvaluator.currentLocalMinuteOfDay(),
                nowMs = nowMs(),
                temporaryWakeUntilMs = null,
            )
        if (raw != NightAction.None) {
            grantTemporaryWake()
        }
    }

    fun grantTemporaryWake() {
        temporaryWakeUntilMs = nowMs() + NightScheduleEvaluator.TEMP_WAKE_DURATION_MS
        wakeExpiryRunnable?.let(mainHandler::removeCallbacks)
        val r = Runnable {
            temporaryWakeUntilMs = null
            evaluate()
        }
        wakeExpiryRunnable = r
        mainHandler.postDelayed(r, NightScheduleEvaluator.TEMP_WAKE_DURATION_MS + 50L)
        evaluate()
    }

    fun evaluate(): NightAction {
        val now = nowMs()
        if (temporaryWakeUntilMs != null && now >= temporaryWakeUntilMs!!) {
            temporaryWakeUntilMs = null
        }
        val standby = hostRepo.getStandbySettings(getActiveHostId())
        val action =
            NightScheduleEvaluator.evaluate(
                schedule = standby.night,
                minuteOfDay = NightScheduleEvaluator.currentLocalMinuteOfDay(),
                nowMs = now,
                temporaryWakeUntilMs = temporaryWakeUntilMs,
            )
        if (currentAction != action) {
            currentAction = action
            onStateChanged(action)
        }
        return action
    }

    fun shutdown() {
        wakeExpiryRunnable?.let(mainHandler::removeCallbacks)
        wakeExpiryRunnable = null
    }
}
