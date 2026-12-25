package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.LinearGradient
import android.graphics.Paint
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
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.protocol.CapacityBar
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.MetricLevel
import dev.ondee.panel.protocol.MonitorTemplate
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.protocol.WidgetKind

/** Zero-allocation Canvas horizontal rounded capsule progress bar with gradient + endpoint pip. */
class MetricProgressBar(context: Context) : View(context) {
    private val trackPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.TRACK
            style = Paint.Style.FILL
        }
    private val fillPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.LEVEL_OK
            style = Paint.Style.FILL
        }
    private val pipPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0xE6FFFFFF.toInt()
            style = Paint.Style.FILL
        }
    private val pipMinH = OndeeTheme.dpF(context, 6f)
    private val rect = RectF()
    private var progress = 0f
    private var activeColor = OndeeTheme.LEVEL_OK
    private var lastShaderW = 0f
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
        if (w <= 0f || h <= 0f) return
        val r = h / 2f
        rect.set(0f, 0f, w, h)
        canvas.drawRoundRect(rect, r, r, trackPaint)
        if (progress > 0f) {
            val fillW = (w * progress).coerceAtLeast(h.coerceAtMost(w))
            if (lastShaderW != fillW || lastShaderColor != activeColor) {
                lastShaderW = fillW
                lastShaderColor = activeColor
                val hi = OndeeTheme.blendColor(activeColor, 0xFFFFFFFF.toInt(), 0.24f)
                fillPaint.shader =
                    LinearGradient(
                        0f,
                        0f,
                        fillW,
                        0f,
                        intArrayOf(activeColor, hi),
                        null,
                        Shader.TileMode.CLAMP,
                    )
            }
            rect.set(0f, 0f, fillW, h)
            canvas.drawRoundRect(rect, r, r, fillPaint)
            if (h >= pipMinH && fillW >= h * 1.4f) {
                canvas.drawCircle(fillW - r, h * 0.5f, (h * 0.27f).coerceAtLeast(1.8f), pipPaint)
            }
        }
    }
}

interface WidgetBindable {
    fun bind(widget: Widget)
}

/**
 * Native 'metric' primitive card: label + sub on top, large tabular value + unit in middle, crisp
 * horizontal rounded progress bar on bottom.
 */
