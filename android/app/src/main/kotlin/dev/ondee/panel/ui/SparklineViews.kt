package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.DashPathEffect
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.Typeface
import android.text.SpannableString
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.text.style.RelativeSizeSpan
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.protocol.MetricLevel
import dev.ondee.panel.protocol.Widget

private const val MAX_SERIES_POINTS = 120

/**
 * Zero-allocation Canvas area sparkline supporting single-series and dual-series (e.g. NET ↑/↓ or
 * DISK R/W) live curves with optional hero reference gridlines.
 */
class SparklineView(context: Context) : View(context) {
    private val linePathA = Path()
    private val fillPathA = Path()
    private val linePathB = Path()
    private val fillPathB = Path()

    private val strokePaintA =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 2.0f)
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
            color = OndeeTheme.LEVEL_OK
        }
    private val fillPaintA = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val strokePaintB =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1.8f)
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
            color = OndeeTheme.ACCENT_RAIN
        }
    private val fillPaintB = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val dotHaloPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val dotCorePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val gridPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 0.8f)
            color = OndeeTheme.TRACK
            pathEffect = DashPathEffect(floatArrayOf(5f, 4f), 0f)
        }
    private val dotHaloR = OndeeTheme.dpF(context, 4.5f)
    private val dotCoreR = OndeeTheme.dpF(context, 2.3f)
    private var lastShaderH = 0f
    private var lastColorA = 0
    private var lastColorB = 0

    private val bufA = IntArray(MAX_SERIES_POINTS)
    private val bufB = IntArray(MAX_SERIES_POINTS)
    private var countA = 0
    private var countB = 0
    private var showGrid = true

    fun setData(
        seriesA: List<Int>,
        seriesB: List<Int>,
        colorA: Int,
        colorB: Int = OndeeTheme.SEMANTIC_NET_DOWN,
        grid: Boolean = true,
    ) {
        var changed =
            showGrid != grid || strokePaintA.color != colorA || strokePaintB.color != colorB
        showGrid = grid
        strokePaintA.color = colorA
        fillPaintA.color = withAlpha(colorA, 38)
        strokePaintB.color = colorB
        fillPaintB.color = withAlpha(colorB, 30)

        val nextA = seriesA.size.coerceAtMost(MAX_SERIES_POINTS)
        if (nextA != countA) changed = true
        for (i in 0 until nextA) {
            val v = seriesA[i].coerceIn(0, 100)
            if (bufA[i] != v) {
                bufA[i] = v
                changed = true
            }
        }
        countA = nextA

        val nextB = seriesB.size.coerceAtMost(MAX_SERIES_POINTS)
        if (nextB != countB) changed = true
        for (i in 0 until nextB) {
            val v = seriesB[i].coerceIn(0, 100)
            if (bufB[i] != v) {
                bufB[i] = v
                changed = true
            }
        }
        countB = nextB

        if (changed) {
            invalidate()
        }
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 2f || h <= 2f) return

        val padY = dotHaloR.coerceAtLeast(strokePaintA.strokeWidth)
        val rightInset = dotHaloR + 1f
        val usableW = (w - rightInset).coerceAtLeast(2f)
        val usableH = (h - padY * 2f).coerceAtLeast(1f)

        if (
            lastShaderH != h || lastColorA != strokePaintA.color || lastColorB != strokePaintB.color
        ) {
            lastShaderH = h
            lastColorA = strokePaintA.color
            lastColorB = strokePaintB.color
            fillPaintA.shader =
                LinearGradient(
                    0f,
                    padY,
                    0f,
                    h,
                    intArrayOf(withAlpha(lastColorA, 0x54), 0x00000000),
                    null,
                    Shader.TileMode.CLAMP,
                )
            fillPaintB.shader =
                LinearGradient(
                    0f,
                    padY,
                    0f,
                    h,
                    intArrayOf(withAlpha(lastColorB, 0x42), 0x00000000),
                    null,
                    Shader.TileMode.CLAMP,
                )
        }

        if (showGrid) {
            val y25 = padY + usableH * 0.25f
            val y50 = padY + usableH * 0.55f
            canvas.drawLine(0f, y25, usableW, y25, gridPaint)
            canvas.drawLine(0f, y50, usableW, y50, gridPaint)
        }

        if (countB > 0) {
            drawSeries(
                canvas,
                bufB,
                countB,
                usableW,
                h,
                padY,
                usableH,
                linePathB,
                fillPathB,
                strokePaintB,
                fillPaintB,
            )
        }
        if (countA > 0) {
            drawSeries(
                canvas,
                bufA,
                countA,
                usableW,
                h,
                padY,
                usableH,
                linePathA,
                fillPathA,
                strokePaintA,
                fillPaintA,
            )
        }
    }

    @Suppress("LongParameterList")
    private fun drawSeries(
        canvas: Canvas,
        data: IntArray,
        count: Int,
        w: Float,
        h: Float,
        padY: Float,
        usableH: Float,
        linePath: Path,
        fillPath: Path,
        strokePaint: Paint,
        fillPaint: Paint,
    ) {
        linePath.rewind()
        fillPath.rewind()
        var lastX = w
        var lastY = padY + usableH * (1f - data[0] / 100f)
        if (count == 1) {
            linePath.moveTo(0f, lastY)
            linePath.lineTo(w, lastY)
            fillPath.moveTo(0f, h)
            fillPath.lineTo(0f, lastY)
            fillPath.lineTo(w, lastY)
            fillPath.lineTo(w, h)
            fillPath.close()
        } else {
            val stepX = w / (count - 1).toFloat()
            var prevX = 0f
            var prevY = lastY
            linePath.moveTo(prevX, prevY)
            fillPath.moveTo(0f, h)
            fillPath.lineTo(prevX, prevY)
            for (i in 1 until count) {
                val x = i * stepX
                val y = padY + usableH * (1f - data[i] / 100f)
                val midX = (prevX + x) * 0.5f
                linePath.cubicTo(midX, prevY, midX, y, x, y)
                fillPath.cubicTo(midX, prevY, midX, y, x, y)
                prevX = x
                prevY = y
            }
            lastX = prevX
            lastY = prevY
            fillPath.lineTo(lastX, h)
            fillPath.close()
        }
        canvas.drawPath(fillPath, fillPaint)
        canvas.drawPath(linePath, strokePaint)
        dotHaloPaint.color = withAlpha(strokePaint.color, 0x44)
        dotCorePaint.color = OndeeTheme.blendColor(strokePaint.color, 0xFFFFFFFF.toInt(), 0.35f)
        canvas.drawCircle(lastX, lastY, dotHaloR, dotHaloPaint)
        canvas.drawCircle(lastX, lastY, dotCoreR, dotCorePaint)
    }

    private fun withAlpha(color: Int, alpha: Int): Int =
        Color.argb(alpha, Color.red(color), Color.green(color), Color.blue(color))
}

