package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.DashPathEffect
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.drawable.Drawable
import android.view.View
import java.util.Locale
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos

/**
 * Localizes canonical Open-Meteo English weather condition tokens when system locale is Chinese.
 */
internal fun localizeWeatherCondition(raw: String, icon: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return ""
    if (Locale.getDefault().language != Locale.CHINESE.language) return trimmed
    return when (trimmed.lowercase()) {
        "clear" -> if (icon.equals("moon", ignoreCase = true)) "晴夜" else "晴朗"
        "partly cloudy" -> "多云"
        "cloudy",
        "overcast" -> "阴天"
        "fog" -> "有雾"
        "drizzle" -> "细雨"
        "rain",
        "light rain",
        "heavy rain" -> "降雨"
        "snow",
        "light snow",
        "heavy snow" -> "降雪"
        "storm",
        "thunderstorm" -> "雷暴"
        else -> trimmed
    }
}

/** Localizes US EPA AQI grade labels into concise Chinese when system locale is Chinese. */
internal fun localizeAqiLabel(raw: String, compact: Boolean = false): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return ""
    if (Locale.getDefault().language != Locale.CHINESE.language) return trimmed
    return when (trimmed.lowercase()) {
        "good" -> "优"
        "moderate",
        "fair" -> "良"
        "sensitive",
        "poor" -> if (compact) "轻度" else "轻度污染"
        "unhealthy" -> if (compact) "中度" else "中度污染"
        "very unhealthy",
        "very poor" -> if (compact) "重度" else "重度污染"
        "hazardous" -> if (compact) "严重" else "严重污染"
        else -> trimmed
    }
}

/**
 * Returns restrained (14%-22% alpha) primary & secondary sky atmosphere wash colors corresponding
 * to a weather condition icon so Liquid Glass weather cards convey sky tone while remaining
 * harmonious with all 6 Ondee themes.
 */
internal fun weatherAtmospherePair(icon: String): Pair<Int, Int> {
    val light = OndeeTheme.isLight
    val a1 = if (light) 0x26 else 0x2E
    val a2 = if (light) 0x16 else 0x1C
    return when (icon.trim().lowercase()) {
        "sun",
        "partly_cloudy" -> OndeeTheme.withAlpha(0xFBBF24, a1) to OndeeTheme.withAlpha(0x38BDF8, a2)
        "rain",
        "storm" -> OndeeTheme.withAlpha(0x38BDF8, a1) to OndeeTheme.withAlpha(0x475569, a2)
        "moon" -> OndeeTheme.withAlpha(0x818CF8, a1) to OndeeTheme.withAlpha(0x38BDF8, a2)
        "snow" -> OndeeTheme.withAlpha(0xBAE6FD, a1) to OndeeTheme.withAlpha(0x94A3B8, a2)
        "dusk" -> OndeeTheme.withAlpha(0xF59E0B, a1) to OndeeTheme.withAlpha(0x6366F1, a2)
        else -> OndeeTheme.withAlpha(0x94A3B8, a1) to OndeeTheme.withAlpha(0x38BDF8, a2)
    }
}

/**
 * Pure-Canvas smooth cubic Bezier temperature curve rendered seamlessly inside Apple-style
 * frameless hourly forecast strips. Zero per-frame allocations.
 */