class MetricCardView(
    context: Context,
    compact: Boolean,
    private val short: Boolean = false,
    private val narrow: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val glassBg =
        OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
    private val statusDot: View
    private val labelView: TextView
    private val subView: TextView
    private val valueView: TextView
    private val unitView: TextView
    private val badgeView: TextView
    private val progressBar: MetricProgressBar

    init {
        orientation = VERTICAL
        background = glassBg
        val padH = OndeeTheme.dp(context, if (narrow) 8f else if (compact) 10.5f else 14f)
        val padV =
            OndeeTheme.dp(
                context,
                if (short) 5f else if (narrow) 6.5f else if (compact) 8.5f else 11f,
            )
        setPadding(padH, padV, padH, padV)

        statusDot =
            View(context).apply { background = OndeeTheme.circleDrawable(OndeeTheme.ACCENT_MOON) }
        val dotSz = OndeeTheme.dp(context, if (short || narrow) 5f else 6f)

        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 10.5f else if (compact) 11.5f else 13.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        subView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 9f else if (compact) 11f else 12.5f,
                )
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        valueView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short -> 18f
                        narrow -> 25f
                        compact -> 34f
                        else -> 42f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        unitView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short -> 11f
                        narrow -> 12f
                        compact -> 15f
                        else -> 17f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
                includeFontPadding = false
                maxLines = 1
            }
        badgeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.BADGE_TEXT)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 9f else if (compact) 10f else 11.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                background = OndeeTheme.pillBadgeDrawable(context)
                val bh = OndeeTheme.dp(context, if (narrow) 5f else 6f)
                val bv = OndeeTheme.dp(context, if (narrow) 1.5f else 2f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        progressBar = MetricProgressBar(context)

        if (short) {
            gravity = Gravity.CENTER_VERTICAL
            val topRow =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            topRow.addView(
                statusDot,
                LayoutParams(dotSz, dotSz).apply { rightMargin = OndeeTheme.dp(context, 4.5f) },
            )
            topRow.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            topRow.addView(
                valueView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            topRow.addView(
                unitView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 2f)
                },
            )
            addView(topRow, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            addView(
                progressBar,
                LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 5f)).apply {
                    topMargin = OndeeTheme.dp(context, 5f)
                },
            )
        } else {
            val header =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            header.addView(
                statusDot,
                LayoutParams(dotSz, dotSz).apply { rightMargin = OndeeTheme.dp(context, 5f) },
            )
            header.addView(
                labelView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            header.addView(
                subView,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, if (narrow) 4f else 6f)
                },
            )
            addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            val valueRow =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.BOTTOM
                }
            valueRow.addView(
                valueView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            valueRow.addView(
                unitView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, if (narrow) 3f else 4f)
                    bottomMargin = OndeeTheme.dp(context, 2f)
                },
            )
            if (narrow) {
                addView(valueRow, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
                addView(
                    badgeView,
                    LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                        topMargin = OndeeTheme.dp(context, 2f)
                    },
                )
            } else {
                valueRow.addView(View(context), LayoutParams(0, 1, 1f))
                valueRow.addView(
                    badgeView,
                    LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                        leftMargin = OndeeTheme.dp(context, 6f)
                        bottomMargin = OndeeTheme.dp(context, 4f)
                    },
                )
                addView(valueRow, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
            }
            addView(
                progressBar,
                LayoutParams(
                        LayoutParams.MATCH_PARENT,
                        OndeeTheme.dp(context, if (narrow) 6f else if (compact) 7.5f else 8.5f),
                    )
                    .apply {
                        topMargin =
                            OndeeTheme.dp(context, if (narrow) 4f else if (compact) 6f else 8f)
                    },
            )
        }
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        val headerRight = if (widget.meta.isNotEmpty()) widget.meta else widget.sub
        if (widget.meta.isNotEmpty()) {
            val accent = OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.ACCENT_SKY)
            subView.background = OndeeTheme.tintedPillDrawable(context, accent)
            subView.setTextColor(accent)
            val ph = OndeeTheme.dp(context, 5.5f)
            val pv = OndeeTheme.dp(context, 1.5f)
            subView.setPadding(ph, pv, ph, pv)
        } else {
            subView.background = null
            subView.setTextColor(OndeeTheme.TEXT_SECONDARY)
            subView.setPadding(0, 0, 0, 0)
        }
        if (subView.text.toString() != headerRight) subView.text = headerRight
        if (valueView.text.toString() != widget.value) valueView.text = widget.value
        if (unitView.text.toString() != widget.unit) unitView.text = widget.unit
        unitView.visibility = if (widget.unit.isEmpty() || !widget.available) GONE else VISIBLE
        badgeView.visibility = if (short || widget.badge.isEmpty()) GONE else VISIBLE
        if (widget.badge.isNotEmpty() && badgeView.text.toString() != widget.badge) {
            badgeView.text = widget.badge
        }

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
        applyAlertVisuals(widget)

        val p = widget.progress
        if (p != null && widget.available) {
            progressBar.visibility = VISIBLE
            val fillColor =
                if (widget.level == MetricLevel.OK && widget.color.isNotEmpty()) {
                    OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.LEVEL_OK)
                } else {
                    OndeeTheme.levelColor(widget.level)
                }
            progressBar.setProgress(p, fillColor)
        } else if (p != null) {
            progressBar.visibility = VISIBLE
            progressBar.setProgress(0f, OndeeTheme.TEXT_DIM)
        } else {
            progressBar.visibility = GONE
        }
    }

    private fun applyAlertVisuals(widget: Widget) {
        val alertRim =
            when {
                !widget.available -> null
                widget.level == MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                widget.level == MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                else -> null
            }
        glassBg.setAlertRim(alertRim)
        val dotColor =
            alertRim ?: OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.ACCENT_MOON)
        statusDot.background = OndeeTheme.circleDrawable(dotColor)
        labelView.setTextColor(
            alertRim ?: OndeeTheme.parseColorOrNull(widget.color) ?: OndeeTheme.TEXT_SECONDARY
        )
    }
}

/**
 * Composite 'storage_ram' primitive card integrating top-right uptime, RAM progress bar,
 * conditional VRAM bar, and up to 3 side-by-side disk bars with zero per-tick allocations.
 */
