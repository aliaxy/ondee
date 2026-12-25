package dev.ondee.panel.ui

import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RectF
import android.graphics.drawable.Drawable

/**
 * Pure-Canvas SF-Symbols-inspired duotone geometric weather glyphs (sun, moon, partly_cloudy,
 * cloud, fog, rain, snow, storm). Crisp 1.8dp-proportion strokes paired with subtle translucent
 * glass tint fills — zero external assets, zero blur, zero emoji tofu on Android 8.1 LX04.
 */
class WeatherIconDrawable(initialIcon: String = "cloud") : Drawable() {
    private var iconKey: String = initialIcon.trim().lowercase()

    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
        }
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val rect = RectF()
    private val path = Path()

    fun setIcon(icon: String) {
        val next = icon.trim().lowercase()
        if (iconKey != next) {
            iconKey = next
            invalidateSelf()
        }
    }

    override fun draw(canvas: Canvas) {
        val b = bounds
        val size = minOf(b.width(), b.height()).toFloat()
        if (size <= 0f) return
        val left = b.left + (b.width() - size) * 0.5f
        val top = b.top + (b.height() - size) * 0.5f
        val u = size / 24f
        strokePaint.strokeWidth = (size * 0.080f).coerceAtLeast(1.4f)

        fun px(x: Float): Float = left + x * u
        fun py(y: Float): Float = top + y * u

        when (iconKey) {
            "sun" -> drawSun(canvas, ::px, ::py, u)
            "moon" -> drawMoon(canvas, ::px, ::py)
            "partly_cloudy" -> drawPartlyCloudy(canvas, ::px, ::py, u)
            "fog" -> drawFog(canvas, ::px, ::py)
            "rain" -> drawRain(canvas, ::px, ::py)
            "snow" -> drawSnow(canvas, ::px, ::py, u)
            "storm" -> drawStorm(canvas, ::px, ::py)
            else -> drawCloud(canvas, ::px, ::py, cloudStrokeColor(), offsetY = 2.4f)
        }
    }

    private fun sunColor(): Int = if (OndeeTheme.isLight) COLOR_SUN_LIGHT else COLOR_SUN

    private fun moonColor(): Int = OndeeTheme.ACCENT_MOON

    private fun cloudStrokeColor(): Int =
        if (OndeeTheme.isLight) COLOR_CLOUD_LIGHT_THEME else COLOR_CLOUD_DARK_THEME

    private fun rainColor(): Int = if (OndeeTheme.isLight) COLOR_RAIN_LIGHT else COLOR_RAIN

    private fun drawSun(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float, u: Float) {
        val col = sunColor()
        fillPaint.color = OndeeTheme.withAlpha(col, 0x2B)
        canvas.drawCircle(px(12f), py(12f), 4.2f * u, fillPaint)
        strokePaint.color = col
        canvas.drawCircle(px(12f), py(12f), 4.2f * u, strokePaint)
        canvas.drawLine(px(12f), py(2.6f), px(12f), py(4.9f), strokePaint)
        canvas.drawLine(px(12f), py(19.1f), px(12f), py(21.4f), strokePaint)
        canvas.drawLine(px(2.6f), py(12f), px(4.9f), py(12f), strokePaint)
        canvas.drawLine(px(19.1f), py(12f), px(21.4f), py(12f), strokePaint)
        canvas.drawLine(px(5.1f), py(5.1f), px(6.8f), py(6.8f), strokePaint)
        canvas.drawLine(px(17.2f), py(17.2f), px(18.9f), py(18.9f), strokePaint)
        canvas.drawLine(px(18.9f), py(5.1f), px(17.2f), py(6.8f), strokePaint)
        canvas.drawLine(px(6.8f), py(17.2f), px(5.1f), py(18.9f), strokePaint)
    }

    private fun drawMoon(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        val col = moonColor()
        path.reset()
        path.moveTo(px(19.6f), py(13.8f))
        rect.set(px(4.2f), py(4.2f), px(19.8f), py(19.8f))
        path.arcTo(rect, 14f, 250f, false)
        rect.set(px(9.6f), py(3.2f), px(21.8f), py(15.4f))
        path.arcTo(rect, 196f, -116f, false)
        path.close()
        fillPaint.color = OndeeTheme.withAlpha(col, 0x2B)
        canvas.drawPath(path, fillPaint)
        strokePaint.color = col
        canvas.drawPath(path, strokePaint)
    }

    private fun drawPartlyCloudy(
        canvas: Canvas,
        px: (Float) -> Float,
        py: (Float) -> Float,
        u: Float,
    ) {
        val sun = sunColor()
        fillPaint.color = OndeeTheme.withAlpha(sun, 0x28)
        canvas.drawCircle(px(14.6f), py(9.2f), 3.1f * u, fillPaint)
        strokePaint.color = sun
        canvas.drawCircle(px(14.6f), py(9.2f), 3.1f * u, strokePaint)
        canvas.drawLine(px(14.6f), py(3.2f), px(14.6f), py(4.6f), strokePaint)
        canvas.drawLine(px(9.6f), py(5.1f), px(10.6f), py(6.1f), strokePaint)
        canvas.drawLine(px(19.6f), py(5.1f), px(18.6f), py(6.1f), strokePaint)
        canvas.drawLine(px(21.0f), py(9.2f), px(19.6f), py(9.2f), strokePaint)
        drawCloud(canvas, px, py, cloudStrokeColor(), offsetY = 3.8f)
    }

    private fun drawFog(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        val col = cloudStrokeColor()
        drawCloud(canvas, px, py, col, offsetY = -1.2f)
        strokePaint.color = OndeeTheme.withAlpha(col, 0xC8)
        canvas.drawLine(px(5f), py(16.6f), px(19f), py(16.6f), strokePaint)
        strokePaint.color = OndeeTheme.withAlpha(col, 0x88)
        canvas.drawLine(px(7f), py(19.8f), px(17f), py(19.8f), strokePaint)
    }

    private fun drawRain(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        drawCloud(canvas, px, py, cloudStrokeColor(), offsetY = 0.2f)
        strokePaint.color = rainColor()
        canvas.drawLine(px(8.5f), py(17.8f), px(7.4f), py(20.6f), strokePaint)
        canvas.drawLine(px(12.5f), py(17.8f), px(11.4f), py(20.6f), strokePaint)
        canvas.drawLine(px(16.5f), py(17.8f), px(15.4f), py(20.6f), strokePaint)
    }

    private fun drawSnow(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float, u: Float) {
        drawCloud(canvas, px, py, cloudStrokeColor(), offsetY = 0.0f)
        fillPaint.color = rainColor()
        val r = 1.15f * u
        canvas.drawCircle(px(8.4f), py(18.4f), r, fillPaint)
        canvas.drawCircle(px(12.2f), py(19.9f), r, fillPaint)
        canvas.drawCircle(px(16.0f), py(18.4f), r, fillPaint)
    }

    private fun drawStorm(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        drawCloud(canvas, px, py, cloudStrokeColor(), offsetY = 0.0f)
        val bolt = sunColor()
        path.reset()
        path.moveTo(px(13.0f), py(12.8f))
        path.lineTo(px(10.0f), py(17.2f))
        path.lineTo(px(12.4f), py(17.2f))
        path.lineTo(px(11.2f), py(21.4f))
        path.lineTo(px(15.0f), py(16.2f))
        path.lineTo(px(12.6f), py(16.2f))
        path.close()
        fillPaint.color = OndeeTheme.withAlpha(bolt, 0x3D)
        canvas.drawPath(path, fillPaint)
        strokePaint.color = bolt
        canvas.drawPath(path, strokePaint)
    }

    private fun drawCloud(
        canvas: Canvas,
        px: (Float) -> Float,
        py: (Float) -> Float,
        color: Int,
        offsetY: Float,
    ) {
        val baseY = 14.8f + offsetY
        path.reset()
        path.moveTo(px(6.8f), py(baseY))
        path.lineTo(px(16.8f), py(baseY))
        rect.set(px(13.6f), py(baseY - 6.4f), px(20.0f), py(baseY))
        path.arcTo(rect, 90f, -180f, false)
        rect.set(px(8.2f), py(baseY - 9.2f), px(16.6f), py(baseY - 1.2f))
        path.arcTo(rect, -20f, -155f, false)
        rect.set(px(3.8f), py(baseY - 5.6f), px(9.6f), py(baseY))
        path.arcTo(rect, -110f, -160f, false)
        path.close()
        fillPaint.color = OndeeTheme.withAlpha(color, 0x24)
        canvas.drawPath(path, fillPaint)
        strokePaint.color = color
        canvas.drawPath(path, strokePaint)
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

    companion object {
        private const val COLOR_SUN = 0xFFF5B041.toInt()
        private const val COLOR_SUN_LIGHT = 0xFFD97706.toInt()
        private const val COLOR_CLOUD_DARK_THEME = 0xFFD0DEEE.toInt()
        private const val COLOR_CLOUD_LIGHT_THEME = 0xFF475A75.toInt()
        private const val COLOR_RAIN = 0xFF38BDF8.toInt()
        private const val COLOR_RAIN_LIGHT = 0xFF0284C7.toInt()
    }
}