internal class HourlyTempCurveView(context: Context) : View(context) {
    private var temps: List<Float> = emptyList()
    private val linePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1.8f)
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
        }
    private val dotPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val haloPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val curvePath = Path()
    private val padY = OndeeTheme.dpF(context, 4.5f)
    private val dotR = OndeeTheme.dpF(context, 2.2f)
    private var lastW = 0f

    fun setTemps(values: List<Float>) {
        if (temps == values) return
        temps = values
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        if (temps.size < 2) return
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 8f || h <= 6f) return

        val cool = if (OndeeTheme.isLight) 0xFF0284C7.toInt() else 0xFF7DD3FC.toInt()
        val warm = if (OndeeTheme.isLight) 0xFFD97706.toInt() else 0xFFFBBF24.toInt()
        if (lastW != w) {
            lastW = w
            linePaint.shader =
                LinearGradient(
                    0f,
                    0f,
                    w,
                    0f,
                    intArrayOf(cool, warm, cool),
                    floatArrayOf(0f, 0.55f, 1f),
                    Shader.TileMode.CLAMP,
                )
        }

        val minT = temps.minOrNull() ?: 0f
        val maxT = temps.maxOrNull() ?: 1f
        val span = (maxT - minT).coerceAtLeast(1f)
        val count = temps.size
        val colW = w / count.toFloat()
        val usableH = (h - padY * 2f).coerceAtLeast(2f)

        fun ptX(i: Int): Float = colW * (i + 0.5f)
        fun ptY(i: Int): Float = h - padY - ((temps[i] - minT) / span) * usableH

        curvePath.reset()
        curvePath.moveTo(ptX(0), ptY(0))
        for (i in 1 until count) {
            val x0 = ptX(i - 1)
            val y0 = ptY(i - 1)
            val x1 = ptX(i)
            val y1 = ptY(i)
            val mx = (x0 + x1) * 0.5f
            curvePath.cubicTo(mx, y0, mx, y1, x1, y1)
        }
        canvas.drawPath(curvePath, linePaint)

        haloPaint.color = OndeeTheme.withAlpha(cool, 0x45)
        dotPaint.color = cool
        canvas.drawCircle(ptX(0), ptY(0), dotR * 2.0f, haloPaint)
        canvas.drawCircle(ptX(0), ptY(0), dotR * 1.15f, dotPaint)

        dotPaint.color = OndeeTheme.withAlpha(cool, 0xD8)
        for (i in 1 until count) {
            canvas.drawCircle(ptX(i), ptY(i), dotR * 0.85f, dotPaint)
        }
    }
}

/**
 * Pure-Canvas Apple Weather 5-segment rainbow AQI spectrum bar with glowing white indicator dot.
 */
internal class AqiSpectrumBarView(context: Context) : View(context) {
    private var aqiValue = 0
    private val barPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val ringPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val dotPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = 0xFFFFFFFF.toInt()
        }
    private val barRect = RectF()
    private val barHeight = OndeeTheme.dpF(context, 5.5f)
    private val dotRadius = OndeeTheme.dpF(context, 4.2f)
    private var lastW = 0f

    fun setAqi(aqi: Int) {
        if (aqiValue == aqi) return
        aqiValue = aqi
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 12f || h <= 6f) return

        val cy = h * 0.5f
        val halfBar = barHeight * 0.5f
        barRect.set(0f, cy - halfBar, w, cy + halfBar)
        if (lastW != w) {
            lastW = w
            barPaint.shader =
                LinearGradient(
                    0f,
                    0f,
                    w,
                    0f,
                    SPECTRUM_COLORS,
                    SPECTRUM_STOPS,
                    Shader.TileMode.CLAMP,
                )
        }
        canvas.drawRoundRect(barRect, halfBar, halfBar, barPaint)

        if (aqiValue > 0) {
            val frac = (aqiValue / 300f).coerceIn(0.03f, 0.97f)
            val cx = (dotRadius + 1f) + frac * (w - (dotRadius + 1f) * 2f)
            ringPaint.color = if (OndeeTheme.isLight) 0xB80F172A.toInt() else 0xE60B1322.toInt()
            canvas.drawCircle(cx, cy, dotRadius + OndeeTheme.dpF(context, 1.5f), ringPaint)
            canvas.drawCircle(cx, cy, dotRadius, dotPaint)
        }
    }

    companion object {
        private val SPECTRUM_COLORS =
            intArrayOf(
                0xFF34D399.toInt(),
                0xFFFACC15.toInt(),
                0xFFFB923C.toInt(),
                0xFFF43F5E.toInt(),
                0xFFA855F7.toInt(),
            )
        private val SPECTRUM_STOPS = floatArrayOf(0f, 0.24f, 0.48f, 0.74f, 1f)
    }
}

/**
 * Pure-Canvas Apple Weather 24h sinusoidal horizon daylight wave: dips below the dashed horizon
 * line at night in cool slate, rises above in warm amber with a vertical daylight glow wash clipped
 * strictly above the horizon, and places the live sun orb accurately along the 24-hour cycle.
 */