/**
 * Native 'sparkline' primitive card adapting across normal (2x2), dense (3x2 / hero side), and hero
 * (1+2 / 1+3 main / 2x1 wide) cells for both single and dual-series metrics.
 */
class SparklineCardView(
    context: Context,
    compact: Boolean,
    private val hero: Boolean,
    dense: Boolean,
    private val short: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val subView: TextView
    private val headerMetaView: TextView
    private var lastMetaPillColor: Int = 0
    private val singleRow: LinearLayout
    private val valueView: TextView
    private val unitView: TextView
    private val sideStack: LinearLayout
    private val badgeView: TextView
    private val sideSubView: TextView
    private val pairRow: LinearLayout
    private val aLabelView: TextView
    private val aValueView: TextView
    private val bLabelView: TextView
    private val bValueView: TextView
    private val sparklineView: SparklineView

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val padH = OndeeTheme.dp(context, if (dense) 7f else if (compact) 10.5f else 13f)
        val padV = OndeeTheme.dp(context, if (dense) 5f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        // Row 1 (~16dp): label (left) + meta/sub (right)
        val header =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                val sz = if (dense) 10.5f else if (compact) 11.5f else 13f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        subView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                val sz = if (dense) 9.5f else if (compact) 10.5f else 12f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        headerMetaView =
            TextView(context).apply {
                setTextColor(OndeeTheme.BADGE_TEXT)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 8.5f else 9.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                val bh = OndeeTheme.dp(context, if (dense) 5f else 7f)
                val bv = OndeeTheme.dp(context, 1.5f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        header.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        header.addView(
            subView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 5f)
            },
        )
        header.addView(
            headerMetaView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 5f)
            },
        )
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        // Row 2 (~36dp): value + unit (left) and pill badge + compact sub stack (right)
        singleRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.BOTTOM
            }
        valueView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                val sz =
                    when {
                        hero -> if (compact) 36f else 42f
                        dense -> if (compact) 21f else 25f
                        else -> if (compact) 27f else 33f
                    }
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        unitView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                val sz = if (dense) 11.5f else if (compact) 13.5f else 15.5f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
                includeFontPadding = false
                maxLines = 1
            }
        sideStack =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.END
                visibility = GONE
            }
        badgeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 11f else 14f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        sideSubView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 8.5f else 10.5f)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        sideStack.addView(
            badgeView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        sideStack.addView(
            sideSubView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 1.5f)
            },
        )
        singleRow.addView(
            valueView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        singleRow.addView(
            unitView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 3f)
                bottomMargin = OndeeTheme.dp(context, 2f)
            },
        )
        singleRow.addView(
            sideStack,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, if (dense) 4f else 6f)
                bottomMargin = OndeeTheme.dp(context, 1f)
            },
        )
        addView(
            singleRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 2f)
            },
        )

        // Dual-series readout row (fixed left/right 50/50 halves: ↑ left, ↓ right)
        pairRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.BOTTOM
                visibility = GONE
            }
        val pairValSz =
            when {
                hero -> if (compact) 30f else 34f
                dense -> if (compact) 13.5f else 15.5f
                else -> if (compact) 23f else 27f
            }
        val pairArrowSz =
            when {
                hero -> if (compact) 19f else 22f
                dense -> if (compact) 10.5f else 12f
                else -> if (compact) 16f else 18f
            }
        aLabelView = makePairText(context, pairArrowSz, OndeeTheme.SEMANTIC_NET_UP)
        aValueView = makePairText(context, pairValSz, OndeeTheme.TEXT_PRIMARY)
        bLabelView = makePairText(context, pairArrowSz, OndeeTheme.SEMANTIC_NET_DOWN)
        bValueView = makePairText(context, pairValSz, OndeeTheme.TEXT_PRIMARY)

        pairRow.addView(
            wrapPairLine(context, aLabelView, aValueView),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        pairRow.addView(
            wrapPairLine(context, bLabelView, bValueView),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, if (dense) 4f else 6f)
            },
        )
        addView(
            pairRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, if (dense) 2f else 4f)
            },
        )

        // Row 3 (~53dp): dedicated lower sparkline area with 3 subtle gridlines
        sparklineView = SparklineView(context)
        if (short) {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(
                OndeeTheme.dp(context, 8f),
                OndeeTheme.dp(context, 4f),
                OndeeTheme.dp(context, 8f),
                OndeeTheme.dp(context, 4f),
            )
            header.removeAllViews()
            removeAllViews()
            valueView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17f)
            unitView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 10f)
            aValueView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f)
            bValueView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f)
            aLabelView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 10f)
            bLabelView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 10f)
            val leftCol =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            leftCol.addView(
                labelView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            leftCol.addView(
                singleRow,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            leftCol.addView(
                pairRow,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            sideStack.visibility = GONE
            addView(leftCol, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            addView(
                sparklineView,
                LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 8f)
                },
            )
        } else {
            addView(
                sparklineView,
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                    topMargin = OndeeTheme.dp(context, if (dense) 3f else 4f)
                },
            )
        }
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        val isDual = widget.aValue.isNotEmpty() || widget.bValue.isNotEmpty()
        if (isDual) {
            bindDual(widget)
        } else {
            bindSingle(widget)
        }
    }

    private fun bindDual(widget: Widget) {
        singleRow.visibility = GONE
        headerMetaView.visibility = GONE
        subView.setTextColor(OndeeTheme.TEXT_SECONDARY)
        subView.visibility = if (widget.sub.isEmpty()) GONE else VISIBLE
        if (subView.text.toString() != widget.sub) subView.text = widget.sub
        pairRow.visibility = VISIBLE
        if (aLabelView.text.toString() != widget.aLabel) aLabelView.text = widget.aLabel
        if (aValueView.text.toString() != widget.aValue) {
            aValueView.text = formatPairValue(widget.aValue)
        }
        if (bLabelView.text.toString() != widget.bLabel) bLabelView.text = widget.bLabel
        if (bValueView.text.toString() != widget.bValue) {
            bValueView.text = formatPairValue(widget.bValue)
        }
        val aColor = OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.SEMANTIC_NET_UP)
        val bColor = OndeeTheme.parseColorOrDefault(widget.colorB, OndeeTheme.SEMANTIC_NET_DOWN)
        if (aLabelView.currentTextColor != aColor) aLabelView.setTextColor(aColor)
        if (bLabelView.currentTextColor != bColor) bLabelView.setTextColor(bColor)
        sparklineView.setData(
            seriesA = widget.series,
            seriesB = widget.seriesB,
            colorA = aColor,
            colorB = bColor,
            grid = true,
        )
    }

    private fun bindSingle(widget: Widget) {
        pairRow.visibility = GONE
        singleRow.visibility = VISIBLE

        val lineColor = OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.LEVEL_OK)
        if (widget.meta.isNotEmpty()) {
            subView.visibility = GONE
            headerMetaView.visibility = VISIBLE
            if (headerMetaView.text.toString() != widget.meta) headerMetaView.text = widget.meta
            if (lastMetaPillColor != lineColor) {
                lastMetaPillColor = lineColor
                headerMetaView.background = OndeeTheme.tintedPillDrawable(context, lineColor)
                headerMetaView.setTextColor(lineColor)
            }
        } else {
            headerMetaView.visibility = GONE
            val fallbackSub = if (widget.badge.isEmpty()) widget.sub else ""
            subView.setTextColor(OndeeTheme.TEXT_SECONDARY)
            subView.visibility = if (fallbackSub.isEmpty()) GONE else VISIBLE
            if (subView.text.toString() != fallbackSub) subView.text = fallbackSub
        }

        if (valueView.text.toString() != widget.value) valueView.text = widget.value
        if (unitView.text.toString() != widget.unit) unitView.text = widget.unit
        unitView.visibility = if (widget.unit.isEmpty() || !widget.available) GONE else VISIBLE

        val showBadge = widget.badge.isNotEmpty()
        val showSideSub = widget.sub.isNotEmpty() && (widget.meta.isNotEmpty() || showBadge)
        sideStack.visibility = if (!short && (showBadge || showSideSub)) VISIBLE else GONE
        badgeView.visibility = if (showBadge) VISIBLE else GONE
        if (showBadge && badgeView.text.toString() != widget.badge) badgeView.text = widget.badge
        sideSubView.visibility = if (showSideSub) VISIBLE else GONE
        if (showSideSub && sideSubView.text.toString() != widget.sub) sideSubView.text = widget.sub

        val valueColor =
            when {
                !widget.available -> OndeeTheme.TEXT_DIM
                widget.level == MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                widget.level == MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                else -> OndeeTheme.TEXT_PRIMARY
            }
        if (valueView.currentTextColor != valueColor) {
            valueView.setTextColor(valueColor)
        }
        val lineColorB = OndeeTheme.parseColorOrDefault(widget.colorB, OndeeTheme.SEMANTIC_NET_DOWN)
        sparklineView.setData(
            seriesA = widget.series,
            seriesB = widget.seriesB,
            colorA = lineColor,
            colorB = lineColorB,
            grid = true,
        )
    }

    private fun makePairText(context: Context, sizeSp: Float, color: Int): TextView =
        TextView(context).apply {
            setTextColor(color)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, sizeSp)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            fontFeatureSettings = "tnum"
            includeFontPadding = false
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }

    private fun formatPairValue(raw: String): CharSequence {
        val spaceIdx = raw.indexOf(' ')
        if (spaceIdx <= 0 || spaceIdx >= raw.length - 1) return raw
        return SpannableString(raw).apply {
            setSpan(
                RelativeSizeSpan(0.55f),
                spaceIdx,
                raw.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
            setSpan(
                ForegroundColorSpan(OndeeTheme.TEXT_SECONDARY),
                spaceIdx,
                raw.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
        }
    }

    private fun wrapPairLine(context: Context, tag: TextView, value: TextView): LinearLayout =
        LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = Gravity.BOTTOM
            addView(
                tag,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    bottomMargin = OndeeTheme.dp(context, 2f)
                },
            )
            addView(
                value,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 3f)
                },
            )
        }
}

