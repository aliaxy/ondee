package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.Typeface
import android.view.View

/**
 * Pure-Canvas Control-Center capsule volume progress bar for VolumeCardView.
 *
 * Intentionally non-interactive (pure visual readout) so horizontal touches never conflict with
 * page swiping in HorizontalPagerView; volume adjustments use the tactile "- 5 / Mute / + 5"
 * capsule buttons. Renders a luminous gradient fill with subtle endpoint pip.
 */
class VolumeSliderView(context: Context) : View(context) {
    private val trackPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.TRACK
            style = Paint.Style.FILL
        }
    private val strokePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.BORDER
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 0.8f)
        }
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val pipPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0xE8FFFFFF.toInt()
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
    private var lastShaderW = 0f
    private var lastShaderColor = 0

    fun setVolumeState(level: Int, color: Int, text: String = "") {
        val clamped = level.coerceIn(0, 100)
        if (volume == clamped && accent == color && labelText == text) return
        volume = clamped
        accent = color
        labelText = text
        fillPaint.color = color
        lastShaderColor = 0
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
            val fillW = (w * (volume / 100f)).coerceAtLeast(h).coerceAtMost(w)
            fillRect.set(halfStroke, halfStroke, fillW - halfStroke, h - halfStroke)
            if (lastShaderW != fillW || lastShaderColor != accent) {
                lastShaderW = fillW
                lastShaderColor = accent
                val hi = OndeeTheme.blendColor(accent, 0xFFFFFFFF.toInt(), 0.25f)
                fillPaint.shader =
                    LinearGradient(
                        0f,
                        0f,
                        fillW,
                        0f,
                        intArrayOf(accent, hi),
                        null,
                        Shader.TileMode.CLAMP,
                    )
            }
            canvas.drawRoundRect(fillRect, r, r, fillPaint)
            if (labelText.isEmpty() && h >= 6f) {
                val pipR = (h * 0.27f).coerceIn(2f, 4.5f)
                canvas.drawCircle(fillRect.right - r * 0.85f, h * 0.5f, pipR, pipPaint)
            }
        }
        canvas.drawRoundRect(rect, r, r, strokePaint)
        if (labelText.isNotEmpty()) {
            val fm = textPaint.fontMetrics
            val baseline = h / 2f - (fm.ascent + fm.descent) / 2f
            canvas.drawText(labelText, w / 2f, baseline, textPaint)
        }
    }
}
