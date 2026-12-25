package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RadialGradient
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.drawable.Drawable

/**
 * Pure-Canvas zero-blur atmospheric sky backdrop: diagonal base gradient plus two cached soft
 * radial light pools so translucent Liquid Glass cards floating on top refract real color depth.
 * Zero blur, zero extra Bitmap heap, zero per-frame allocations (shaders rebuild only on resize).
 */
class SkyBackdropDrawable(private val palette: ThemePalette) : Drawable() {
    private val basePaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val orbTopPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val orbBottomPaint = Paint(Paint.ANTI_ALIAS_FLAG)

    override fun onBoundsChange(bounds: Rect) {
        super.onBoundsChange(bounds)
        val w = bounds.width().toFloat()
        val h = bounds.height().toFloat()
        if (w <= 0f || h <= 0f) return
        val maxDim = maxOf(w, h)
        basePaint.shader =
            LinearGradient(
                0f,
                0f,
                w,
                h,
                intArrayOf(palette.bgTop, palette.bgMid, palette.bgBottom),
                floatArrayOf(0f, 0.52f, 1f),
                Shader.TileMode.CLAMP,
            )
        orbTopPaint.shader =
            RadialGradient(
                w * 0.14f,
                h * 0.08f,
                (maxDim * 0.62f).coerceAtLeast(1f),
                intArrayOf(palette.orbTopLeft, 0x00000000),
                floatArrayOf(0f, 1f),
                Shader.TileMode.CLAMP,
            )
        orbBottomPaint.shader =
            RadialGradient(
                w * 0.88f,
                h * 0.90f,
                (maxDim * 0.58f).coerceAtLeast(1f),
                intArrayOf(palette.orbBottomRight, 0x00000000),
                floatArrayOf(0f, 1f),
                Shader.TileMode.CLAMP,
            )
    }

    override fun draw(canvas: Canvas) {
        val b = bounds
        if (b.isEmpty) return
        val l = b.left.toFloat()
        val t = b.top.toFloat()
        val r = b.right.toFloat()
        val bot = b.bottom.toFloat()
        canvas.drawRect(l, t, r, bot, basePaint)
        canvas.drawRect(l, t, r, bot, orbTopPaint)
        canvas.drawRect(l, t, r, bot, orbBottomPaint)
    }

    override fun setAlpha(alpha: Int) {
        basePaint.alpha = alpha
        orbTopPaint.alpha = alpha
        orbBottomPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        basePaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.OPAQUE
}

/**
 * Zero-blur optical Liquid Glass card drawable: translucent vertical glass fill, clipped top-22%
 * specular sheen band, and 1dp diagonal specular rim (top-left bright refraction -> subtle mid ->
 * bottom-right soft rim). Supports borderless mode and optional semantic alert rim tinting.
 */
class LiquidGlassCardDrawable(
    context: Context,
    private val palette: ThemePalette = OndeeTheme.current,
    radiusDp: Float = 13f,
    strokeWidthDp: Float = 1f,
    private var borderless: Boolean = false,
    private var alertRimColor: Int? = null,
) : Drawable() {
    private val radiusPx = OndeeTheme.dpF(context, radiusDp)
    private val strokePx =
        if (strokeWidthDp > 0f) OndeeTheme.dpF(context, strokeWidthDp).coerceAtLeast(1f) else 0f

    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val atmoPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val sheenPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val rimPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = strokePx
        }
    private val outerRect = RectF()
    private val rimRect = RectF()
    private val sheenRect = RectF()
    private val clipPath = Path()
    private var atmoPrimary: Int? = null
    private var atmoSecondary: Int? = null

    fun setAtmosphereTint(primaryColor: Int?, secondaryColor: Int? = null) {
        if (atmoPrimary == primaryColor && atmoSecondary == secondaryColor) return
        atmoPrimary = primaryColor
        atmoSecondary = secondaryColor
        rebuildShaders(bounds)
        invalidateSelf()
    }

    fun setAlertRim(color: Int?) {
        if (alertRimColor == color) return
        alertRimColor = color
        rebuildShaders(bounds)
        invalidateSelf()
    }

    fun setBorderless(value: Boolean) {
        if (borderless == value) return
        borderless = value
        invalidateSelf()
    }