/**
 * Zero-allocation Canvas 270-degree precision horseshoe ring gauge with inner concentric hairline.
 */
class RingGaugeView(context: Context, dense: Boolean) : View(context) {
    private val strokePx = OndeeTheme.dpF(context, if (dense) 6f else 7.5f)
    private val innerPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1f)
            color = OndeeTheme.withAlpha(OndeeTheme.TRACK, 0xB8)
        }
    private val trackPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = strokePx
            strokeCap = Paint.Cap.ROUND
            color = OndeeTheme.TRACK
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = strokePx
            strokeCap = Paint.Cap.ROUND
            color = OndeeTheme.LEVEL_OK
        }
    private val arcRect = RectF()
    private val innerRect = RectF()
    private var progress = 0f
    private var activeColor = OndeeTheme.LEVEL_OK
    private var lastShaderDim = 0f
    private var lastShaderColor = 0

    fun setProgress(value: Float, color: Int) {
        val clamped = value.coerceIn(0f, 1f)
        if (progress == clamped && activeColor == color) return
        progress = clamped
        activeColor = color
        fillPaint.color = color
        lastShaderColor = 0
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        val diameter = minOf(w, h) - strokePx * 1.4f
        if (diameter <= 4f) return
        val left = (w - diameter) / 2f
        val top = (h - diameter) / 2f
        arcRect.set(left, top, left + diameter, top + diameter)
        val inset = strokePx * 1.15f
        if (diameter > inset * 2.5f) {
            innerRect.set(
                left + inset,
                top + inset,
                left + diameter - inset,
                top + diameter - inset,
            )
            canvas.drawArc(innerRect, 135f, 270f, false, innerPaint)
        }
        canvas.drawArc(arcRect, 135f, 270f, false, trackPaint)
        if (progress > 0f) {
            if (lastShaderDim != diameter || lastShaderColor != activeColor) {
                lastShaderDim = diameter
                lastShaderColor = activeColor
                val hi = OndeeTheme.blendColor(activeColor, 0xFFFFFFFF.toInt(), 0.25f)
                fillPaint.shader =
                    LinearGradient(
                        left,
                        top + diameter,
                        left + diameter,
                        top,
                        intArrayOf(activeColor, hi),
                        null,
                        Shader.TileMode.CLAMP,
                    )
            }
            canvas.drawArc(arcRect, 135f, 270f * progress, false, fillPaint)
        }
    }
}

