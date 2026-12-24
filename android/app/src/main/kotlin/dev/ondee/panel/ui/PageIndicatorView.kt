package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup.LayoutParams
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R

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
            color = OndeeTheme.BORDER_ACTIVE
            style = Paint.Style.FILL
        }

    fun applyThemeColors() {
        activePaint.color = OndeeTheme.ACCENT_MOON
        inactivePaint.color = OndeeTheme.BORDER_ACTIVE
        invalidate()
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
        val countChanged = pageCount != safeCount
        pageCount = safeCount
        selectedIndex = safeSelected
        visibility = if (safeCount > 1) VISIBLE else INVISIBLE
        if (countChanged) requestLayout()
        invalidate()
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val dotsWidth =
            if (pageCount <= 1) {
                0f
            } else {
                (pageCount - 1) * inactiveWidth + activeWidth + (pageCount - 1) * gap
            }
        val desiredW =
            (dotsWidth + OndeeTheme.dpF(context, 32f))
                .toInt()
                .coerceAtLeast(OndeeTheme.dp(context, 48f))
        val desiredH = OndeeTheme.dp(context, 28f)
        setMeasuredDimension(
            resolveSize(desiredW, widthMeasureSpec),
            resolveSize(desiredH, heightMeasureSpec),
        )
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

internal data class TopChromeHandles(
    val container: FrameLayout,
    val pageIndicator: PageIndicatorView,
    val hostDot: View,
    val hostName: TextView,
    val unreadPill: TextView,
    val hostPill: LinearLayout,
    val standbyPill: FrameLayout,
    val moonIcon: ImageView,
) {
    fun applyTheme(context: Context) {
        pageIndicator.applyThemeColors()
        hostPill.background =
            OndeeTheme.roundedCardDrawable(context, OndeeTheme.SURFACE, OndeeTheme.BORDER, 12f)
        hostName.setTextColor(OndeeTheme.TEXT_SECONDARY)
        standbyPill.background =
            OndeeTheme.roundedCardDrawable(context, OndeeTheme.SURFACE, OndeeTheme.BORDER, 12f)
        moonIcon.setImageDrawable(SystemIconDrawable("display_off", OndeeTheme.TEXT_SECONDARY))
        unreadPill.background =
            OndeeTheme.roundedCardDrawable(
                context,
                OndeeTheme.ACCENT_SKY,
                OndeeTheme.ACCENT_SKY,
                11f,
            )
        unreadPill.setTextColor(if (OndeeTheme.isLight) 0xFFFFFFFF.toInt() else 0xFF0A0E14.toInt())
    }
}

/**
 * Builds the single unified 28dp top chrome (host pill · page dots · unread pill + standby pill).
 * Placing all chrome at the top avoids LX04's bottom 20dp (30px) SystemUI home-gesture strip with
 * zero wasted bottom clearance, while 20dp/22dp horizontal insets stay clear of the left/right edge
 * strips.
 */
internal fun createTopChrome(
    context: Context,
    compact: Boolean,
    onSelectPage: (Int) -> Unit,
    onTapHost: () -> Unit,
    onTapStandby: () -> Unit,
    onTapUnread: () -> Unit = {},
): TopChromeHandles {
    val bar =
        FrameLayout(context).apply {
            setPadding(
                OndeeTheme.dp(context, 20f),
                OndeeTheme.dp(context, 2f),
                OndeeTheme.dp(context, 22f),
                0,
            )
        }
    val indicator =
        PageIndicatorView(context).apply {
            this.onSelectPage = onSelectPage
        }
    bar.addView(
        indicator,
        FrameLayout.LayoutParams(
            LayoutParams.WRAP_CONTENT,
            LayoutParams.MATCH_PARENT,
            Gravity.CENTER,
        ),
    )

    val pillPadH = OndeeTheme.dp(context, 9f)
    val pillPadV = OndeeTheme.dp(context, 3f)
    val hostWrap =
        FrameLayout(context).apply {
            minimumWidth = OndeeTheme.dp(context, 88f)
            setPadding(0, 0, OndeeTheme.dp(context, 12f), 0)
            setOnClickListener { onTapHost() }
        }
    val hostPill =
        LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            background =
                OndeeTheme.roundedCardDrawable(context, OndeeTheme.SURFACE, OndeeTheme.BORDER, 12f)
            setPadding(pillPadH, pillPadV, pillPadH, pillPadV)
        }
    val dotView =
        View(context).apply { background = OndeeTheme.circleDrawable(OndeeTheme.STATUS_OFFLINE) }
    val dotSize = OndeeTheme.dp(context, 6.5f)
    val nameView =
        TextView(context).apply {
            text = context.getString(R.string.status_no_hosts)
            setTextColor(OndeeTheme.TEXT_SECONDARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 11.5f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            maxLines = 1
            maxWidth = OndeeTheme.dp(context, if (compact) 150f else 220f)
            ellipsize = TextUtils.TruncateAt.END
        }
    hostPill.addView(dotView, LinearLayout.LayoutParams(dotSize, dotSize))
    hostPill.addView(
        nameView,
        LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
            leftMargin = OndeeTheme.dp(context, 5f)
        },
    )
    hostWrap.addView(
        hostPill,
        FrameLayout.LayoutParams(
            LayoutParams.WRAP_CONTENT,
            LayoutParams.WRAP_CONTENT,
            Gravity.START or Gravity.CENTER_VERTICAL,
        ),
    )
    bar.addView(
        hostWrap,
        FrameLayout.LayoutParams(
            LayoutParams.WRAP_CONTENT,
            LayoutParams.MATCH_PARENT,
            Gravity.START or Gravity.CENTER_VERTICAL,
        ),
    )

    val rightGroup =
        LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.END or Gravity.CENTER_VERTICAL
        }

    val unreadPill =
        TextView(context).apply {
            visibility = View.GONE
            setTextColor(0xFF0A0E14.toInt())
            setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10f else 10.5f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            gravity = Gravity.CENTER
            minWidth = OndeeTheme.dp(context, 22f)
            background =
                OndeeTheme.roundedCardDrawable(
                    context,
                    OndeeTheme.ACCENT_SKY,
                    OndeeTheme.ACCENT_SKY,
                    11f,
                )
            setPadding(OndeeTheme.dp(context, 7f), pillPadV, OndeeTheme.dp(context, 7f), pillPadV)
            setOnClickListener { onTapUnread() }
        }
    rightGroup.addView(
        unreadPill,
        LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
            rightMargin = OndeeTheme.dp(context, 6f)
        },
    )

    val standbyWrap =
        FrameLayout(context).apply {
            contentDescription = context.getString(R.string.standby_manual)
            setPadding(OndeeTheme.dp(context, 4f), 0, 0, 0)
            setOnClickListener { onTapStandby() }
        }
    val standbyPill =
        FrameLayout(context).apply {
            background =
                OndeeTheme.roundedCardDrawable(context, OndeeTheme.SURFACE, OndeeTheme.BORDER, 12f)
            setPadding(pillPadH, pillPadV, pillPadH, pillPadV)
        }
    val iconSize = OndeeTheme.dp(context, 14f)
    val moonIcon =
        ImageView(context).apply {
            setImageDrawable(SystemIconDrawable("display_off", OndeeTheme.TEXT_SECONDARY))
        }
    standbyPill.addView(moonIcon, FrameLayout.LayoutParams(iconSize, iconSize, Gravity.CENTER))
    standbyWrap.addView(
        standbyPill,
        FrameLayout.LayoutParams(
            LayoutParams.WRAP_CONTENT,
            LayoutParams.WRAP_CONTENT,
            Gravity.END or Gravity.CENTER_VERTICAL,
        ),
    )
    rightGroup.addView(
        standbyWrap,
        LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.MATCH_PARENT),
    )
    bar.addView(
        rightGroup,
        FrameLayout.LayoutParams(
            LayoutParams.WRAP_CONTENT,
            LayoutParams.MATCH_PARENT,
            Gravity.END or Gravity.CENTER_VERTICAL,
        ),
    )
    return TopChromeHandles(
        container = bar,
        pageIndicator = indicator,
        hostDot = dotView,
        hostName = nameView,
        unreadPill = unreadPill,
        hostPill = hostPill,
        standbyPill = standbyPill,
        moonIcon = moonIcon,
    )
}
