package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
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

    fun withAlpha(color: Int, alpha: Int): Int =
        Color.argb(alpha.coerceIn(0, 255), Color.red(color), Color.green(color), Color.blue(color))

    fun blendColor(base: Int, tint: Int, ratio: Float): Int {
        val t = ratio.coerceIn(0f, 1f)
        val inv = 1f - t
        val a = (Color.alpha(base) * inv + Color.alpha(tint) * t).toInt().coerceIn(0, 255)
        val r = (Color.red(base) * inv + Color.red(tint) * t).toInt().coerceIn(0, 255)
        val g = (Color.green(base) * inv + Color.green(tint) * t).toInt().coerceIn(0, 255)
        val b = (Color.blue(base) * inv + Color.blue(tint) * t).toInt().coerceIn(0, 255)
        return Color.argb(a, r, g, b)
    }

    fun dp(context: Context, value: Float): Int =
        (value * context.resources.displayMetrics.density + 0.5f).toInt()

    fun dpF(context: Context, value: Float): Float =
        value * context.resources.displayMetrics.density

    /** Static zero-blur atmospheric sky-and-rain gradient + radial light pool canvas backdrop. */
    fun canvasBackdropDrawable(): Drawable = SkyBackdropDrawable(current)

    /**
     * Zero-blur optical Liquid Glass card drawable: translucent vertical glass fill, clipped
     * top-22% sheen band, and 1dp diagonal specular rim. Falls back to crisp flat rounded rect when
     * custom fills/strokes are passed.
     */
    fun roundedCardDrawable(
        context: Context,
        fillColor: Int = SURFACE,
        strokeColor: Int = BORDER,
        radiusDp: Float = 13f,
        strokeWidthDp: Float = 1f,
    ): Drawable {
        val p = current
        if (fillColor == p.surfaceBottom && (strokeColor == p.border || strokeWidthDp <= 0f)) {
            return LiquidGlassCardDrawable(
                context = context,
                palette = p,
                radiusDp = radiusDp,
                strokeWidthDp = strokeWidthDp,
                borderless = strokeWidthDp <= 0f,
            )
        }
        val radiusPx = dpF(context, radiusDp)
        val strokePx = if (strokeWidthDp > 0f) dp(context, strokeWidthDp).coerceAtLeast(1) else 0
        return GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = radiusPx
            setColor(fillColor)
            if (strokePx > 0) {
                setStroke(strokePx, strokeColor)
            }
        }
    }

    /** Explicit optical glass card with optional borderless mode and semantic alert rim. */
    fun glassCardDrawable(
        context: Context,
        radiusDp: Float = 13f,
        borderless: Boolean = false,
        alertRimColor: Int? = null,
    ): LiquidGlassCardDrawable =
        LiquidGlassCardDrawable(
            context = context,
            palette = current,
            radiusDp = radiusDp,
            strokeWidthDp = 1f,
            borderless = borderless,
            alertRimColor = alertRimColor,
        )

    /**
     * Translucent inner pocket glass drawable for nested sub-tiles (StatsQuad, StatPair, Lyrics).
     */
    fun subTileDrawable(context: Context, radiusDp: Float = 9f): Drawable {
        val p = current
        return GlassPillDrawable(
            context = context,
            topFill = p.surfaceElevated,
            bottomFill = p.surfaceBottom,
            strokeColor = p.border,
            radiusDp = radiusDp,
            strokeWidthDp = 0.85f,
        )
    }

    /**
     * Translucent floating glass micro-pill / circular button drawable (Top Chrome, Media, Vol).
     */
    fun glassPillDrawable(
        context: Context,
        radiusDp: Float = 999f,
        accentColor: Int? = null,
    ): Drawable {
        val p = current
        if (accentColor != null) {
            val adapted = p.adaptAccent(accentColor)
            return GlassPillDrawable(
                context = context,
                topFill = withAlpha(adapted, if (p.isLight) 0x26 else 0x2C),
                bottomFill = withAlpha(adapted, if (p.isLight) 0x1A else 0x1E),
                strokeColor = withAlpha(adapted, if (p.isLight) 0x88 else 0x99),
                radiusDp = radiusDp,
                strokeWidthDp = 1f,
            )
        }
        return GlassPillDrawable(
            context = context,
            topFill = p.pillTop,
            bottomFill = p.pillBottom,
            strokeColor = p.pillRim,
            radiusDp = radiusDp,
            strokeWidthDp = 0.9f,
        )
    }

    /** Solid gradient primary accent capsule/circle drawable (Media Play, Pomodoro Start). */
    fun primaryPillDrawable(context: Context, radiusDp: Float = 999f): Drawable {
        val p = current
        return GlassPillDrawable(
            context = context,
            topFill = p.accentMoon,
            bottomFill = p.accentSky,
            strokeColor = 0x52FFFFFF,
            radiusDp = radiusDp,
            strokeWidthDp = 0.9f,
        )
    }

    /** Subtle translucent semantic icon backing tray (Action Grid & Action Tile). */
    fun iconWellDrawable(
        context: Context,
        accentColor: Int,
        radiusDp: Float = 8f,
    ): Drawable {
        val adapted = current.adaptAccent(accentColor)
        return GlassPillDrawable(
            context = context,
            topFill = withAlpha(adapted, if (isLight) 0x24 else 0x28),
            bottomFill = withAlpha(adapted, if (isLight) 0x16 else 0x1C),
            strokeColor = withAlpha(adapted, if (isLight) 0x48 else 0x4D),
            radiusDp = radiusDp,
            strokeWidthDp = 0.85f,
        )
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
        val baseTop = if (pressed) p.surfacePressed else p.pillTop
        val baseBottom = if (pressed) p.surfaceElevated else p.pillBottom
        val baseStroke = if (pressed) p.borderActive else p.pillRim

        val topRatio =
            if (p.isLight) (if (pressed) 0.22f else 0.10f) else (if (pressed) 0.26f else 0.14f)
        val bottomRatio =
            if (p.isLight) (if (pressed) 0.10f else 0.04f) else (if (pressed) 0.12f else 0.06f)
        val strokeRatio = if (pressed) 0.50f else 0.28f

        val topFill =
            if (adaptedAccent != null) blendColor(baseTop, adaptedAccent, topRatio) else baseTop
        val bottomFill =
            if (adaptedAccent != null) blendColor(baseBottom, adaptedAccent, bottomRatio)
            else baseBottom
        val strokeColor =
            if (adaptedAccent != null) blendColor(baseStroke, adaptedAccent, strokeRatio)
            else baseStroke

        return GlassPillDrawable(
            context = context,
            topFill = topFill,
            bottomFill = bottomFill,
            strokeColor = strokeColor,
            radiusDp = radiusDp,
            strokeWidthDp = 0.9f,
        )
    }

    fun pillBadgeDrawable(context: Context): Drawable =
        GlassPillDrawable(
            context = context,
            topFill = BADGE_FILL,
            bottomFill = BADGE_FILL,
            strokeColor = BADGE_STROKE,
            radiusDp = 999f,
            strokeWidthDp = 0.8f,
        )

    fun tintedPillDrawable(context: Context, accentColor: Int): Drawable {
        val adapted = current.adaptAccent(accentColor)
        return GlassPillDrawable(
            context = context,
            topFill = withAlpha(adapted, if (isLight) 0x22 else 0x26),
            bottomFill = withAlpha(adapted, if (isLight) 0x1A else 0x1E),
            strokeColor = withAlpha(adapted, if (isLight) 0x5C else 0x66),
            radiusDp = 999f,
            strokeWidthDp = 0.85f,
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
