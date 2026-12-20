package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.view.MotionEvent
import android.view.View

/**
 * Minimal Canvas-drawn page indicator with tappable dots. Active page renders as a slim
 * moonlight-blue capsule; inactive pages as subtle dots.
 */
class PageIndicatorView(context: Context) : View(context) {
    private val activePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.ACCENT_MOON
            style = Paint.Style.FILL
        }
    private val inactivePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0xFF2E3B52.toInt()
            style = Paint.Style.FILL
        }
    private val rect = RectF()

    private val dotHeight = OndeeTheme.dpF(context, 4f)
    private val inactiveWidth = OndeeTheme.dpF(context, 5f)
    private val activeWidth = OndeeTheme.dpF(context, 18f)
    private val gap = OndeeTheme.dpF(context, 6f)

    private var pageCount = 1
    private var selectedIndex = 0

    var onSelectPage: ((Int) -> Unit)? = null

    fun setState(count: Int, selected: Int) {
        val safeCount = count.coerceAtLeast(1)
        val safeSelected = selected.coerceIn(0, safeCount - 1)
        if (pageCount == safeCount && selectedIndex == safeSelected) return
        pageCount = safeCount
        selectedIndex = safeSelected
        visibility = if (safeCount > 1) VISIBLE else INVISIBLE
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        if (pageCount <= 1) return
        val totalWidth = (pageCount - 1) * inactiveWidth + activeWidth + (pageCount - 1) * gap
        var x = (width - totalWidth) / 2f
        val top = (height - dotHeight) / 2f
        val radius = dotHeight / 2f

        for (i in 0 until pageCount) {
            val isActive = i == selectedIndex
            val w = if (isActive) activeWidth else inactiveWidth
            rect.set(x, top, x + w, top + dotHeight)
            canvas.drawRoundRect(rect, radius, radius, if (isActive) activePaint else inactivePaint)
            x += w + gap
        }
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (pageCount <= 1) return false
        if (event.actionMasked == MotionEvent.ACTION_UP) {
            val totalWidth = (pageCount - 1) * inactiveWidth + activeWidth + (pageCount - 1) * gap
            val startX = (width - totalWidth) / 2f
            val relX = event.x - startX
            val step = totalWidth / pageCount
            val tapped =
                when {
                    relX < 0f -> (selectedIndex - 1).coerceAtLeast(0)
                    relX > totalWidth -> (selectedIndex + 1).coerceAtMost(pageCount - 1)
                    else -> (relX / step).toInt().coerceIn(0, pageCount - 1)
                }
            onSelectPage?.invoke(tapped)
            performClick()
            return true
        }
        return event.actionMasked == MotionEvent.ACTION_DOWN
    }

    override fun performClick(): Boolean = super.performClick()
}
