package dev.ondee.panel.service

import android.app.Activity
import android.content.Context
import android.os.Build
import android.os.PowerManager
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import android.view.View
import android.view.WindowManager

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

    fun applyKeepScreenOn(activity: Activity, enabled: Boolean) {
        if (enabled) {
            activity.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        } else {
            activity.window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
    }

    fun applyBrightness(activity: Activity, brightness: Float) {
        val attrs = activity.window.attributes
        if (attrs.screenBrightness != brightness) {
            attrs.screenBrightness = brightness
            activity.window.attributes = attrs
        }
    }

    fun enableShowWhenLockedAndTurnOn(activity: Activity) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O_MR1) {
            activity.setShowWhenLocked(true)
            activity.setTurnScreenOn(true)
        } else {
            @Suppress("DEPRECATION")
            activity.window.addFlags(
                WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED or
                    WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON
            )
        }
    }

    @Suppress("DEPRECATION")
    fun applyImmersiveMode(activity: Activity) {
        activity.window.decorView.systemUiVisibility =
            (View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or
                View.SYSTEM_UI_FLAG_FULLSCREEN or
                View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or
                View.SYSTEM_UI_FLAG_LAYOUT_STABLE or
                View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or
                View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION)
    }

    fun triggerHapticTick(context: Context) {
        try {
            val vibrator =
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    (context.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager)
                        ?.defaultVibrator
                } else {
                    @Suppress("DEPRECATION")
                    context.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
                }
            if (vibrator?.hasVibrator() == true) {
                vibrator.vibrate(
                    VibrationEffect.createOneShot(18L, VibrationEffect.DEFAULT_AMPLITUDE)
                )
            }
        } catch (_: Exception) {
            // Gracefully ignore on devices without vibration support.
        }
    }
}