class StorageRamCardView(
    context: Context,
    compact: Boolean,
    dense: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private data class BarRow(
        val container: LinearLayout,
        val label: TextView,
        val tag: TextView,
        val value: TextView,
        val bar: MetricProgressBar,
    )

    private val labelView: TextView
    private val metaView: TextView
    private var lastMetaPillColor: Int = 0
    private val memRows = ArrayList<BarRow>(2)
    private val diskRowContainer: LinearLayout
    private val diskCols = ArrayList<BarRow>(3)

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val padH = OndeeTheme.dp(context, if (dense) 7f else if (compact) 10.5f else 13f)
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
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (dense) 10.5f else if (compact) 11.5f else 13f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        metaView =
            TextView(context).apply {
                setTextColor(OndeeTheme.SEMANTIC_RAM)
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
            metaView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val bodyWrap =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.CENTER_VERTICAL
            }
        for (i in 0 until 2) {
            val row = buildBarRow(context, compact, dense, barHeightDp = if (dense) 4.5f else 5.5f)
            row.container.visibility = GONE
            memRows.add(row)
            bodyWrap.addView(
                row.container,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (i > 0) topMargin = OndeeTheme.dp(context, if (dense) 5f else 8f)
                },
            )
        }

        diskRowContainer =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.BOTTOM
                visibility = GONE
            }
        val gap = OndeeTheme.dp(context, if (dense) 3.5f else 7f)
        for (i in 0 until 3) {
            val col =
                buildBarRow(
                    context,
                    compact,
                    dense,
                    barHeightDp = if (dense) 4f else 5f,
                    diskCol = true,
                )
            col.container.visibility = GONE
            diskCols.add(col)
            diskRowContainer.addView(
                col.container,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    if (i > 0) leftMargin = gap
                },
            )
        }
        bodyWrap.addView(
            diskRowContainer,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, if (dense) 5f else 8f)
            },
        )
        addView(
            bodyWrap,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, if (dense) 2f else 4f)
            },
        )
    }

    private fun buildBarRow(
        context: Context,
        compact: Boolean,
        dense: Boolean,
        barHeightDp: Float,
        diskCol: Boolean = false,
    ): BarRow {
        val box = LinearLayout(context).apply { orientation = VERTICAL }
        val top =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val textSz =
            when {
                dense && diskCol -> 8.5f
                dense -> 9.5f
                compact -> 11f
                else -> 12.5f
            }
        val lbl =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, textSz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        val tag =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (dense) 7.5f else 8.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                background =
                    OndeeTheme.roundedCardDrawable(
                        context,
                        fillColor = OndeeTheme.BADGE_FILL,
                        strokeColor = OndeeTheme.BORDER,
                        radiusDp = 5f,
                        strokeWidthDp = 0.6f,
                    )
                val th = OndeeTheme.dp(context, 4.5f)
                val tv = OndeeTheme.dp(context, 1f)
                setPadding(th, tv, th, tv)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        val value =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, textSz)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
            }
        top.addView(lbl, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        top.addView(
            tag,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        top.addView(
            value,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, if (dense && diskCol) 2f else 4f)
            },
        )
        val bar = MetricProgressBar(context)
        box.addView(top, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        box.addView(
            bar,
            LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, barHeightDp)).apply {
                topMargin = OndeeTheme.dp(context, 3f)
            },
        )
        return BarRow(box, lbl, tag, value, bar)
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        val pillAccent = OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.SEMANTIC_RAM)
        metaView.visibility = if (widget.meta.isEmpty()) GONE else VISIBLE
        if (widget.meta.isNotEmpty()) {
            if (metaView.text.toString() != widget.meta) metaView.text = widget.meta
            if (lastMetaPillColor != pillAccent) {
                lastMetaPillColor = pillAccent
                metaView.background = OndeeTheme.tintedPillDrawable(context, pillAccent)
                metaView.setTextColor(pillAccent)
            }
        }

        val memBars = widget.bars.filter { it.group != "disk" }
        val diskBars = widget.bars.filter { it.group == "disk" }
        bindBarList(memRows, memBars, OndeeTheme.SEMANTIC_RAM)
        diskRowContainer.visibility = if (diskBars.isEmpty()) GONE else VISIBLE
        bindBarList(diskCols, diskBars, OndeeTheme.SEMANTIC_DISK)
    }

    private fun bindBarList(rows: List<BarRow>, bars: List<CapacityBar>, fallbackColor: Int) {
        for (i in rows.indices) {
            val row = rows[i]
            val data = bars.getOrNull(i)
            if (data == null) {
                row.container.visibility = GONE
                continue
            }
            row.container.visibility = VISIBLE
            if (row.label.text.toString() != data.label) row.label.text = data.label
            row.tag.visibility = if (data.tag.isEmpty()) GONE else VISIBLE
            if (data.tag.isNotEmpty() && row.tag.text.toString() != data.tag) {
                row.tag.text = data.tag
            }
            if (row.value.text.toString() != data.value) row.value.text = data.value
            val valColor =
                when (data.level) {
                    MetricLevel.CRIT -> OndeeTheme.LEVEL_CRIT
                    MetricLevel.WARN -> OndeeTheme.LEVEL_WARN
                    MetricLevel.OK -> OndeeTheme.TEXT_PRIMARY
                }
            if (row.value.currentTextColor != valColor) row.value.setTextColor(valColor)
            val fillColor =
                if (data.level == MetricLevel.OK) {
                    OndeeTheme.parseColorOrDefault(data.color, fallbackColor)
                } else {
                    OndeeTheme.levelColor(data.level)
                }
            row.bar.setProgress(data.progress, fillColor)
        }
    }
}

