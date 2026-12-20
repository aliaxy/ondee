package dev.ondee.panel.service

import android.content.Context
import android.os.PowerManager

/**
 * Acquires a brief 3-second screen wake pulse when a paired host returns online after auto-sleep.
 * Always bounded with a timeout so wake locks can never leak.
 */
object ScreenWakeHelper {
    @Suppress("DEPRECATION")
    fun pulseScreenWake(context: Context, durationMs: Long = 3_000L) {
        try {
            val pm =
                context.applicationContext.getSystemService(Context.POWER_SERVICE) as? PowerManager
                    ?: return
            val wakeLock =
                pm.newWakeLock(
                    PowerManager.SCREEN_BRIGHT_WAKE_LOCK or PowerManager.ACQUIRE_CAUSES_WAKEUP,
                    "ondee:host-wake",
                )
            wakeLock.setReferenceCounted(false)
            wakeLock.acquire(durationMs)
        } catch (_: Exception) {
            // Gracefully ignore if vendor ROM blocks screen wake locks.
        }
    }
}