internal class SinusoidSunWaveView(context: Context) : View(context) {
    private var sunCycle24 = 0.58f
    private val horizonPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1f)
            pathEffect = DashPathEffect(floatArrayOf(5f, 4f), 0f)
        }
    private val nightPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1.8f)
            strokeCap = Paint.Cap.ROUND
        }
    private val dayPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 2.2f)
            strokeCap = Paint.Cap.ROUND
        }
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val haloPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val sunPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val sunRimPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1.2f)
            color = 0xFFFFFFFF.toInt()
        }
    private val wavePath = Path()
    private val fillPath = Path()
    private val sunRadius = OndeeTheme.dpF(context, 4f)
    private var lastFillH = 0f

    fun setSunCycle(u24: Float) {
        val clamped = u24.coerceIn(0f, 1f)
        if (sunCycle24 == clamped) return
        sunCycle24 = clamped
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 12f || h <= 12f) return

        val padX = sunRadius * 1.6f
        val horY = h * 0.62f
        val amp = (h * 0.37f).coerceAtLeast(4f)
        val warm = if (OndeeTheme.isLight) 0xFFD97706.toInt() else 0xFFFBBF24.toInt()
        val nightCol = if (OndeeTheme.isLight) 0x6B475569 else 0x6B94A3B8
        val horCol = if (OndeeTheme.isLight) 0x330F172A else 0x3DE2E8F0

        horizonPaint.color = horCol
        nightPaint.color = nightCol
        dayPaint.color = warm

        if (lastFillH != h) {
            lastFillH = h
            fillPaint.shader =
                LinearGradient(
                    0f,
                    (horY - amp).coerceAtLeast(0f),
                    0f,
                    horY,
                    intArrayOf(OndeeTheme.withAlpha(warm, 0x52), 0x00000000),
                    null,
                    Shader.TileMode.CLAMP,
                )
        }

        wavePath.reset()
        val steps = 48
        val usableW = w - padX * 2f
        for (i in 0..steps) {
            val u = i.toFloat() / steps.toFloat()
            val x = padX + u * usableW
            val y = horY - (-cos(u * PI * 2.0)).toFloat() * amp
            if (i == 0) wavePath.moveTo(x, y) else wavePath.lineTo(x, y)
        }

        // Full curve (night segments show below horizon)
        canvas.drawPath(wavePath, nightPaint)

        // Daylight warm dome + luminous curve clipped strictly above horizon
        fillPath.reset()
        fillPath.addPath(wavePath)
        fillPath.lineTo(w - padX, horY)
        fillPath.lineTo(padX, horY)
        fillPath.close()

        canvas.save()
        canvas.clipRect(0f, 0f, w, horY)
        canvas.drawPath(fillPath, fillPaint)
        canvas.drawPath(wavePath, dayPaint)
        canvas.restore()

        // Horizon line
        canvas.drawLine(padX * 0.3f, horY, w - padX * 0.3f, horY, horizonPaint)

        // Live sun marker
        val sx = padX + sunCycle24 * usableW
        val sy = horY - (-cos(sunCycle24 * PI * 2.0)).toFloat() * amp
        val above = sy <= horY
        haloPaint.color = OndeeTheme.withAlpha(if (above) warm else nightCol, 0x44)
        sunPaint.color = if (above) warm else 0xFFCBD5E1.toInt()
        canvas.drawCircle(sx, sy, sunRadius * 1.85f, haloPaint)
        canvas.drawCircle(sx, sy, sunRadius, sunPaint)
        canvas.drawCircle(sx, sy, sunRadius, sunRimPaint)
    }
}

/**
 * Pure-Canvas mathematically accurate lunar phase disc (phase in 0.0..1.0: 0=new, 0.25=first qtr,
 * 0.5=full, 0.75=last qtr). Zero emoji, zero bitmap allocations.
 */
