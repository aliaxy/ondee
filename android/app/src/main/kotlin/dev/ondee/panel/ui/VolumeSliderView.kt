package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import android.os.SystemClock
import android.view.MotionEvent
import android.view.View
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * Pure-Canvas Control-Center thick rounded pill slider for VolumeCardView.
 *
 * Supports both tap-to-set AND smooth in-track horizontal drag via
 * parent.requestDisallowInterceptTouchEvent(true) while keeping touches outside the slider track
 * 100% free for HorizontalPagerView page swiping.
 */
class VolumeSliderView(
    context: Context,
    private val onVolumeCommitted: (Int) -> Unit,
) : View(context) {
    private val trackPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.SURFACE_ELEVATED
            style = Paint.Style.FILL
        }
    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.BORDER
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1f)
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.ACCENT_SKY
            style = Paint.Style.FILL
        }
    private val textPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.TEXT_PRIMARY
            textSize = OndeeTheme.dpF(context, 10.5f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            textAlign = Paint.Align.RIGHT
        }
    private val rect = RectF()
    private val fillRect = RectF()
    private val padTextPx = OndeeTheme.dpF(context, 9f)

    private var volume = 50
    private var accent = OndeeTheme.ACCENT_SKY
    private var labelText = "50%"
    private var dragging = false
    private var lastSentLevel = -1
    private var lastSendMs = 0L

    fun setVolumeState(level: Int, color: Int, text: String) {
        if (dragging) return
        val clamped = level.coerceIn(0, 100)
        if (volume == clamped && accent == color && labelText == text) return
        volume = clamped
        accent = color
        labelText = text
        fillPaint.color = color
        invalidate()
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (!isEnabled || width <= 0) return false
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                parent?.requestDisallowInterceptTouchEvent(true)
                dragging = true
                updateFromTouch(event.x, forceSend = false)
                return true
            }
            MotionEvent.ACTION_MOVE -> {
                if (dragging) {
                    updateFromTouch(event.x, forceSend = false)
                    return true
                }
            }
            MotionEvent.ACTION_UP -> {
                if (dragging) {
                    dragging = false
                    parent?.requestDisallowInterceptTouchEvent(false)
                    updateFromTouch(event.x, forceSend = true)
                    performClick()
                    return true
                }
            }
            MotionEvent.ACTION_CANCEL -> {
                dragging = false
                parent?.requestDisallowInterceptTouchEvent(false)
                return true
            }
        }
        return super.onTouchEvent(event)
    }

    override fun performClick(): Boolean = super.performClick()

    private fun updateFromTouch(x: Float, forceSend: Boolean) {
        val ratio = (x / width.toFloat()).coerceIn(0f, 1f)
        val lvl = (ratio * 100f).roundToInt().coerceIn(0, 100)
        if (lvl != volume) {
            volume = lvl
            labelText = "$lvl%"
            invalidate()
        }
        val now = SystemClock.elapsedRealtime()
        val shouldSend =
            forceSend || (abs(lvl - lastSentLevel) >= 3 && now - lastSendMs >= THROTTLE_MS)
        if (shouldSend && (forceSend || lvl != lastSentLevel)) {
            lastSentLevel = lvl
            lastSendMs = now
            onVolumeCommitted(lvl)
        }
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 2f || h <= 2f) return
        val r = h / 2f
        val halfStroke = strokePaint.strokeWidth / 2f
        rect.set(halfStroke, halfStroke, w - halfStroke, h - halfStroke)
        canvas.drawRoundRect(rect, r, r, trackPaint)
        if (volume > 0) {
            val fillW = (w * (volume / 100f)).coerceAtLeast(h * 0.7f).coerceAtMost(w)
            fillRect.set(halfStroke, halfStroke, fillW - halfStroke, h - halfStroke)
            canvas.drawRoundRect(fillRect, r, r, fillPaint)
        }
        canvas.drawRoundRect(rect, r, r, strokePaint)
        if (labelText.isNotEmpty()) {
            val fm = textPaint.fontMetrics
            val baseline = h / 2f - (fm.ascent + fm.descent) / 2f
            canvas.drawText(labelText, w - padTextPx, baseline, textPaint)
        }
    }

    companion object {
        private const val THROTTLE_MS = 140L
    }
}
