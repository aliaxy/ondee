package dev.ondee.panel.ui

import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RectF
import android.graphics.drawable.Drawable

/**
 * Pure-Canvas geometric vector glyphs for built-in system actions ("sys:<target>") and audio
 * controls. Zero external assets, zero emoji tofu on Android 8.1 LX04, zero per-frame allocations.
 */
class SystemIconDrawable(
    iconOrTarget: String,
    tintColor: Int,
) : Drawable() {
    private val key = iconOrTarget.removePrefix("sys:").trim()
    private val paint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = tintColor
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
        }
    private val rect = RectF()
    private val path = Path()

    fun setTintColor(color: Int) {
        if (paint.color != color) {
            paint.color = color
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
        paint.strokeWidth = (size * 0.088f).coerceAtLeast(1.5f)

        fun px(x: Float): Float = left + x * u
        fun py(y: Float): Float = top + y * u

        when (key) {
            "lock_screen" -> {
                rect.set(px(5f), py(11f), px(19f), py(21f))
                canvas.drawRoundRect(rect, 2.2f * u, 2.2f * u, paint)
                path.reset()
                path.moveTo(px(8f), py(11f))
                path.lineTo(px(8f), py(7.5f))
                rect.set(px(8f), py(3.5f), px(16f), py(11.5f))
                path.arcTo(rect, 180f, 180f, false)
                path.lineTo(px(16f), py(11f))
                canvas.drawPath(path, paint)
            }
            "display_off" -> {
                path.reset()
                path.moveTo(px(20.5f), py(13.2f))
                rect.set(px(3.5f), py(3.5f), px(20.5f), py(20.5f))
                path.arcTo(rect, 12f, 250f, false)
                rect.set(px(9.5f), py(2.5f), px(22.5f), py(15.5f))
                path.arcTo(rect, 195f, -115f, false)
                path.close()
                canvas.drawPath(path, paint)
            }
            "mute_toggle" -> {
                drawSpeakerBody(canvas, ::px, ::py)
                canvas.drawLine(px(16f), py(9f), px(21.5f), py(14.5f), paint)
                canvas.drawLine(px(21.5f), py(9f), px(16f), py(14.5f), paint)
            }
            "volume_up" -> {
                drawSpeakerBody(canvas, ::px, ::py)
                rect.set(px(13f), py(8.5f), px(17.5f), py(15.5f))
                canvas.drawArc(rect, -55f, 110f, false, paint)
                rect.set(px(14.5f), py(5.5f), px(21f), py(18.5f))
                canvas.drawArc(rect, -55f, 110f, false, paint)
            }
            "volume_down" -> {
                drawSpeakerBody(canvas, ::px, ::py)
                rect.set(px(13f), py(8.5f), px(17.5f), py(15.5f))
                canvas.drawArc(rect, -55f, 110f, false, paint)
            }
            "media_play_pause" -> {
                path.reset()
                path.moveTo(px(4f), py(6f))
                path.lineTo(px(12f), py(12f))
                path.lineTo(px(4f), py(18f))
                path.close()
                canvas.drawPath(path, paint)
                canvas.drawLine(px(15.5f), py(6f), px(15.5f), py(18f), paint)
                canvas.drawLine(px(19.5f), py(6f), px(19.5f), py(18f), paint)
            }
            "screenshot" -> {
                drawCorner(canvas, px(4f), py(8.5f), px(4f), py(4f), px(8.5f), py(4f))
                drawCorner(canvas, px(15.5f), py(4f), px(20f), py(4f), px(20f), py(8.5f))
                drawCorner(canvas, px(4f), py(15.5f), px(4f), py(20f), px(8.5f), py(20f))
                drawCorner(canvas, px(15.5f), py(20f), px(20f), py(20f), px(20f), py(15.5f))
                canvas.drawCircle(px(12f), py(12f), 3f * u, paint)
            }
            "kind_url" -> {
                canvas.drawCircle(px(12f), py(12f), 8.5f * u, paint)
                canvas.drawLine(px(4f), py(9.5f), px(20f), py(9.5f), paint)
                canvas.drawLine(px(4f), py(14.5f), px(20f), py(14.5f), paint)
                rect.set(px(8.2f), py(3.5f), px(15.8f), py(20.5f))
                canvas.drawOval(rect, paint)
            }
            "kind_folder" -> {
                path.reset()
                path.moveTo(px(3.5f), py(7f))
                path.lineTo(px(9.2f), py(7f))
                path.lineTo(px(11f), py(9f))
                path.lineTo(px(20.5f), py(9f))
                path.lineTo(px(20.5f), py(18.5f))
                path.lineTo(px(3.5f), py(18.5f))
                path.close()
                canvas.drawPath(path, paint)
            }
            "kind_command" -> {
                path.reset()
                path.moveTo(px(4.5f), py(7f))
                path.lineTo(px(10.5f), py(12f))
                path.lineTo(px(4.5f), py(17f))
                canvas.drawPath(path, paint)
                canvas.drawLine(px(12f), py(17.5f), px(19.5f), py(17.5f), paint)
            }
            "kind_hotkey" -> {
                rect.set(px(3f), py(6f), px(21f), py(18f))
                canvas.drawRoundRect(rect, 2.2f * u, 2.2f * u, paint)
                canvas.drawPoint(px(7f), py(10f), paint)
                canvas.drawPoint(px(10.5f), py(10f), paint)
                canvas.drawPoint(px(14f), py(10f), paint)
                canvas.drawPoint(px(17f), py(10f), paint)
                canvas.drawLine(px(8f), py(14.5f), px(16f), py(14.5f), paint)
            }
            else -> {
                canvas.drawCircle(px(12f), py(12f), 7.5f * u, paint)
            }
        }
    }

    private fun drawSpeakerBody(
        canvas: Canvas,
        px: (Float) -> Float,
        py: (Float) -> Float,
    ) {
        path.reset()
        path.moveTo(px(3.5f), py(9.5f))
        path.lineTo(px(7f), py(9.5f))
        path.lineTo(px(11.5f), py(5.5f))
        path.lineTo(px(11.5f), py(18.5f))
        path.lineTo(px(7f), py(14.5f))
        path.lineTo(px(3.5f), py(14.5f))
        path.close()
        canvas.drawPath(path, paint)
    }

    private fun drawCorner(
        canvas: Canvas,
        x1: Float,
        y1: Float,
        cx: Float,
        cy: Float,
        x2: Float,
        y2: Float,
    ) {
        path.reset()
        path.moveTo(x1, y1)
        path.lineTo(cx, cy)
        path.lineTo(x2, y2)
        canvas.drawPath(path, paint)
    }

    override fun setAlpha(alpha: Int) {
        paint.alpha = alpha
    }

    override fun setColorFilter(colorFilter: ColorFilter?) {
        paint.colorFilter = colorFilter
    }

    @Deprecated("Deprecated in Java") override fun getOpacity(): Int = PixelFormat.TRANSLUCENT
}