/** Native 'stat_pair' primitive card (e.g. NET live upload/download with optional Ping sub). */
class StatPairCardView(
    context: Context,
    compact: Boolean,
    private val narrow: Boolean = false,
    private val short: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val subView: TextView
    private val aLabelView: TextView
    private val aValueView: TextView
    private val bLabelView: TextView
    private val bValueView: TextView
    private var lastAValue = ""
    private var lastBValue = ""

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val padH = OndeeTheme.dp(context, if (narrow) 8f else if (compact) 11f else 14f)
        val padV = OndeeTheme.dp(context, if (narrow) 6f else if (compact) 8f else 11f)
        setPadding(padH, padV, padH, padV)

        val header =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 10.5f else if (compact) 12f else 13.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
            }
        subView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 9.5f else if (compact) 11f else 12.5f,
                )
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
                leftMargin = OndeeTheme.dp(context, if (narrow) 4f else 6f)
            },
        )
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val pairContainer =
            LinearLayout(context).apply {
                orientation = if (short) HORIZONTAL else VERTICAL
                gravity = Gravity.CENTER_VERTICAL
            }

        val rowA = buildStatRow(context, compact, OndeeTheme.ACCENT_SKY)
        aLabelView = rowA.first
        aValueView = rowA.second
        val rowB = buildStatRow(context, compact, OndeeTheme.ACCENT_RAIN)
        bLabelView = rowB.first
        bValueView = rowB.second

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
            aLabelView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            bLabelView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            aValueView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
            bValueView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
            pairContainer.addView(rowA.third, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            pairContainer.addView(
                rowB.third,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 6f)
                },
            )
            addView(labelView, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            addView(
                pairContainer,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 8f)
                },
            )
        } else {
            pairContainer.addView(
                rowA.third,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    bottomMargin =
                        OndeeTheme.dp(context, if (narrow) 3f else if (compact) 4f else 6f)
                },
            )
            pairContainer.addView(
                rowB.third,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
            addView(pairContainer, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        }
    }

    private fun buildStatRow(
        context: Context,
        compact: Boolean,
        arrowColor: Int,
    ): Triple<TextView, TextView, LinearLayout> {
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                if (!short) {
                    background = OndeeTheme.subTileDrawable(context, radiusDp = 9f)
                    val ph = OndeeTheme.dp(context, if (narrow) 6f else 9f)
                    val pv = OndeeTheme.dp(context, if (narrow) 5f else 6.5f)
                    setPadding(ph, pv, ph, pv)
                }
            }
        val tag =
            TextView(context).apply {
                setTextColor(arrowColor)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 11f else if (compact) 11.5f else 13.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                minWidth = OndeeTheme.dp(context, if (narrow) 18f else 24f)
            }
        val value =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 14f else if (compact) 16.5f else 19f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        row.addView(tag, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        row.addView(
            value,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, if (narrow) 3f else 4f)
            },
        )
        return Triple(tag, value, row)
    }

    private fun formatUnitSpan(raw: String): CharSequence {
        val sp = raw.indexOf(' ')
        if (sp <= 0 || sp >= raw.length - 1) return raw
        return SpannableString(raw).apply {
            setSpan(RelativeSizeSpan(0.58f), sp, raw.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            setSpan(
                ForegroundColorSpan(OndeeTheme.TEXT_SECONDARY),
                sp,
                raw.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
        }
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        if (subView.text.toString() != widget.sub) subView.text = widget.sub
        subView.visibility = if (widget.sub.isEmpty()) GONE else VISIBLE
        if (aLabelView.text.toString() != widget.aLabel) aLabelView.text = widget.aLabel
        if (lastAValue != widget.aValue) {
            lastAValue = widget.aValue
            aValueView.text = formatUnitSpan(widget.aValue)
        }
        if (bLabelView.text.toString() != widget.bLabel) bLabelView.text = widget.bLabel
        if (lastBValue != widget.bValue) {
            lastBValue = widget.bValue
            bValueView.text = formatUnitSpan(widget.bValue)
        }
        val aColor = OndeeTheme.parseColorOrDefault(widget.color, OndeeTheme.SEMANTIC_NET_UP)
        if (aLabelView.currentTextColor != aColor) {
            aLabelView.setTextColor(aColor)
        }
        val bColor = OndeeTheme.parseColorOrDefault(widget.colorB, OndeeTheme.SEMANTIC_NET_DOWN)
        if (bLabelView.currentTextColor != bColor) {
            bLabelView.setTextColor(bColor)
        }
    }
}

/** Native 'text' primitive card (pushed alerts, notes, weather, quotas). */
class TextCardView(
    context: Context,
    compact: Boolean,
    short: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val dotView: View
    private val labelView: TextView
    private val bodyView: TextView

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val padH = OndeeTheme.dp(context, if (compact) 11f else 14f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 8f else 11f)
        setPadding(padH, padV, padH, padV)

        val header =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        dotView =
            View(context).apply {
                background = OndeeTheme.circleDrawable(OndeeTheme.LEVEL_OK)
            }
        val dotSize = OndeeTheme.dp(context, if (short) 6f else 7f)
        header.addView(
            dotView,
            LayoutParams(dotSize, dotSize).apply {
                rightMargin = OndeeTheme.dp(context, 6f)
            },
        )
        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (short) 10.5f else if (compact) 12f else 13.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        header.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        bodyView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (short) 12.5f else if (compact) 15f else 17f,
                )
                maxLines = if (short) 2 else 3
                ellipsize = TextUtils.TruncateAt.END
                gravity = Gravity.CENTER_VERTICAL
            }
        addView(
            bodyView,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, if (short) 2f else 4f)
            },
        )
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        if (bodyView.text.toString() != widget.body) bodyView.text = widget.body
        dotView.background = OndeeTheme.circleDrawable(OndeeTheme.levelColor(widget.level))
    }
}

