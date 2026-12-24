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
 * ondée visual tokens backed by the active [ThemePalette] (6 French sky-and-rain presets). Zero
 * runtime blur, zero drop-shadow, zero extra Bitmap heap.
 */
object OndeeTheme {
    @Volatile
    var current: ThemePalette = ThemePalette.LUEUR
        private set

    fun applyTheme(themeId: String?): Boolean {
        val next = ThemePalette.forId(themeId)
        if (current.id == next.id) return false
        current = next
        return true
    }

    val isLight: Boolean
        get() = current.isLight

    val BG: Int
        get() = current.bgTop

    val SURFACE: Int
        get() = current.surfaceBottom

    val SURFACE_ELEVATED: Int
        get() = current.surfaceElevated

    val SURFACE_PRESSED: Int
        get() = current.surfacePressed

    val BORDER: Int
        get() = current.border

    val BORDER_ACTIVE: Int
        get() = current.borderActive

    val TRACK: Int
        get() = current.track

    val TEXT_PRIMARY: Int
        get() = current.textPrimary

    val TEXT_SECONDARY: Int
        get() = current.textSecondary

    val TEXT_DIM: Int
        get() = current.textDim

    val ACCENT_MOON: Int
        get() = current.accentMoon

    val ACCENT_SKY: Int
        get() = current.accentSky

    val ACCENT_RAIN: Int
        get() = current.accentRain

    val SEMANTIC_CPU: Int
        get() = current.semanticCpu

    val SEMANTIC_GPU: Int
        get() = current.semanticGpu

    val SEMANTIC_RAM: Int
        get() = current.semanticRam

    val SEMANTIC_DISK: Int
        get() = current.semanticDisk

    val SEMANTIC_NET_UP: Int
        get() = current.semanticNetUp

    val SEMANTIC_NET_DOWN: Int
        get() = current.semanticNetDown

    val BADGE_FILL: Int
        get() = current.badgeFill

    val BADGE_STROKE: Int
        get() = current.badgeStroke

    val BADGE_TEXT: Int
        get() = current.badgeText

    val LEVEL_OK: Int
        get() = current.accentMoon

    val LEVEL_WARN: Int
        get() = current.levelWarn

    val LEVEL_CRIT: Int
        get() = current.levelCrit

    val STATUS_ONLINE: Int
        get() = current.statusOnline

    val STATUS_CONNECTING: Int
        get() = current.levelWarn

    val STATUS_OFFLINE: Int
        get() = current.textDim

    val SCRIM: Int
        get() = current.scrim

    const val STANDBY_BG: Int = 0xFF000000.toInt()

    val STANDBY_TIME: Int
        get() = current.standbyTime