    override fun onBoundsChange(bounds: Rect) {
        super.onBoundsChange(bounds)
        rebuildShaders(bounds)
    }

    private fun rebuildShaders(b: Rect) {
        val w = b.width().toFloat()
        val h = b.height().toFloat()
        if (w <= 0f || h <= 0f) return
        val l = b.left.toFloat()
        val t = b.top.toFloat()
        val r = b.right.toFloat()
        val bot = b.bottom.toFloat()

        outerRect.set(l, t, r, bot)
        val halfStroke = strokePx * 0.5f
        rimRect.set(l + halfStroke, t + halfStroke, r - halfStroke, bot - halfStroke)
        val sheenH = (h * 0.24f).coerceAtLeast(6f)
        sheenRect.set(l + strokePx, t + strokePx, r - strokePx, (t + sheenH).coerceAtMost(bot))

        clipPath.reset()
        clipPath.addRoundRect(outerRect, radiusPx, radiusPx, Path.Direction.CW)

        fillPaint.shader =
            LinearGradient(
                l,
                t,
                l,
                bot,
                intArrayOf(palette.surfaceTop, palette.surfaceBottom),
                null,
                Shader.TileMode.CLAMP,
            )
        sheenPaint.shader =
            LinearGradient(
                l,
                t,
                l,
                t + sheenH,
                intArrayOf(palette.sheenTop, 0x00FFFFFF),
                null,
                Shader.TileMode.CLAMP,
            )

        val ap = atmoPrimary
        atmoPaint.shader =
            if (ap != null) {
                RadialGradient(
                    r - w * 0.14f,
                    t + h * 0.10f,
                    maxOf(w, h) * 0.92f,
                    intArrayOf(ap, atmoSecondary ?: 0x00000000, 0x00000000),
                    floatArrayOf(0f, 0.54f, 1f),
                    Shader.TileMode.CLAMP,
                )
            } else {
                null
            }

        val alert = alertRimColor
        val rimColors =
            if (alert != null) {
                intArrayOf(
                    OndeeTheme.withAlpha(alert, 0xB8),
                    OndeeTheme.withAlpha(alert, 0x48),
                    OndeeTheme.withAlpha(alert, 0x26),
                    OndeeTheme.withAlpha(alert, 0x72),
                )
            } else {
                intArrayOf(
                    palette.rimTopLeft,
                    palette.rimMid,
                    OndeeTheme.withAlpha(
                        palette.rimMid,
                        (Color.alpha(palette.rimMid) * 0.65f).toInt(),
                    ),
                    palette.rimBottomRight,
                )
            }
        rimPaint.shader =
            LinearGradient(
                l,
                t,
                r,
                bot,
                rimColors,
                floatArrayOf(0f, 0.45f, 0.72f, 1f),
                Shader.TileMode.CLAMP,
            )
    }

    override fun draw(canvas: Canvas) {
        if (bounds.isEmpty) return
        canvas.drawRoundRect(outerRect, radiusPx, radiusPx, fillPaint)
        canvas.save()
        canvas.clipPath(clipPath)
        if (atmoPrimary != null) {
            canvas.drawRect(outerRect, atmoPaint)
        }
        canvas.drawRect(sheenRect, sheenPaint)
        canvas.restore()
        if (!borderless && strokePx > 0f) {
            val rimRadius = (radiusPx - strokePx * 0.5f).coerceAtLeast(0f)
            canvas.drawRoundRect(rimRect, rimRadius, rimRadius, rimPaint)
        }
    }

    override fun setAlpha(alpha: Int) {
        fillPaint.alpha = alpha
        atmoPaint.alpha = alpha
        sheenPaint.alpha = alpha
        rimPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        fillPaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}

/**
 * Compact zero-blur translucent glass pill / circle / sub-tile drawable used for Top Chrome
 * micro-pills, circular media/volume touch-wells, inner sub-tiles, and tinted icon trays.
 */
class GlassPillDrawable(
    context: Context,
    private val topFill: Int,
    private val bottomFill: Int,
    private val strokeColor: Int,
    radiusDp: Float = 999f,
    strokeWidthDp: Float = 0.9f,
) : Drawable() {
    private val radiusPx = OndeeTheme.dpF(context, radiusDp)
    private val strokePx =
        if (strokeWidthDp > 0f) OndeeTheme.dpF(context, strokeWidthDp).coerceAtLeast(1f) else 0f
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val rimPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = strokePx
            color = strokeColor
        }
    private val rect = RectF()
    private val rimRect = RectF()