/** Native 'action_grid' primitive card for pushed action widgets inside metric/pushed pages. */
class ActionGridCardView(
    context: Context,
    private val compact: Boolean,
    private val onActionClick: (LayoutAction) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val buttonsRow: LinearLayout

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 12f)
        val padV = OndeeTheme.dp(context, if (compact) 8f else 10f)
        setPadding(padH, padV, padH, padV)

        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 12f else 13f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        addView(labelView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        buttonsRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        addView(
            buttonsRow,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        buttonsRow.removeAllViews()
        val items = widget.items.take(4)
        for ((idx, item) in items.withIndex()) {
            val btn =
                TextView(context).apply {
                    text = item.label
                    setTextColor(OndeeTheme.TEXT_PRIMARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 12.5f else 14f)
                    gravity = Gravity.CENTER
                    maxLines = 2
                    ellipsize = TextUtils.TruncateAt.END
                    background =
                        OndeeTheme.roundedCardDrawable(
                            context = context,
                            fillColor = OndeeTheme.SURFACE_ELEVATED,
                            strokeColor =
                                OndeeTheme.parseColorOrDefault(
                                    item.color,
                                    OndeeTheme.BORDER_ACTIVE,
                                ),
                            radiusDp = 7f,
                        )
                    val p = OndeeTheme.dp(context, 6f)
                    setPadding(p, p, p, p)
                    setOnClickListener { onActionClick(item) }
                }
            val lp =
                LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                    if (idx > 0) leftMargin = OndeeTheme.dp(context, 6f)
                }
            buttonsRow.addView(btn, lp)
        }
    }
}

