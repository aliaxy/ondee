package dev.ondee.panel.ui

import android.content.Context
import android.os.SystemClock

/**
 * Lightweight in-memory + SharedPreferences-backed store keeping Pomodoro countdown state alive
 * across CanvasPageView off-screen dematerialization and persisting on-device duration overrides
 * across app restarts with zero network traffic.
 */
object PomodoroStateStore {
    private const val PREFS_NAME = "ondee_pomodoro_prefs"

    enum class Phase {
        FOCUS,
        BREAK,
    }

    data class Snapshot(
        val phase: Phase,
        val remainingSec: Int,
        val totalSec: Int,
        val running: Boolean,
        val completed: Boolean,
    )

    private data class Entry(
        var focusSec: Int,
        var breakSec: Int,
        var phase: Phase = Phase.FOCUS,
        var remainingSec: Int = focusSec,
        var running: Boolean = false,
        var completed: Boolean = false,
        var lastTickElapsedMs: Long = 0L,
        var localOverride: Boolean = false,
    )

    private val entries = HashMap<String, Entry>()

    fun configure(
        cardId: String,
        focusMin: Int,
        breakMin: Int,
        context: Context? = null,
    ): Snapshot {
        val saved = context?.let { readLocalOverride(it, cardId) }
        val effFocusMin = saved?.first ?: focusMin
        val effBreakMin = saved?.second ?: breakMin
        val fSec = effFocusMin.coerceIn(1, 180) * 60
        val bSec = effBreakMin.coerceIn(1, 60) * 60
        val e =
            entries.getOrPut(cardId) {
                Entry(
                    focusSec = fSec,
                    breakSec = bSec,
                    remainingSec = fSec,
                    localOverride = saved != null,
                )
            }
        if (!e.localOverride && (e.focusSec != fSec || e.breakSec != bSec)) {
            e.focusSec = fSec
            e.breakSec = bSec
            if (!e.running && !e.completed) {
                e.remainingSec = if (e.phase == Phase.FOCUS) fSec else bSec
            }
        }
        return toSnapshot(e)
    }

    fun setLocalDurations(
        context: Context,
        cardId: String,
        focusMin: Int,
        breakMin: Int,
    ): Snapshot {
        val fMin = focusMin.coerceIn(1, 180)
        val bMin = breakMin.coerceIn(1, 60)
        context
            .getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .edit()
            .putInt("focus_$cardId", fMin)
            .putInt("break_$cardId", bMin)
            .apply()
        val fSec = fMin * 60
        val bSec = bMin * 60
        val e =
            entries.getOrPut(cardId) {
                Entry(focusSec = fSec, breakSec = bSec, remainingSec = fSec, localOverride = true)
            }
        e.focusSec = fSec
        e.breakSec = bSec
        e.localOverride = true
        e.running = false
        e.completed = false
        e.remainingSec = if (e.phase == Phase.FOCUS) fSec else bSec
        return toSnapshot(e)
    }

    fun currentDurations(cardId: String): Pair<Int, Int> {
        val e = entries[cardId] ?: return 25 to 5
        return (e.focusSec / 60).coerceAtLeast(1) to (e.breakSec / 60).coerceAtLeast(1)
    }

    fun toggleRun(cardId: String): Snapshot? {
        val e = entries[cardId] ?: return null
        if (e.completed) {
            e.phase = if (e.phase == Phase.FOCUS) Phase.BREAK else Phase.FOCUS
            e.remainingSec = if (e.phase == Phase.FOCUS) e.focusSec else e.breakSec
            e.completed = false
            e.running = true
            e.lastTickElapsedMs = SystemClock.elapsedRealtime()
            return toSnapshot(e)
        }
        e.running = !e.running
        if (e.running) {
            if (e.remainingSec <= 0) {
                e.remainingSec = if (e.phase == Phase.FOCUS) e.focusSec else e.breakSec
            }
            e.lastTickElapsedMs = SystemClock.elapsedRealtime()
        }
        return toSnapshot(e)
    }

    fun switchPhase(cardId: String): Snapshot? {
        val e = entries[cardId] ?: return null
        e.phase = if (e.phase == Phase.FOCUS) Phase.BREAK else Phase.FOCUS
        e.remainingSec = if (e.phase == Phase.FOCUS) e.focusSec else e.breakSec
        e.running = false
        e.completed = false
        return toSnapshot(e)
    }

    fun reset(cardId: String): Snapshot? {
        val e = entries[cardId] ?: return null
        e.remainingSec = if (e.phase == Phase.FOCUS) e.focusSec else e.breakSec
        e.running = false
        e.completed = false
        return toSnapshot(e)
    }

    fun tick(
        cardId: String,
        nowElapsedMs: Long = SystemClock.elapsedRealtime(),
    ): Pair<Snapshot?, Boolean> {
        val e = entries[cardId] ?: return null to false
        if (!e.running) return toSnapshot(e) to false
        val deltaSec = ((nowElapsedMs - e.lastTickElapsedMs) / 1000L).toInt()
        if (deltaSec <= 0) return toSnapshot(e) to false
        e.lastTickElapsedMs += deltaSec * 1000L
        e.remainingSec = (e.remainingSec - deltaSec).coerceAtLeast(0)
        var justCompleted = false
        if (e.remainingSec == 0) {
            e.running = false
            e.completed = true
            justCompleted = true
        }
        return toSnapshot(e) to justCompleted
    }

    fun hasRunning(cardId: String): Boolean = entries[cardId]?.running == true

    private fun readLocalOverride(context: Context, cardId: String): Pair<Int, Int>? {
        val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val f = prefs.getInt("focus_$cardId", -1)
        val b = prefs.getInt("break_$cardId", -1)
        return if (f in 1..180 && b in 1..60) f to b else null
    }

    private fun toSnapshot(e: Entry): Snapshot {
        val total = if (e.phase == Phase.FOCUS) e.focusSec else e.breakSec
        return Snapshot(
            phase = e.phase,
            remainingSec = e.remainingSec.coerceIn(0, total),
            totalSec = total.coerceAtLeast(1),
            running = e.running,
            completed = e.completed,
        )
    }
}
