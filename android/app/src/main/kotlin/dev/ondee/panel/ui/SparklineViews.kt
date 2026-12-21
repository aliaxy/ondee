package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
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
            strokeWidth = OndeeTheme.dpF(context, 1.8f)
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
            color = OndeeTheme.LEVEL_OK
        }
    private val fillPaintA =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = withAlpha(OndeeTheme.LEVEL_OK, 38)
        }
    private val strokePaintB =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1.8f)
            strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND
            color = OndeeTheme.ACCENT_RAIN
        }
    private val fillPaintB =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = withAlpha(OndeeTheme.ACCENT_RAIN, 30)
        }
    private val gridPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 0.7f)
            color = OndeeTheme.BORDER
        }

    private val bufA = IntArray(MAX_SERIES_POINTS)
    private val bufB = IntArray(MAX_SERIES_POINTS)
    private var countA = 0
    private var countB = 0
    private var showGrid = false

    fun setData(
        seriesA: List<Int>,
        seriesB: List<Int>,
        colorA: Int,
        colorB: Int = OndeeTheme.ACCENT_RAIN,
        grid: Boolean = false,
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

        val padY = strokePaintA.strokeWidth
        val usableH = (h - padY * 2f).coerceAtLeast(1f)

        if (showGrid) {
            val y25 = padY + usableH * 0.25f
            val y50 = padY + usableH * 0.50f
            val y75 = padY + usableH * 0.75f
            canvas.drawLine(0f, y25, w, y25, gridPaint)
            canvas.drawLine(0f, y50, w, y50, gridPaint)
            canvas.drawLine(0f, y75, w, y75, gridPaint)
        }

        if (countB > 0) {
            drawSeries(
                canvas,
                bufB,
                countB,
                w,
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
                w,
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
        if (count == 1) {
            val y = padY + usableH * (1f - data[0] / 100f)
            linePath.moveTo(0f, y)
            linePath.lineTo(w, y)
            fillPath.moveTo(0f, h)
            fillPath.lineTo(0f, y)
            fillPath.lineTo(w, y)
            fillPath.lineTo(w, h)
            fillPath.close()
        } else {
            val stepX = w / (count - 1).toFloat()
            val y0 = padY + usableH * (1f - data[0] / 100f)
            linePath.moveTo(0f, y0)
            fillPath.moveTo(0f, h)
            fillPath.lineTo(0f, y0)
            for (i in 1 until count) {
                val x = i * stepX
                val y = padY + usableH * (1f - data[i] / 100f)
                linePath.lineTo(x, y)
                fillPath.lineTo(x, y)
            }
            fillPath.lineTo(w, h)
            fillPath.close()
        }
        canvas.drawPath(fillPath, fillPaint)
        canvas.drawPath(linePath, strokePaint)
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
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val subView: TextView
    private val singleRow: LinearLayout
    private val valueView: TextView
    private val unitView: TextView
    private val pairRow: LinearLayout
    private val aLabelView: TextView
    private val aValueView: TextView
    private val bLabelView: TextView
    private val bValueView: TextView
    private val sparklineView: SparklineView

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (dense) 8f else if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (dense) 6f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        // Header row: label (left) + sub (right)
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
                val sz = if (dense) 10f else if (compact) 11f else 12.5f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        header.addView(
            labelView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        header.addView(
            subView,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 5f)
            },
        )
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        // Single-metric value row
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
                dense -> if (compact) 16f else 18f
                else -> if (compact) 23f else 27f
            }
        val pairArrowSz =
            when {
                hero -> if (compact) 19f else 22f
                dense -> if (compact) 12f else 13.5f
                else -> if (compact) 16f else 18f
            }
        aLabelView = makePairText(context, pairArrowSz, OndeeTheme.ACCENT_SKY)
        aValueView = makePairText(context, pairValSz, OndeeTheme.TEXT_PRIMARY)
        bLabelView = makePairText(context, pairArrowSz, OndeeTheme.ACCENT_RAIN)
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

        // Dedicated lower sparkline area (takes remaining card height)
        sparklineView = SparklineView(context)
        addView(
            sparklineView,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, if (dense) 3f else 5f)
            },
        )
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        val isDual = widget.aValue.isNotEmpty() || widget.bValue.isNotEmpty()
        if (isDual) {
            singleRow.visibility = GONE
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
            val aColor =
                if (widget.color.isNotEmpty()) {
                    OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.ACCENT_SKY)
                } else {
                    OndeeTheme.ACCENT_SKY
                }
            if (aLabelView.currentTextColor != aColor) {
                aLabelView.setTextColor(aColor)
            }
            sparklineView.setData(
                seriesA = widget.series,
                seriesB = widget.seriesB,
                colorA = aColor,
                colorB = OndeeTheme.ACCENT_RAIN,
                grid = hero,
            )
        } else {
            pairRow.visibility = GONE
            singleRow.visibility = VISIBLE
            subView.visibility = VISIBLE
            if (subView.text.toString() != widget.sub) subView.text = widget.sub
            if (valueView.text.toString() != widget.value) valueView.text = widget.value
            if (unitView.text.toString() != widget.unit) unitView.text = widget.unit
            unitView.visibility = if (widget.unit.isEmpty()) GONE else VISIBLE

            val valueColor =
                when (widget.level) {
                    MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                    MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                    MetricLevel.OK -> OndeeTheme.TEXT_PRIMARY
                }
            if (valueView.currentTextColor != valueColor) {
                valueView.setTextColor(valueColor)
            }
            val accent =
                if (widget.level == MetricLevel.OK && widget.color.isNotEmpty()) {
                    OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.LEVEL_OK)
                } else {
                    OndeeTheme.levelColor(widget.level)
                }
            sparklineView.setData(
                seriesA = widget.series,
                seriesB = widget.seriesB,
                colorA = accent,
                colorB = OndeeTheme.ACCENT_RAIN,
                grid = hero,
            )
        }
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
                RelativeSizeSpan(0.50f),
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

