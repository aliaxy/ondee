package dev.ondee.panel.ui

import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RectF
import android.graphics.drawable.Drawable

/**
 * Pure-Canvas vector glyphs for Media controls, Pomodoro controls, Photo placeholder, and
 * Notification Center — zero emoji tofu on Android 8.1 LX04, zero per-frame allocations.
 */
class MediaIconDrawable(
    private var icon: String,
    tintColor: Int,
) : Drawable() {
    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = tintColor
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = tintColor
            style = Paint.Style.FILL
        }
    private val path = Path()
    private val rect = RectF()

    fun setIcon(nextIcon: String, tintColor: Int) {
        if (icon == nextIcon && strokePaint.color == tintColor) return
        icon = nextIcon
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
        strokePaint.strokeWidth = (size * 0.09f).coerceAtLeast(1.5f)

        fun px(x: Float): Float = left + x * u
        fun py(y: Float): Float = top + y * u

        when (icon) {
            "play" -> {
                path.reset()
                path.moveTo(px(7f), py(5f))
                path.lineTo(px(19f), py(12f))
                path.lineTo(px(7f), py(19f))
                path.close()
                canvas.drawPath(path, fillPaint)
            }
            "pause" -> {
                rect.set(px(6f), py(5f), px(10.2f), py(19f))
                canvas.drawRoundRect(rect, 1.2f * u, 1.2f * u, fillPaint)
                rect.set(px(13.8f), py(5f), px(18f), py(19f))
                canvas.drawRoundRect(rect, 1.2f * u, 1.2f * u, fillPaint)
            }
            "prev" -> {
                canvas.drawLine(px(6f), py(6f), px(6f), py(18f), strokePaint)
                path.reset()
                path.moveTo(px(18f), py(6f))
                path.lineTo(px(9f), py(12f))
                path.lineTo(px(18f), py(18f))
                path.close()
                canvas.drawPath(path, fillPaint)
            }
            "next" -> {
                path.reset()
                path.moveTo(px(6f), py(6f))
                path.lineTo(px(15f), py(12f))
                path.lineTo(px(6f), py(18f))
                path.close()
                canvas.drawPath(path, fillPaint)
                canvas.drawLine(px(18f), py(6f), px(18f), py(18f), strokePaint)
            }
            "reset" -> {
                rect.set(px(5f), py(5f), px(19f), py(19f))
                canvas.drawArc(rect, -30f, 290f, false, strokePaint)
                path.reset()
                path.moveTo(px(19f), py(5.5f))
                path.lineTo(px(19f), py(10.5f))
                path.lineTo(px(14f), py(10.5f))
                canvas.drawPath(path, strokePaint)
            }
            "music" -> {
                canvas.drawCircle(px(8f), py(17f), 2.6f * u, strokePaint)
                canvas.drawCircle(px(17f), py(15.5f), 2.6f * u, strokePaint)
                path.reset()
                path.moveTo(px(10.5f), py(17f))
                path.lineTo(px(10.5f), py(6.5f))
                path.lineTo(px(19.5f), py(4.5f))
                path.lineTo(px(19.5f), py(15.5f))
                canvas.drawPath(path, strokePaint)
            }
            "photo" -> {
                rect.set(px(3.5f), py(5f), px(20.5f), py(19f))
                canvas.drawRoundRect(rect, 2f * u, 2f * u, strokePaint)
                canvas.drawCircle(px(9f), py(10f), 1.6f * u, fillPaint)
                path.reset()
                path.moveTo(px(4.5f), py(17.5f))
                path.lineTo(px(10.5f), py(12.5f))
                path.lineTo(px(14f), py(15.5f))
                path.lineTo(px(16.5f), py(13.5f))
                path.lineTo(px(19.5f), py(17.5f))
                canvas.drawPath(path, strokePaint)
            }
            "bell" -> {
                path.reset()
                path.moveTo(px(6f), py(16.5f))
                path.lineTo(px(18f), py(16.5f))
                path.lineTo(px(16.8f), py(14f))
                path.lineTo(px(16.8f), py(10.2f))
                rect.set(px(7.2f), py(5.5f), px(16.8f), py(15f))
                path.arcTo(rect, 0f, -180f, false)
                path.lineTo(px(7.2f), py(14f))
                path.close()
                canvas.drawPath(path, strokePaint)
                canvas.drawLine(px(10.5f), py(19.5f), px(13.5f), py(19.5f), strokePaint)
            }
        }
    }

    override fun setAlpha(alpha: Int) {
        strokePaint.alpha = alpha
        fillPaint.alpha = alpha
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        strokePaint.colorFilter = colorFilter
        fillPaint.colorFilter = colorFilter
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}