    override fun onBoundsChange(bounds: Rect) {
        super.onBoundsChange(bounds)
        val w = bounds.width().toFloat()
        val h = bounds.height().toFloat()
        if (w <= 0f || h <= 0f) return
        rect.set(
            bounds.left.toFloat(),
            bounds.top.toFloat(),
            bounds.right.toFloat(),
            bounds.bottom.toFloat(),
        )
        val half = strokePx * 0.5f
        rimRect.set(rect.left + half, rect.top + half, rect.right - half, rect.bottom - half)
        fillPaint.shader =
            LinearGradient(
                rect.left,
                rect.top,
                rect.left,
                rect.bottom,
                intArrayOf(topFill, bottomFill),
                null,
                Shader.TileMode.CLAMP,
            )
    }

    override fun draw(canvas: Canvas) {
        if (bounds.isEmpty) return
        val r = radiusPx.coerceAtMost(minOf(rect.width(), rect.height()) * 0.5f)
        canvas.drawRoundRect(rect, r, r, fillPaint)
        if (strokePx > 0f) {
            val rimR = (r - strokePx * 0.5f).coerceAtLeast(0f)
            canvas.drawRoundRect(rimRect, rimR, rimR, rimPaint)
        }
    }

    override fun setAlpha(alpha: Int) {
        fillPaint.alpha = alpha
        rimPaint.alpha = alpha
        invalidateSelf()
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        fillPaint.colorFilter = colorFilter
        invalidateSelf()
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}

/**
 * Pure-Canvas geometric battery glyph. Renders a proportional charge fill when discharging, or a
 * crisp centered bolt inside the battery silhouette when charging (no extra trailing bolt icon).
 */
class BatteryIconDrawable(
    private var charging: Boolean = false,
    private var fillPct: Int = 100,
    tintColor: Int = OndeeTheme.TEXT_SECONDARY,
) : Drawable() {
    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
            color = tintColor
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = tintColor
        }
    private val rect = RectF()
    private val boltPath = Path()

    fun update(charging: Boolean, pct: Int, tintColor: Int) {
        val clamped = pct.coerceIn(0, 100)
        if (this.charging == charging && fillPct == clamped && strokePaint.color == tintColor) {
            return
        }
        this.charging = charging
        this.fillPct = clamped
        strokePaint.color = tintColor
        fillPaint.color = tintColor
        invalidateSelf()
    }

    override fun draw(canvas: Canvas) {
        val b = bounds
        val size = minOf(b.width(), b.height()).toFloat()
        if (size <= 0f) return
        val left = b.left + (b.width() - size) * 0.5f
        val top = b.top + (b.height() - size) * 0.5f
        val u = size / 24f
        strokePaint.strokeWidth = (size * 0.082f).coerceAtLeast(1.3f)

        fun px(x: Float): Float = left + x * u
        fun py(y: Float): Float = top + y * u

        rect.set(px(2.5f), py(7f), px(19f), py(17f))
        canvas.drawRoundRect(rect, 2.2f * u, 2.2f * u, strokePaint)
        canvas.drawLine(px(21.2f), py(10.4f), px(21.2f), py(13.6f), strokePaint)

        if (charging) {
            boltPath.reset()
            boltPath.moveTo(px(11.6f), py(8.5f))
            boltPath.lineTo(px(8.6f), py(12.3f))
            boltPath.lineTo(px(11.0f), py(12.3f))
            boltPath.lineTo(px(10.1f), py(15.6f))
            boltPath.lineTo(px(13.1f), py(11.8f))
            boltPath.lineTo(px(10.7f), py(11.8f))
            boltPath.close()
            canvas.drawPath(boltPath, fillPaint)
        } else if (fillPct > 0) {
            val maxW = 11.4f * u
            val fillW = (maxW * (fillPct / 100f)).coerceAtLeast(1.6f * u)
            rect.set(px(5.0f), py(9.4f), px(5.0f) + fillW, py(14.6f))
            canvas.drawRoundRect(rect, 1.0f * u, 1.0f * u, fillPaint)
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