    val STANDBY_SUB: Int
        get() = current.standbySub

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
        if (raw.isNullOrBlank()) return current.adaptAccent(fallback)
        return try {
            current.adaptAccent(Color.parseColor(raw.trim()))
        } catch (_: Exception) {
            current.adaptAccent(fallback)
        }
    }

    fun parseColorOrNull(raw: String?): Int? {
        if (raw.isNullOrBlank()) return null
        return try {
            current.adaptAccent(Color.parseColor(raw.trim()))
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

    /**
     * Static zero-allocation sky-and-rain gradient canvas backdrop for the active [ThemePalette].
     */
    fun canvasBackdropDrawable(): Drawable {
        val p = current
        return GradientDrawable(
            GradientDrawable.Orientation.TL_BR,
            intArrayOf(p.bgTop, p.bgMid, p.bgBottom),
        )
    }

    /**
     * Zero-blur vector refractive glass card drawable: subtle vertical translucent glass fill, 1px
     * outer border, and delicate top specular sheen band. Falls back to crisp flat rounded rect
     * when custom fills/strokes are passed.
     */
    fun roundedCardDrawable(
        context: Context,
        fillColor: Int = SURFACE,
        strokeColor: Int = BORDER,
        radiusDp: Float = 10f,
        strokeWidthDp: Float = 1f,
    ): Drawable {
        val p = current
        val radiusPx = dpF(context, radiusDp)
        val strokePx = if (strokeWidthDp > 0f) dp(context, strokeWidthDp).coerceAtLeast(1) else 0

        if (fillColor == p.surfaceBottom && (strokeColor == p.border || strokeWidthDp <= 0f)) {
            val base =
                GradientDrawable(
                        GradientDrawable.Orientation.TOP_BOTTOM,
                        intArrayOf(p.surfaceTop, p.surfaceBottom),
                    )
                    .apply {
                        shape = GradientDrawable.RECTANGLE
                        cornerRadius = radiusPx
                        if (strokePx > 0) {
                            setStroke(strokePx, strokeColor)
                        }
                    }
            if (strokePx == 0) return base

            val topRim =
                GradientDrawable(
                        GradientDrawable.Orientation.TOP_BOTTOM,
                        intArrayOf(p.specularTop, p.sheenTop, 0x00FFFFFF),
                    )
                    .apply {
                        shape = GradientDrawable.RECTANGLE
                        cornerRadius = (radiusPx - strokePx).coerceAtLeast(0f)
                    }
            return LayerDrawable(arrayOf(base, topRim)).apply {
                setLayerInset(1, strokePx, strokePx, strokePx, strokePx)
            }
        }

        return GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = radiusPx
            setColor(fillColor)
            if (strokePx > 0) {
                setStroke(strokePx, strokeColor)
            }
        }
    }

    /**
     * Static vector specular-glass tile drawable (subtle vertical tint gradient + delicate 1dp
     * refractive edge + top specular highlight). Zero runtime blur, zero per-frame allocations.
     */
    fun glassTileDrawable(
        context: Context,
        accentColor: Int?,
        pressed: Boolean = false,
        radiusDp: Float = 10f,
    ): Drawable {
        val p = current
        val adaptedAccent = accentColor?.let { p.adaptAccent(it) }
        val baseTop = if (pressed) p.surfacePressed else p.surfaceElevated
        val baseBottom = if (pressed) p.surfaceElevated else p.surfaceBottom
        val baseStroke = if (pressed) p.borderActive else p.border

        val topRatio =
            if (p.isLight) (if (pressed) 0.22f else 0.12f) else (if (pressed) 0.28f else 0.18f)
        val bottomRatio =
            if (p.isLight) (if (pressed) 0.10f else 0.04f) else (if (pressed) 0.12f else 0.06f)
        val strokeRatio = if (pressed) 0.50f else 0.30f

        val topFill =
            if (adaptedAccent != null) blendColor(baseTop, adaptedAccent, topRatio) else baseTop
        val bottomFill =
            if (adaptedAccent != null) blendColor(baseBottom, adaptedAccent, bottomRatio)
            else baseBottom
        val strokeColor =
            if (adaptedAccent != null) blendColor(baseStroke, adaptedAccent, strokeRatio)
            else baseStroke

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

        val sheenTop = if (pressed) p.specularTop else p.sheenTop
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

    fun pillBadgeDrawable(context: Context): Drawable =
        roundedCardDrawable(
            context = context,
            fillColor = BADGE_FILL,
            strokeColor = BADGE_STROKE,
            radiusDp = 999f,
            strokeWidthDp = 0.8f,
        )

    fun tintedPillDrawable(context: Context, accentColor: Int): Drawable {
        val adapted = current.adaptAccent(accentColor)
        return roundedCardDrawable(
            context = context,
            fillColor = blendColor(BADGE_FILL, adapted, if (isLight) 0.12f else 0.14f),
            strokeColor = blendColor(BADGE_STROKE, adapted, 0.42f),
            radiusDp = 999f,
            strokeWidthDp = 0.8f,
        )
    }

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
