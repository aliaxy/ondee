package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import dev.ondee.panel.protocol.MetricLevel
import dev.ondee.panel.state.HostStatus

/**
 * ondée visual tokens: calm rain-night slate, moonlight white typography, clear-sky blue normal
 * state, dawn-amber warning, restrained coral critical, and pure-black low-glare standby clock.
 * Zero blur, zero drop-shadow.
 */
object OndeeTheme {
    const val BG = 0xFF0B0E14.toInt()
    const val SURFACE = 0xFF131823.toInt()
    const val SURFACE_ELEVATED = 0xFF1A2232.toInt()
    const val SURFACE_PRESSED = 0xFF222D42.toInt()
    const val BORDER = 0xFF222C3F.toInt()
    const val BORDER_ACTIVE = 0xFF385070.toInt()
    const val TRACK = 0xFF1C2434.toInt()

    const val TEXT_PRIMARY = 0xFFEDF2F9.toInt()
    const val TEXT_SECONDARY = 0xFF8B9BB4.toInt()
    const val TEXT_DIM = 0xFF56657D.toInt()

    const val ACCENT_MOON = 0xFF7DD3FC.toInt()
    const val ACCENT_SKY = 0xFF38BDF8.toInt()
    const val ACCENT_RAIN = 0xFF67E8F9.toInt()

    const val LEVEL_OK = ACCENT_MOON
    const val LEVEL_WARN = 0xFFF5B041.toInt()
    const val LEVEL_CRIT = 0xFFF06565.toInt()

    const val STATUS_ONLINE = 0xFF34D399.toInt()
    const val STATUS_CONNECTING = LEVEL_WARN
    const val STATUS_OFFLINE = TEXT_DIM

    const val SCRIM = 0xCC06080D.toInt()
    const val STANDBY_BG = 0xFF000000.toInt()
    const val STANDBY_TIME = 0xFFC5D2E3.toInt()
    const val STANDBY_SUB = 0xFF536278.toInt()

    fun levelColor(level: MetricLevel): Int =
        when (level) {
            MetricLevel.OK -> LEVEL_OK
            MetricLevel.WARN -> LEVEL_WARN
            MetricLevel.CRIT -> LEVEL_CRIT
        }

    fun statusColor(status: HostStatus): Int =
        when (status) {
            HostStatus.ONLINE -> STATUS_ONLINE
            HostStatus.CONNECTING -> STATUS_CONNECTING
            HostStatus.OFFLINE -> STATUS_OFFLINE
        }

    fun parseColorOrDefault(raw: String?, fallback: Int = ACCENT_SKY): Int {
        if (raw.isNullOrBlank()) return fallback
        return try {
            Color.parseColor(raw.trim())
        } catch (_: Exception) {
            fallback
        }
    }

    fun parseColorOrNull(raw: String?): Int? {
        if (raw.isNullOrBlank()) return null
        return try {
            Color.parseColor(raw.trim())
        } catch (_: Exception) {
            null
        }
    }

    fun blendColor(base: Int, tint: Int, ratio: Float): Int {
        val t = ratio.coerceIn(0f, 1f)
        val inv = 1f - t
        val r = (Color.red(base) * inv + Color.red(tint) * t).toInt().coerceIn(0, 255)
        val g = (Color.green(base) * inv + Color.green(tint) * t).toInt().coerceIn(0, 255)
        val b = (Color.blue(base) * inv + Color.blue(tint) * t).toInt().coerceIn(0, 255)
        return Color.rgb(r, g, b)
    }

    fun dp(context: Context, value: Float): Int =
        (value * context.resources.displayMetrics.density + 0.5f).toInt()

    fun dpF(context: Context, value: Float): Float =
        value * context.resources.displayMetrics.density

    fun roundedCardDrawable(
        context: Context,
        fillColor: Int = SURFACE,
        strokeColor: Int = BORDER,
        radiusDp: Float = 10f,
        strokeWidthDp: Float = 1f,
    ): GradientDrawable =
        GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = dpF(context, radiusDp)
            setColor(fillColor)
            if (strokeWidthDp > 0f) {
                setStroke(dp(context, strokeWidthDp).coerceAtLeast(1), strokeColor)
            }
        }

    fun circleDrawable(color: Int): GradientDrawable =
        GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(color)
        }
}