/** Template-aware ViewGroup for metric/sparkline/pushed widgets with in-place diff updates. */
class MetricsPageView(
    context: Context,
    private val onActionClick: (LayoutAction) -> Unit,
) : ViewGroup(context) {
    private var cols = 2
    private var rows = 2
    private var compact = true
    private var isPortrait = false
    private var template: MonitorTemplate? = null
    private var gapPx = OndeeTheme.dp(context, 8f)
    private var padPx = OndeeTheme.dp(context, 8f)
    private var lastSignature: List<Triple<String, WidgetKind, Boolean>> = emptyList()

    private val emptyHint =
        TextView(context).apply {
            setTextColor(OndeeTheme.TEXT_SECONDARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            gravity = Gravity.CENTER
        }

    fun update(
        widgets: List<Widget>,
        cols: Int,
        rows: Int,
        compact: Boolean,
        emptyText: String,
        template: MonitorTemplate? = null,
        isPortrait: Boolean = false,
    ) {
        val layoutChanged =
            this.cols != cols ||
                this.rows != rows ||
                this.compact != compact ||
                this.template != template ||
                this.isPortrait != isPortrait
        this.cols = cols.coerceAtLeast(1)
        this.rows = rows.coerceAtLeast(1)
        this.compact = compact
        this.template = template
        this.isPortrait = isPortrait
        val denseGap =
            template == MonitorTemplate.GRID_3X2 || template == MonitorTemplate.HERO_LEFT_3
        gapPx = OndeeTheme.dp(context, if (denseGap) 6f else if (compact) 8f else 10f)
        padPx = OndeeTheme.dp(context, if (compact) 8f else 12f)

        if (widgets.isEmpty()) {
            if (lastSignature.isNotEmpty() || childCount != 1 || getChildAt(0) !== emptyHint) {
                removeAllViews()
                lastSignature = emptyList()
                addView(emptyHint)
            }
            emptyHint.text = emptyText
            return
        }

        val signature = widgets.mapIndexed { idx, w -> Triple(w.id, w.kind, isHeroSlot(idx)) }
        if (layoutChanged || signature != lastSignature) {
            removeAllViews()
            lastSignature = signature
            for ((idx, w) in widgets.withIndex()) {
                val card = createCardView(w, isHeroSlot(idx), isDenseSlot(idx))
                (card as WidgetBindable).bind(w)
                addView(card)
            }
            requestLayout()
        } else {
            for (i in widgets.indices) {
                (getChildAt(i) as? WidgetBindable)?.bind(widgets[i])
            }
        }
    }

    private fun createCardView(w: Widget, hero: Boolean, dense: Boolean): View {
        val tight = compact || dense
        return when (w.kind) {
            WidgetKind.METRIC -> MetricCardView(context, tight)
            WidgetKind.RING -> RingCardView(context, compact, hero, dense)
            WidgetKind.SPARKLINE -> SparklineCardView(context, compact, hero, dense)
            WidgetKind.STORAGE_RAM -> StorageRamCardView(context, compact, dense)
            WidgetKind.STAT_PAIR -> StatPairCardView(context, tight)
            WidgetKind.STATS_QUAD -> StatsQuadCardView(context, tight)
            WidgetKind.HOST -> HostCardView(context, tight)
            WidgetKind.CLOCK -> ClockCardView(context, tight, narrow = false)
            WidgetKind.WEATHER -> CanvasWeatherCardView(context, tight, wide = hero || !dense)
            WidgetKind.VOLUME -> VolumeCardView(context, tight, onVolumeOp = {})
            WidgetKind.TEXT -> TextCardView(context, tight)
            WidgetKind.ACTION_GRID -> ActionGridCardView(context, tight, onActionClick)
            WidgetKind.ACTION_TILE ->
                CanvasActionTileCardView(context, tight, false, onActionClick) { _, cb -> cb(null) }
            WidgetKind.MEDIA ->
                CanvasMediaCardView(
                    context = context,
                    layout = MediaCardLayout(compact = tight, short = false),
                    onMediaOp = {},
                    onRequestArt = { _, cb -> cb(null) },
                )
            WidgetKind.POMODORO ->
                CanvasPomodoroCardView(context, tight, dense, onStateToggled = {})
            WidgetKind.NOTE -> CanvasNoteCardView(context, tight, short = false)
            WidgetKind.PHOTO -> CanvasPhotoCardView(context, tight) { _, cb -> cb(null) }
            WidgetKind.NOTIFICATION_CENTER -> CanvasNotificationCardView(context, tight, {}, {})
            WidgetKind.EMPTY -> EmptySlotView(context, compact)
        }
    }

    private fun isHeroSlot(index: Int): Boolean =
        when (template) {
            MonitorTemplate.HERO_LEFT_2,
            MonitorTemplate.HERO_LEFT_3 -> index == 0
            MonitorTemplate.WIDE_2X1 -> true
            else -> false
        }

    private fun isDenseSlot(index: Int): Boolean =
        when (template) {
            MonitorTemplate.GRID_3X2 -> true
            MonitorTemplate.HERO_LEFT_3 -> index > 0
            else -> false
        }

    private fun effectiveGrid(): Pair<Int, Int> =
        when (template) {
            MonitorTemplate.GRID_2X2 -> if (isPortrait && compact) 1 to 4 else 2 to 2
            MonitorTemplate.GRID_3X2 -> if (isPortrait) 2 to 3 else 3 to 2
            MonitorTemplate.WIDE_2X1 -> 1 to 2
            MonitorTemplate.HERO_LEFT_2 -> if (isPortrait) 1 to 3 else 2 to 2
            MonitorTemplate.HERO_LEFT_3 -> if (isPortrait) 1 to 4 else 2 to 3
            MonitorTemplate.CANVAS,
            MonitorTemplate.BENTO_4X2,
            null -> cols to rows
        }

    private fun isHeroSplitLayout(): Boolean =
        !isPortrait &&
            (template == MonitorTemplate.HERO_LEFT_2 || template == MonitorTemplate.HERO_LEFT_3)

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w, h)
        if (childCount == 0) return
        if (childCount == 1 && getChildAt(0) === emptyHint) {
            emptyHint.measure(
                MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY),
                MeasureSpec.makeMeasureSpec(h, MeasureSpec.EXACTLY),
            )
            return
        }

        if (isHeroSplitLayout()) {
            val sideRows = if (template == MonitorTemplate.HERO_LEFT_3) 3 else 2
            val availW = (w - padPx * 2 - gapPx).coerceAtLeast(1)
            val availH = (h - padPx * 2).coerceAtLeast(1)
            val leftW =
                if (template == MonitorTemplate.HERO_LEFT_2) (availW * 54) / 100 else availW / 2
            val rightW = (availW - leftW).coerceAtLeast(1)
            val rightCellH = ((availH - gapPx * (sideRows - 1)).coerceAtLeast(1)) / sideRows

            getChildAt(0)
                .measure(
                    MeasureSpec.makeMeasureSpec(leftW, MeasureSpec.EXACTLY),
                    MeasureSpec.makeMeasureSpec(availH, MeasureSpec.EXACTLY),
                )
            val rwSpec = MeasureSpec.makeMeasureSpec(rightW, MeasureSpec.EXACTLY)
            val rhSpec = MeasureSpec.makeMeasureSpec(rightCellH, MeasureSpec.EXACTLY)
            for (i in 1 until childCount) {
                getChildAt(i).measure(rwSpec, rhSpec)
            }
            return
        }

        val (gCols, gRows) = effectiveGrid()
        val availW = (w - padPx * 2 - gapPx * (gCols - 1)).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (gRows - 1)).coerceAtLeast(1)
        val cellW = availW / gCols
        val cellH = availH / gRows
        val cwSpec = MeasureSpec.makeMeasureSpec(cellW, MeasureSpec.EXACTLY)
        val chSpec = MeasureSpec.makeMeasureSpec(cellH, MeasureSpec.EXACTLY)
        for (i in 0 until childCount) {
            getChildAt(i).measure(cwSpec, chSpec)
        }
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        val w = r - l
        val h = b - t
        if (childCount == 0) return
        if (childCount == 1 && getChildAt(0) === emptyHint) {
            emptyHint.layout(0, 0, w, h)
            return
        }

        if (isHeroSplitLayout()) {
            val sideRows = if (template == MonitorTemplate.HERO_LEFT_3) 3 else 2
            val availW = (w - padPx * 2 - gapPx).coerceAtLeast(1)
            val availH = (h - padPx * 2).coerceAtLeast(1)
            val leftW =
                if (template == MonitorTemplate.HERO_LEFT_2) (availW * 54) / 100 else availW / 2
            val rightW = (availW - leftW).coerceAtLeast(1)
            val rightCellH = ((availH - gapPx * (sideRows - 1)).coerceAtLeast(1)) / sideRows

            getChildAt(0).layout(padPx, padPx, padPx + leftW, padPx + availH)
            val rightX = padPx + leftW + gapPx
            for (i in 1 until childCount) {
                val rowIdx = (i - 1).coerceAtMost(sideRows - 1)
                val cy = padPx + rowIdx * (rightCellH + gapPx)
                getChildAt(i).layout(rightX, cy, rightX + rightW, cy + rightCellH)
            }
            return
        }

        val (gCols, gRows) = effectiveGrid()
        val availW = (w - padPx * 2 - gapPx * (gCols - 1)).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (gRows - 1)).coerceAtLeast(1)
        val cellW = availW / gCols
        val cellH = availH / gRows
        for (i in 0 until childCount) {
            val col = i % gCols
            val row = i / gCols
            val cx = padPx + col * (cellW + gapPx)
            val cy = padPx + row * (cellH + gapPx)
            getChildAt(i).layout(cx, cy, cx + cellW, cy + cellH)
        }
    }
}

