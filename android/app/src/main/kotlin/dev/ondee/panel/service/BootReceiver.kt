package dev.ondee.panel.service

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import dev.ondee.panel.MainActivity

/**
 * Launches the ondee desk panel automatically on device boot (BOOT_COMPLETED). Leaves stock
 * launcher and voice daemons (e.g. MicoLauncher / MiVpmService on LX04) untouched.
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        val action = intent?.action ?: return
        if (action != Intent.ACTION_BOOT_COMPLETED && action != QUICKBOOT_ACTION) {
            return
        }
        try {
            val launch =
                Intent(context, MainActivity::class.java).apply {
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                }
            context.startActivity(launch)
        } catch (_: Exception) {
            // Android 10+ may restrict background Activity start without SYSTEM_ALERT_WINDOW;
            // works directly on Android 8.1 (LX04).
        }
    }

    companion object {
        private const val QUICKBOOT_ACTION = "android.intent.action.QUICKBOOT_POWERON"
    }
}