/** Zero-allocation Canvas 270-degree open-bottom circular ring gauge. */
class RingGaugeView(context: Context, dense: Boolean) : View(context) {
    private val strokePx = OndeeTheme.dpF(context, if (dense) 5.5f else 7f)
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
    private var progress = 0f

    fun setProgress(value: Float, color: Int) {
        val clamped = value.coerceIn(0f, 1f)
        if (progress == clamped && fillPaint.color == color) return
        progress = clamped
        fillPaint.color = color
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
        canvas.drawArc(arcRect, 135f, 270f, false, trackPaint)
        if (progress > 0f) {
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
    private val labelView: TextView
    private val gaugeView: RingGaugeView
    private val valueView: TextView
    private val unitView: TextView
    private val subView: TextView

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (dense) 8f else if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (dense) 6f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                val sz = if (dense) 10.5f else if (compact) 11.5f else 13f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        addView(labelView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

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
        if (valueView.text.toString() != widget.value) valueView.text = widget.value
        if (unitView.text.toString() != widget.unit) unitView.text = widget.unit
        unitView.visibility = if (widget.unit.isEmpty()) GONE else VISIBLE
        if (subView.text.toString() != widget.sub) subView.text = widget.sub
        subView.visibility = if (widget.sub.isEmpty()) GONE else VISIBLE

        val valueColor =
            when (widget.level) {
                MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                MetricLevel.OK -> OndeeTheme.TEXT_PRIMARY
            }
        if (valueView.currentTextColor != valueColor) {
            valueView.setTextColor(valueColor)
        }
        val ringColor =
            if (widget.level == MetricLevel.OK && widget.color.isNotEmpty()) {
                OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.LEVEL_OK)
            } else {
                OndeeTheme.levelColor(widget.level)
            }
        gaugeView.setProgress(widget.progress ?: 0f, ringColor)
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