/**
 * Single touch-friendly launcher button with cached 64x64 icon (or colored monogram fallback) and
 * instant hardware-accelerated press feedback.
 */
class ActionTileView(
    context: Context,
    compact: Boolean,
    dense: Boolean,
    private val action: LayoutAction,
    private val onTap: (LayoutAction) -> Unit,
    ultraCompact: Boolean = false,
) : LinearLayout(context) {
    private val iconImage: ImageView
    private val monogramView: TextView
    private val accentColor = OndeeTheme.parseColorOrNull(action.color)
    private val normalBg = OndeeTheme.glassTileDrawable(context, accentColor, pressed = false)
    private val pressedBg = OndeeTheme.glassTileDrawable(context, accentColor, pressed = true)

    init {
        orientation = VERTICAL
        gravity = Gravity.CENTER
        background = normalBg
        val pad =
            OndeeTheme.dp(
                context,
                when {
                    ultraCompact -> 2.5f
                    dense -> 4f
                    compact -> 6f
                    else -> 10f
                },
            )
        setPadding(pad, pad, pad, pad)
        isClickable = true

        val iconBoxDp =
            when {
                ultraCompact -> 20f
                dense && compact -> 28f
                dense -> 34f
                compact -> 40f
                else -> 48f
            }
        val iconBoxSize = OndeeTheme.dp(context, iconBoxDp)
        val iconFrame = FrameLayout(context)

        monogramView =
            TextView(context).apply {
                text = formatMonogram(action.label)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        ultraCompact -> 9.5f
                        dense -> 12.5f
                        compact -> 15f
                        else -> 17f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                gravity = Gravity.CENTER
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor =
                            OndeeTheme.blendColor(
                                OndeeTheme.SURFACE_ELEVATED,
                                accentColor ?: OndeeTheme.ACCENT_SKY,
                                0.30f,
                            ),
                        strokeColor =
                            OndeeTheme.blendColor(
                                OndeeTheme.BORDER,
                                accentColor ?: OndeeTheme.ACCENT_SKY,
                                0.38f,
                            ),
                        radiusDp = if (dense) 8f else 10f,
                        strokeWidthDp = 1f,
                    )
            }
        iconImage =
            ImageView(context).apply {
                scaleType = ImageView.ScaleType.FIT_CENTER
                visibility = GONE
            }
        if (action.icon.startsWith("sys:")) {
            val tint = accentColor ?: OndeeTheme.ACCENT_MOON
            val iconPad = OndeeTheme.dp(context, if (ultraCompact) 3f else if (dense) 5f else 8f)
            iconImage.setPadding(iconPad, iconPad, iconPad, iconPad)
            iconImage.background =
                OndeeTheme.iconWellDrawable(context, tint, radiusDp = if (dense) 8f else 10f)
            iconImage.setImageDrawable(SystemIconDrawable(action.icon, tint))
            iconImage.visibility = VISIBLE
            monogramView.visibility = GONE
        }
        iconFrame.addView(monogramView, FrameLayout.LayoutParams(iconBoxSize, iconBoxSize))
        iconFrame.addView(iconImage, FrameLayout.LayoutParams(iconBoxSize, iconBoxSize))
        addView(iconFrame, LayoutParams(iconBoxSize, iconBoxSize))

        val labelView =
            TextView(context).apply {
                text = action.label
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        ultraCompact -> 9.5f
                        dense -> 10.5f
                        compact -> 12f
                        else -> 13.5f
                    },
                )
                gravity = Gravity.CENTER
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        addView(
            labelView,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin =
                    OndeeTheme.dp(
                        context,
                        when {
                            ultraCompact -> 1.5f
                            dense -> 3f
                            compact -> 5f
                            else -> 7f
                        },
                    )
            },
        )

        setOnClickListener { onTap(action) }
    }

    fun setIconBitmap(bitmap: Bitmap?) {
        if (bitmap != null) {
            iconImage.setImageBitmap(bitmap)
            iconImage.visibility = VISIBLE
            monogramView.visibility = GONE
        } else {
            iconImage.visibility = GONE
            monogramView.visibility = VISIBLE
        }
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                background = pressedBg
                scaleX = 0.96f
                scaleY = 0.96f
            }
            MotionEvent.ACTION_UP,
            MotionEvent.ACTION_CANCEL -> {
                background = normalBg
                scaleX = 1f
                scaleY = 1f
            }
        }
        return super.onTouchEvent(event)
    }
}

