package dev.ondee.panel.ui

import android.content.Context
import android.view.MotionEvent
import android.view.VelocityTracker
import android.view.ViewConfiguration
import android.view.ViewGroup
import android.widget.OverScroller
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * Ultra-lightweight zero-dependency horizontal snap pager (replaces ViewPager2). Only intercepts
 * horizontal drags exceeding touchSlop so child button taps remain crisp.
 */
class HorizontalPagerView(context: Context) : ViewGroup(context) {
    private val scroller = OverScroller(context)
    private val touchSlop = ViewConfiguration.get(context).scaledTouchSlop
    private val minFlingVelocity = ViewConfiguration.get(context).scaledMinimumFlingVelocity

    private var velocityTracker: VelocityTracker? = null
    private var downX = 0f
    private var downY = 0f
    private var lastX = 0f
    private var isDragging = false
    private var isSmoothScrolling = false

    var currentPage: Int = 0
        private set

    var onPageChanged: ((Int) -> Unit)? = null
    var onEnsurePageMaterialized: ((Int) -> Unit)? = null
    var onScrollSettled: ((Int) -> Unit)? = null

    fun setCurrentPage(index: Int, smooth: Boolean = true) {
        val count = childCount
        if (count == 0) {
            currentPage = 0
            scrollTo(0, 0)
            return
        }
        val target = index.coerceIn(0, count - 1)
        val changed = target != currentPage
        currentPage = target
        onEnsurePageMaterialized?.invoke(target)
        val targetX = target * width
        if (width > 0) {
            if (smooth && targetX != scrollX) {
                scroller.forceFinished(true)
                isSmoothScrolling = true
                scroller.startScroll(scrollX, 0, targetX - scrollX, 0, 220)
                postInvalidateOnAnimation()
            } else {
                scroller.forceFinished(true)
                isSmoothScrolling = false
                scrollTo(targetX, 0)
                onScrollSettled?.invoke(target)
            }
        } else {
            onScrollSettled?.invoke(target)
        }
        if (changed) {
            onPageChanged?.invoke(target)
        }
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        val childWSpec = MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY)
        val childHSpec = MeasureSpec.makeMeasureSpec(h, MeasureSpec.EXACTLY)
        for (i in 0 until childCount) {
            getChildAt(i).measure(childWSpec, childHSpec)
        }
        setMeasuredDimension(w, h)
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        val pageWidth = r - l
        val pageHeight = b - t
        for (i in 0 until childCount) {
            val child = getChildAt(i)
            child.layout(i * pageWidth, 0, (i + 1) * pageWidth, pageHeight)
        }
        if (childCount > 0) {
            currentPage = currentPage.coerceIn(0, childCount - 1)
            val expectedX = currentPage * pageWidth
            if (!isDragging && scroller.isFinished && scrollX != expectedX) {
                scrollTo(expectedX, 0)
            }
        }
    }

    override fun onInterceptTouchEvent(ev: MotionEvent): Boolean {
        if (childCount <= 1) return false
        when (ev.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                downX = ev.x
                downY = ev.y
                lastX = ev.x
                isDragging = false
                if (!scroller.isFinished) {
                    scroller.abortAnimation()
                }
            }
            MotionEvent.ACTION_MOVE -> {
                val dx = abs(ev.x - downX)
                val dy = abs(ev.y - downY)
                if (dx > touchSlop && dx > dy * 1.15f) {
                    isDragging = true
                    lastX = ev.x
                    val neighbor =
                        if (ev.x < downX) {
                            (currentPage + 1).coerceAtMost(childCount - 1)
                        } else {
                            (currentPage - 1).coerceAtLeast(0)
                        }
                    onEnsurePageMaterialized?.invoke(neighbor)
                    parent?.requestDisallowInterceptTouchEvent(true)
                    return true
                }
            }
            MotionEvent.ACTION_UP,
            MotionEvent.ACTION_CANCEL -> {
                isDragging = false
            }
        }
        return false
    }

    override fun onTouchEvent(ev: MotionEvent): Boolean {
        if (childCount <= 1) return false
        if (velocityTracker == null) {
            velocityTracker = VelocityTracker.obtain()
        }
        velocityTracker?.addMovement(ev)

        when (ev.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                downX = ev.x
                lastX = ev.x
                if (!scroller.isFinished) scroller.abortAnimation()
                return true
            }
            MotionEvent.ACTION_MOVE -> {
                val deltaX = (lastX - ev.x).roundToInt()
                lastX = ev.x
                val maxScroll = ((childCount - 1) * width).coerceAtLeast(0)
                val nextScroll = (scrollX + deltaX).coerceIn(0, maxScroll)
                if (width > 0) {
                    val leftIdx = (nextScroll / width).coerceIn(0, childCount - 1)
                    val rightIdx = ((nextScroll + width - 1) / width).coerceIn(0, childCount - 1)
                    onEnsurePageMaterialized?.invoke(leftIdx)
                    if (rightIdx != leftIdx) onEnsurePageMaterialized?.invoke(rightIdx)
                }
                scrollTo(nextScroll, 0)
                return true
            }
            MotionEvent.ACTION_UP,
            MotionEvent.ACTION_CANCEL -> {
                velocityTracker?.computeCurrentVelocity(1000)
                val vx = velocityTracker?.xVelocity ?: 0f
                recycleVelocityTracker()
                isDragging = false

                val target =
                    when {
                        vx < -minFlingVelocity * 2f ->
                            (currentPage + 1).coerceAtMost(childCount - 1)
                        vx > minFlingVelocity * 2f -> (currentPage - 1).coerceAtLeast(0)
                        width > 0 -> ((scrollX + width / 2) / width).coerceIn(0, childCount - 1)
                        else -> 0
                    }
                setCurrentPage(target, smooth = true)
                return true
            }
        }
        return super.onTouchEvent(ev)
    }

    override fun computeScroll() {
        if (scroller.computeScrollOffset()) {
            scrollTo(scroller.currX, 0)
            postInvalidateOnAnimation()
        } else if (isSmoothScrolling) {
            isSmoothScrolling = false
            onScrollSettled?.invoke(currentPage)
        }
    }

    private fun recycleVelocityTracker() {
        velocityTracker?.recycle()
        velocityTracker = null
    }
}
