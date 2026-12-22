package dev.ondee.panel.ui

import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RectF
import android.graphics.drawable.Drawable

/**
 * Pure-Canvas geometric vector weather glyphs (sun, moon, partly_cloudy, cloud, fog, rain, snow,
 * storm). Zero external assets, zero emoji tofu on Android 8.1 LX04, zero per-frame allocations.
 */
class WeatherIconDrawable(initialIcon: String = "cloud") : Drawable() {
    private var iconKey: String = initialIcon.trim().lowercase()

    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
        }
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
        strokePaint.strokeWidth = (size * 0.082f).coerceAtLeast(1.4f)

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
            else -> drawCloud(canvas, ::px, ::py, COLOR_CLOUD, offsetY = 2.5f)
        }
    }

    private fun drawSun(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float, u: Float) {
        strokePaint.color = COLOR_SUN
        canvas.drawCircle(px(12f), py(12f), 4.2f * u, strokePaint)
        canvas.drawLine(px(12f), py(2.8f), px(12f), py(5f), strokePaint)
        canvas.drawLine(px(12f), py(19f), px(12f), py(21.2f), strokePaint)
        canvas.drawLine(px(2.8f), py(12f), px(5f), py(12f), strokePaint)
        canvas.drawLine(px(19f), py(12f), px(21.2f), py(12f), strokePaint)
        canvas.drawLine(px(5.4f), py(5.4f), px(7f), py(7f), strokePaint)
        canvas.drawLine(px(17f), py(17f), px(18.6f), py(18.6f), strokePaint)
        canvas.drawLine(px(18.6f), py(5.4f), px(17f), py(7f), strokePaint)
        canvas.drawLine(px(7f), py(17f), px(5.4f), py(18.6f), strokePaint)
    }

    private fun drawMoon(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        strokePaint.color = COLOR_MOON
        path.reset()
        path.moveTo(px(20f), py(13.2f))
        rect.set(px(4f), py(4f), px(20f), py(20f))
        path.arcTo(rect, 12f, 250f, false)
        rect.set(px(9.5f), py(3f), px(22f), py(15.5f))
        path.arcTo(rect, 195f, -115f, false)
        path.close()
        canvas.drawPath(path, strokePaint)
    }

    private fun drawPartlyCloudy(
        canvas: Canvas,
        px: (Float) -> Float,
        py: (Float) -> Float,
        u: Float,
    ) {
        strokePaint.color = COLOR_SUN
        canvas.drawCircle(px(10.5f), py(9.5f), 3.1f * u, strokePaint)
        canvas.drawLine(px(10.5f), py(3.2f), px(10.5f), py(4.6f), strokePaint)
        canvas.drawLine(px(5.4f), py(5.4f), px(6.5f), py(6.5f), strokePaint)
        canvas.drawLine(px(15.6f), py(5.4f), px(14.5f), py(6.5f), strokePaint)
        drawCloud(canvas, px, py, COLOR_CLOUD_LIGHT, offsetY = 3.5f)
    }

    private fun drawFog(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        strokePaint.color = COLOR_CLOUD
        canvas.drawLine(px(4f), py(8.5f), px(20f), py(8.5f), strokePaint)
        canvas.drawLine(px(3f), py(12.5f), px(21f), py(12.5f), strokePaint)
        canvas.drawLine(px(5.5f), py(16.5f), px(18.5f), py(16.5f), strokePaint)
    }

    private fun drawRain(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        drawCloud(canvas, px, py, COLOR_CLOUD, offsetY = 0f)
        strokePaint.color = COLOR_RAIN
        canvas.drawLine(px(8.5f), py(16.5f), px(7.2f), py(20.2f), strokePaint)
        canvas.drawLine(px(12.5f), py(16.5f), px(11.2f), py(20.2f), strokePaint)
        canvas.drawLine(px(16.5f), py(16.5f), px(15.2f), py(20.2f), strokePaint)
    }

    private fun drawSnow(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float, u: Float) {
        drawCloud(canvas, px, py, COLOR_CLOUD, offsetY = 0f)
        fillPaint.color = COLOR_SNOW
        val r = 1.25f * u
        canvas.drawCircle(px(8f), py(18f), r, fillPaint)
        canvas.drawCircle(px(12f), py(19.6f), r, fillPaint)
        canvas.drawCircle(px(16f), py(18f), r, fillPaint)
    }

    private fun drawStorm(canvas: Canvas, px: (Float) -> Float, py: (Float) -> Float) {
        drawCloud(canvas, px, py, COLOR_CLOUD, offsetY = 0f)
        fillPaint.color = COLOR_STORM
        path.reset()
        path.moveTo(px(13.2f), py(13.5f))
        path.lineTo(px(9.6f), py(18.2f))
        path.lineTo(px(12.2f), py(18.2f))
        path.lineTo(px(11f), py(22f))
        path.lineTo(px(15.2f), py(16.8f))
        path.lineTo(px(12.5f), py(16.8f))
        path.close()
        canvas.drawPath(path, fillPaint)
    }

    private fun drawCloud(
        canvas: Canvas,
        px: (Float) -> Float,
        py: (Float) -> Float,
        color: Int,
        offsetY: Float,
    ) {
        strokePaint.color = color
        val baseY = 14.5f + offsetY
        path.reset()
        path.moveTo(px(7f), py(baseY))
        path.lineTo(px(17f), py(baseY))
        rect.set(px(13.8f), py(baseY - 6.4f), px(20.2f), py(baseY))
        path.arcTo(rect, 90f, -180f, false)
        rect.set(px(8.5f), py(baseY - 9.2f), px(16.8f), py(baseY - 1.2f))
        path.arcTo(rect, -20f, -155f, false)
        rect.set(px(4f), py(baseY - 5.6f), px(9.8f), py(baseY))
        path.arcTo(rect, -110f, -160f, false)
        path.close()
        fillPaint.color = OndeeTheme.SURFACE
        canvas.drawPath(path, fillPaint)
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
        private const val COLOR_SUN = 0xFFFBBF24.toInt()
        private const val COLOR_MOON = 0xFF93C5FD.toInt()
        private const val COLOR_CLOUD = 0xFF94A3B8.toInt()
        private const val COLOR_CLOUD_LIGHT = 0xFFCBD5E1.toInt()
        private const val COLOR_RAIN = 0xFF38BDF8.toInt()
        private const val COLOR_SNOW = 0xFFE0F2FE.toInt()
        private const val COLOR_STORM = 0xFFF59E0B.toInt()
    }
}