/** Uniform fixed-grid ViewGroup for launcher pages (4x2 on LX04, 5x2 medium, 6x3 tablet). */
class LauncherPageView(
    context: Context,
    private val onTapAction: (LayoutAction) -> Unit,
    private val onRequestIcon: (String, (Bitmap?) -> Unit) -> Unit,
) : ViewGroup(context) {
    private var cols = 4
    private var rows = 2
    private var gapPx = OndeeTheme.dp(context, 8f)
    private var padPx = OndeeTheme.dp(context, 8f)
    private var lastActions: List<LayoutAction> = emptyList()
    private var lastGridKey: Triple<Int, Int, Boolean>? = null

    fun update(actions: List<LayoutAction>, cols: Int, rows: Int, compact: Boolean) {
        val gridKey = Triple(cols, rows, compact)
        if (actions == lastActions && gridKey == lastGridKey) return
        lastActions = actions
        lastGridKey = gridKey
        this.cols = cols.coerceAtLeast(1)
        this.rows = rows.coerceAtLeast(1)
        val dense = this.rows >= 3 || this.cols >= 5
        gapPx = OndeeTheme.dp(context, if (dense) 6f else if (compact) 8f else 10f)
        padPx = OndeeTheme.dp(context, if (compact) 8f else 12f)

        removeAllViews()
        for (action in actions) {
            val tile = ActionTileView(context, compact, dense, action, onTapAction)
            if (action.icon.isNotEmpty() && !action.icon.startsWith("sys:")) {
                val expectedIcon = action.icon
                onRequestIcon(expectedIcon) { bmp ->
                    if (action.icon == expectedIcon) {
                        tile.setIconBitmap(bmp)
                    }
                }
            }
            addView(tile)
        }
        requestLayout()
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w, h)
        if (childCount == 0) return
        val availW = (w - padPx * 2 - gapPx * (cols - 1)).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (rows - 1)).coerceAtLeast(1)
        val cellW = availW / cols
        val cellH = availH / rows
        val cwSpec = MeasureSpec.makeMeasureSpec(cellW, MeasureSpec.EXACTLY)
        val chSpec = MeasureSpec.makeMeasureSpec(cellH, MeasureSpec.EXACTLY)
        for (i in 0 until childCount) {
            getChildAt(i).measure(cwSpec, chSpec)
        }
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        if (childCount == 0) return
        val w = r - l
        val h = b - t
        val availW = (w - padPx * 2 - gapPx * (cols - 1)).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (rows - 1)).coerceAtLeast(1)
        val cellW = availW / cols
        val cellH = availH / rows
        for (i in 0 until childCount) {
            val col = i % cols
            val row = i / cols
            val cx = padPx + col * (cellW + gapPx)
            val cy = padPx + row * (cellH + gapPx)
            getChildAt(i).layout(cx, cy, cx + cellW, cy + cellH)
        }
    }
}
