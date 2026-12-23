package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.LayerDrawable
import android.text.format.DateFormat
import dev.ondee.panel.protocol.MetricLevel
import dev.ondee.panel.state.HostStatus
import java.text.SimpleDateFormat
import java.util.Locale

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

    const val SEMANTIC_CPU = 0xFF34D399.toInt()
    const val SEMANTIC_GPU = 0xFFA3E635.toInt()
    const val SEMANTIC_RAM = 0xFFA78BFA.toInt()
    const val SEMANTIC_DISK = 0xFF94A3B8.toInt()
    const val SEMANTIC_NET_UP = 0xFF38BDF8.toInt()
    const val SEMANTIC_NET_DOWN = 0xFFF59E0B.toInt()

    const val BADGE_FILL = 0xFF1B2434.toInt()
    const val BADGE_STROKE = 0xFF2B3A52.toInt()
    const val BADGE_TEXT = 0xFFCBD5E1.toInt()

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

    /**
     * Static frosted-glass tile drawable (subtle vertical tint gradient + delicate 1dp glass edge +
     * top specular highlight). Zero runtime blur, zero per-frame allocations.
     */
    fun glassTileDrawable(
        context: Context,
        accentColor: Int?,
        pressed: Boolean = false,
        radiusDp: Float = 10f,
    ): Drawable {
        val baseTop = if (pressed) 0xFF253248.toInt() else 0xFF1D2638.toInt()
        val baseBottom = if (pressed) 0xFF182132.toInt() else 0xFF121824.toInt()
        val baseStroke = if (pressed) 0xFF476285.toInt() else 0xFF2B3850.toInt()

        val topFill =
            if (accentColor != null) {
                blendColor(baseTop, accentColor, if (pressed) 0.28f else 0.18f)
            } else {
                baseTop
            }
        val bottomFill =
            if (accentColor != null) {
                blendColor(baseBottom, accentColor, if (pressed) 0.12f else 0.06f)
            } else {
                baseBottom
            }
        val strokeColor =
            if (accentColor != null) {
                blendColor(baseStroke, accentColor, if (pressed) 0.50f else 0.30f)
            } else {
                baseStroke
            }

        val radiusPx = dpF(context, radiusDp)
        val strokePx = dp(context, 1f).coerceAtLeast(1)

        val base =
            GradientDrawable(
                    GradientDrawable.Orientation.TOP_BOTTOM,
                    intArrayOf(topFill, bottomFill),
                )
                .apply {
                    shape = GradientDrawable.RECTANGLE
                    cornerRadius = radiusPx
                    setStroke(strokePx, strokeColor)
                }

        val sheenTop = if (pressed) 0x22FFFFFF else 0x14FFFFFF
        val sheen =
            GradientDrawable(
                    GradientDrawable.Orientation.TOP_BOTTOM,
                    intArrayOf(sheenTop, 0x00FFFFFF),
                )
                .apply {
                    shape = GradientDrawable.RECTANGLE
                    cornerRadius = (radiusPx - strokePx).coerceAtLeast(0f)
                }

        return LayerDrawable(arrayOf(base, sheen)).apply {
            setLayerInset(1, strokePx, strokePx, strokePx, strokePx)
        }
    }

    fun pillBadgeDrawable(context: Context): GradientDrawable =
        roundedCardDrawable(
            context = context,
            fillColor = BADGE_FILL,
            strokeColor = BADGE_STROKE,
            radiusDp = 999f,
            strokeWidthDp = 0.8f,
        )

    fun tintedPillDrawable(context: Context, accentColor: Int): GradientDrawable =
        roundedCardDrawable(
            context = context,
            fillColor = blendColor(BADGE_FILL, accentColor, 0.14f),
            strokeColor = blendColor(BADGE_STROKE, accentColor, 0.42f),
            radiusDp = 999f,
            strokeWidthDp = 0.8f,
        )

    fun circleDrawable(color: Int): GradientDrawable =
        GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(color)
        }

    fun localizedShortDateFormat(locale: Locale = Locale.getDefault()): SimpleDateFormat {
        val pattern =
            DateFormat.getBestDateTimePattern(locale, "MMMdEEE").takeIf { !it.isNullOrBlank() }
                ?: if (locale.language == Locale.CHINESE.language) "M月d日EEE" else "EEE, MMM d"
        return SimpleDateFormat(pattern, locale)
    }
}