/** Native 'ring' primitive card: header + centered 270° Canvas ring gauge + optional subtitle. */
class RingCardView(
    context: Context,
    compact: Boolean,
    hero: Boolean,
    dense: Boolean,
) : LinearLayout(context), WidgetBindable {
    private val glassBg =
        OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
    private val labelView: TextView
    private val metaView: TextView
    private var lastMetaPillColor: Int = 0
    private val gaugeView: RingGaugeView
    private val valueView: TextView
    private val unitView: TextView
    private val subView: TextView

    init {
        orientation = VERTICAL
        background = glassBg
        val padH = OndeeTheme.dp(context, if (dense) 7f else if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (dense) 5f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        val header =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                val sz = if (dense) 10.5f else if (compact) 11.5f else 13f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        metaView =
            TextView(context).apply {
                setTextColor(OndeeTheme.BADGE_TEXT)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 8f else 9f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                val bh = OndeeTheme.dp(context, if (dense) 4.5f else 6f)
                val bv = OndeeTheme.dp(context, 1.5f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        header.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        header.addView(
            metaView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val ringFrame = FrameLayout(context)
        gaugeView = RingGaugeView(context, dense)
        ringFrame.addView(
            gaugeView,
            FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT,
            ),
        )

        val centerCol =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.CENTER
            }
        valueView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                val sz =
                    when {
                        hero -> if (compact) 28f else 34f
                        dense -> if (compact) 16f else 19f
                        else -> if (compact) 20f else 24f
                    }
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
            }
        unitView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 9.5f else 11f)
                includeFontPadding = false
                maxLines = 1
            }
        centerCol.addView(
            valueView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        centerCol.addView(
            unitView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        ringFrame.addView(
            centerCol,
            FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.CENTER,
            ),
        )
        addView(ringFrame, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        subView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 9.5f else 11f)
                fontFeatureSettings = "tnum"
                gravity = Gravity.CENTER
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        addView(subView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        val pillAccent = OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.LEVEL_OK)
        metaView.visibility = if (widget.meta.isEmpty()) GONE else VISIBLE
        if (widget.meta.isNotEmpty()) {
            if (metaView.text.toString() != widget.meta) metaView.text = widget.meta
            if (lastMetaPillColor != pillAccent) {
                lastMetaPillColor = pillAccent
                metaView.background = OndeeTheme.tintedPillDrawable(context, pillAccent)
                metaView.setTextColor(pillAccent)
            }
        }
        if (valueView.text.toString() != widget.value) valueView.text = widget.value
        if (unitView.text.toString() != widget.unit) unitView.text = widget.unit
        unitView.visibility = if (widget.unit.isEmpty() || !widget.available) GONE else VISIBLE
        val footer = widget.badge.ifEmpty { widget.sub }
        if (subView.text.toString() != footer) subView.text = footer
        subView.visibility = if (footer.isEmpty()) GONE else VISIBLE

        val valueColor =
            when {
                !widget.available -> OndeeTheme.TEXT_DIM
                widget.level == MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                widget.level == MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                else -> OndeeTheme.TEXT_PRIMARY
            }
        if (valueView.currentTextColor != valueColor) {
            valueView.setTextColor(valueColor)
        }
        val ringColor =
            when {
                !widget.available -> OndeeTheme.TEXT_DIM
                widget.level == MetricLevel.OK && widget.color.isNotEmpty() ->
                    OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.LEVEL_OK)
                else -> OndeeTheme.levelColor(widget.level)
            }
        val alertRim =
            when {
                !widget.available -> null
                widget.level == MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                widget.level == MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                else -> null
            }
        glassBg.setAlertRim(alertRim)
        gaugeView.setProgress(if (widget.available) (widget.progress ?: 0f) else 0f, ringColor)
    }
}

/** Subtle empty slot placeholder preserving monitor template slot geometry. */
class EmptySlotView(context: Context, compact: Boolean) : View(context), WidgetBindable {
    init {
        background =
            OndeeTheme.roundedCardDrawable(
                context = context,
                fillColor = OndeeTheme.BG,
                strokeColor = OndeeTheme.BORDER,
                radiusDp = if (compact) 9f else 11f,
            )
        alpha = 0.4f
    }

    override fun bind(widget: Widget) = Unit
}
