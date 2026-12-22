package dev.ondee.panel.ui

import android.os.SystemClock

/**
 * Lightweight in-memory store keeping Pomodoro countdown state alive across CanvasPageView
 * off-screen dematerialization (page swipes) with zero network traffic.
 */
object PomodoroStateStore {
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
    )

    private val entries = HashMap<String, Entry>()

    fun configure(cardId: String, focusMin: Int, breakMin: Int): Snapshot {
        val fSec = focusMin.coerceIn(1, 180) * 60
        val bSec = breakMin.coerceIn(1, 60) * 60
        val e =
            entries.getOrPut(cardId) {
                Entry(focusSec = fSec, breakSec = bSec, remainingSec = fSec)
            }
        if (e.focusSec != fSec || e.breakSec != bSec) {
            e.focusSec = fSec
            e.breakSec = bSec
            if (!e.running && !e.completed) {
                e.remainingSec = if (e.phase == Phase.FOCUS) fSec else bSec
            }
        }
        return toSnapshot(e)
    }

    fun toggleRun(cardId: String): Snapshot? {
        val e = entries[cardId] ?: return null
        if (e.completed) {
            // Advance from completed state into the next phase and start immediately.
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

    /** Advances running timers using monotonic elapsedRealtime; returns true if just completed. */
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
