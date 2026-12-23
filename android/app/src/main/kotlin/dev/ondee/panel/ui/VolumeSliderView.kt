package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import android.view.View

/**
 * Pure-Canvas rounded pill volume progress bar for VolumeCardView.
 *
 * Intentionally non-interactive (pure visual readout) so horizontal touches never conflict with
 * page swiping in HorizontalPagerView; volume adjustments use the tactile "- 5 / Mute / + 5"
 * buttons. Renders optional centered label text only in single-row compact strips.
 */
class VolumeSliderView(context: Context) : View(context) {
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
            textSize = OndeeTheme.dpF(context, 10f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            textAlign = Paint.Align.CENTER
        }
    private val rect = RectF()
    private val fillRect = RectF()

    private var volume = 50
    private var accent = OndeeTheme.ACCENT_SKY
    private var labelText = ""

    fun setVolumeState(level: Int, color: Int, text: String = "") {
        val clamped = level.coerceIn(0, 100)
        if (volume == clamped && accent == color && labelText == text) return
        volume = clamped
        accent = color
        labelText = text
        fillPaint.color = color
        invalidate()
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
            canvas.drawText(labelText, w / 2f, baseline, textPaint)
        }
    }
}