internal class MoonPhaseDrawable(private val phase: Double) : Drawable() {
    private val darkPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val litPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val rimPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
        }
    private val clipPath = Path()
    private val oval = RectF()

    override fun draw(canvas: Canvas) {
        val b = bounds
        val size = minOf(b.width(), b.height()).toFloat()
        if (size <= 2f) return
        val cx = b.exactCenterX()
        val cy = b.exactCenterY()
        val r = size * 0.44f
        val light = OndeeTheme.isLight
        val litCol = if (light) 0xFF6366F1.toInt() else 0xFFF8E7B5.toInt()
        darkPaint.color = if (light) 0x240F172A else 0x3394A3B8
        litPaint.color = litCol
        rimPaint.color = OndeeTheme.withAlpha(litCol, if (light) 0x66 else 0x70)
        rimPaint.strokeWidth = (size * 0.055f).coerceAtLeast(1f)

        canvas.drawCircle(cx, cy, r, darkPaint)

        val norm = ((phase % 1.0) + 1.0) % 1.0
        if (norm in 0.02..0.98) {
            clipPath.reset()
            clipPath.addCircle(cx, cy, r, Path.Direction.CW)
            canvas.save()
            canvas.clipPath(clipPath)
            if (abs(norm - 0.5) < 0.02) {
                canvas.drawCircle(cx, cy, r, litPaint)
            } else {
                val waxing = norm <= 0.5
                val k = cos(norm * PI * 2.0) // +1 new, 0 quarter, -1 full
                val rx = (abs(k) * r).toFloat()
                // Fill lit hemisphere
                if (waxing) {
                    canvas.drawRect(cx, cy - r, cx + r, cy + r, litPaint)
                } else {
                    canvas.drawRect(cx - r, cy - r, cx, cy + r, litPaint)
                }
                // Carve crescent (dark oval) or extend gibbous (lit oval)
                oval.set(cx - rx, cy - r, cx + rx, cy + r)
                val termPaint = if (k > 0.0) darkPaint else litPaint
                canvas.drawOval(oval, termPaint)
            }
            canvas.restore()
        }
        canvas.drawCircle(cx, cy, r, rimPaint)
    }

    override fun setAlpha(alpha: Int) {
        darkPaint.alpha = alpha
        litPaint.alpha = alpha
        rimPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        litPaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}

/**
 * Tiny crisp SF-Symbols-inspired micro-glyphs for weather headers & chips: "loc_pin", "wind",
 * "sunrise", "sunset".
 */
internal class WeatherMicroGlyphDrawable(
    private val kind: String,
    color: Int,
) : Drawable() {
    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
            this.color = color
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            this.color = color
        }
    private val path = Path()
    private val oval = RectF()

    override fun draw(canvas: Canvas) {
        val b = bounds
        val sz = minOf(b.width(), b.height()).toFloat()
        if (sz <= 1f) return
        val u = sz / 24f
        val ox = b.left + (b.width() - sz) * 0.5f
        val oy = b.top + (b.height() - sz) * 0.5f
        strokePaint.strokeWidth = (sz * 0.09f).coerceAtLeast(1.2f)
        fun x(v: Float) = ox + v * u
        fun y(v: Float) = oy + v * u

        when (kind) {
            "loc_pin" -> {
                path.reset()
                path.moveTo(x(21f), y(3f))
                path.lineTo(x(3f), y(10.5f))
                path.lineTo(x(10.5f), y(13.2f))
                path.lineTo(x(13.2f), y(20.8f))
                path.close()
                canvas.drawPath(path, fillPaint)
            }
            "wind" -> {
                canvas.drawLine(x(3f), y(8.5f), x(15f), y(8.5f), strokePaint)
                canvas.drawLine(x(3f), y(12.5f), x(20f), y(12.5f), strokePaint)
                canvas.drawLine(x(3f), y(16.5f), x(13f), y(16.5f), strokePaint)
            }
            else -> {
                val up = kind == "sunrise"
                canvas.drawLine(x(12f), y(3.5f), x(12f), y(9.5f), strokePaint)
                if (up) {
                    canvas.drawLine(x(9f), y(6.5f), x(12f), y(3.5f), strokePaint)
                    canvas.drawLine(x(15f), y(6.5f), x(12f), y(3.5f), strokePaint)
                } else {
                    canvas.drawLine(x(9f), y(6.5f), x(12f), y(9.5f), strokePaint)
                    canvas.drawLine(x(15f), y(6.5f), x(12f), y(9.5f), strokePaint)
                }
                oval.set(x(5f), y(11.5f), x(19f), y(25.5f))
                canvas.drawArc(oval, 180f, 180f, false, strokePaint)
                canvas.drawLine(x(2.5f), y(18.5f), x(21.5f), y(18.5f), strokePaint)
            }
        }
    }

    override fun setAlpha(alpha: Int) {
        strokePaint.alpha = alpha
        fillPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        strokePaint.colorFilter = colorFilter
        fillPaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}
