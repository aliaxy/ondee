package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Paint
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import dev.ondee.panel.protocol.Widget

/**
 * Interactive Quick Note / Checklist card supporting left/center alignment, sm/md/lg font sizes,
 * and tap-to-toggle markdown checklists ("- [ ]" / "- [x]") synced back to the host server.
 */
class CanvasNoteCardView(
    context: Context,
    private val compact: Boolean,
    private val short: Boolean,
    private val onToggleLine: (String, Int) -> Unit = { _, _ -> },
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val accentDash: View
    private val plainBodyView: TextView
    private val checklistScroll: ScrollView
    private val checklistCol: LinearLayout
    private var cardId: String = ""
    private var lastKey: String = ""
    private var accentColor: Int = OndeeTheme.SEMANTIC_CPU

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        plainBodyView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setLineSpacing(OndeeTheme.dpF(context, 2f), 1.05f)
                ellipsize = TextUtils.TruncateAt.END
                maxLines = if (short) 2 else 8
            }
        checklistCol = LinearLayout(context).apply { orientation = VERTICAL }
        checklistScroll =
            ScrollView(context).apply {
                isVerticalScrollBarEnabled = false
                visibility = GONE
                addView(
                    checklistCol,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
                )
            }

        accentDash =
            View(context).apply {
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = OndeeTheme.ACCENT_MOON,
                        strokeColor = OndeeTheme.ACCENT_MOON,
                        radiusDp = 999f,
                        strokeWidthDp = 0f,
                    )
                alpha = 0.78f
                visibility = GONE
            }
        addView(titleView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        addView(
            accentDash,
            LayoutParams(OndeeTheme.dp(context, 24f), OndeeTheme.dp(context, 2.5f)).apply {
                gravity = Gravity.CENTER_HORIZONTAL
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )
        addView(
            plainBodyView,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, if (short) 2f else 4f)
            },
        )
        addView(
            checklistScroll,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, if (short) 2f else 4f)
            },
        )
    }

    override fun bind(widget: Widget) {
        cardId = widget.id
        val key =
            "${widget.id}|${widget.label}|${widget.body}|${widget.align}|${widget.fontSize}|${widget.color}"
        if (key == lastKey) return
        lastKey = key

        val accent = OndeeTheme.parseColorOrNull(widget.color)
        accentColor = accent ?: OndeeTheme.SEMANTIC_CPU
        val center = widget.align == "center"
        val hGrav = if (center) Gravity.CENTER_HORIZONTAL else Gravity.START

        if (widget.label.isNotEmpty()) {
            titleView.text = widget.label
            titleView.setTextColor(accent ?: OndeeTheme.TEXT_SECONDARY)
            titleView.gravity = hGrav
            titleView.visibility = VISIBLE
        } else {
            titleView.visibility = GONE
        }

        val sp =
            when (widget.fontSize) {
                "sm" -> if (compact) 11f else 12.5f
                "lg" -> if (short) 14f else if (compact) 16.5f else 19f
                else -> if (short) 12f else if (compact) 13f else 15f
            }
        val lines = widget.body.split('\n')
        val hasChecklist = lines.any { parseChecklistLine(it) != null }
        accentDash.visibility =
            if (!hasChecklist && center && widget.label.isEmpty() && !short) VISIBLE else GONE
        if (!hasChecklist) {
            checklistScroll.visibility = GONE
            plainBodyView.visibility = VISIBLE
            plainBodyView.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp)
            plainBodyView.gravity = hGrav or Gravity.CENTER_VERTICAL
            plainBodyView.text = widget.body.trim().ifEmpty { "—" }
            return
        }

        plainBodyView.visibility = GONE
        checklistScroll.visibility = VISIBLE
        renderChecklist(lines, sp)
    }

    private fun renderChecklist(lines: List<String>, sp: Float) {
        checklistCol.removeAllViews()
        val gap = OndeeTheme.dp(context, if (short) 2f else 4f)
        for ((idx, rawLine) in lines.withIndex()) {
            if (rawLine.isBlank()) continue
            val parsed = parseChecklistLine(rawLine)
            if (parsed == null) {
                val tv =
                    TextView(context).apply {
                        text = rawLine.trim()
                        setTextColor(OndeeTheme.TEXT_SECONDARY)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, sp * 0.9f)
                        maxLines = 2
                        ellipsize = TextUtils.TruncateAt.END
                    }
                checklistCol.addView(
                    tv,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                        if (checklistCol.childCount > 0) topMargin = gap
                    },
                )
            } else {
                val row = buildChecklistRow(idx, parsed.first, parsed.second, sp)
                checklistCol.addView(
                    row,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                        if (checklistCol.childCount > 0) topMargin = gap
                    },
                )
            }
        }
    }

    private fun buildChecklistRow(
        lineIndex: Int,
        initialChecked: Boolean,
        textBody: String,
        sp: Float,
    ): LinearLayout {
        var checked = initialChecked
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                background = OndeeTheme.subTileDrawable(context, radiusDp = 8f)
                val ph = OndeeTheme.dp(context, 7f)
                val pv = OndeeTheme.dp(context, if (short) 3f else 4.5f)
                setPadding(ph, pv, ph, pv)
                isClickable = true
            }
        val boxSz = OndeeTheme.dp(context, 15f)
        val box =
            TextView(context).apply {
                gravity = Gravity.CENTER
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 9.5f)
                typeface = Typeface.DEFAULT_BOLD
            }
        val tv =
            TextView(context).apply {
                text = textBody
                setTextSize(TypedValue.COMPLEX_UNIT_SP, sp * 0.92f)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        fun applyCheckVisual() {
            if (checked) {
                box.text = "✓"
                box.setTextColor(0xFF0B0E14.toInt())
                box.background =
                    OndeeTheme.roundedCardDrawable(
                        context,
                        fillColor = accentColor,
                        strokeColor = accentColor,
                        radiusDp = 4f,
                        strokeWidthDp = 0f,
                    )
                tv.setTextColor(OndeeTheme.TEXT_DIM)
                tv.paintFlags = tv.paintFlags or Paint.STRIKE_THRU_TEXT_FLAG
            } else {
                box.text = ""
                box.background =
                    OndeeTheme.roundedCardDrawable(
                        context,
                        fillColor = OndeeTheme.SURFACE,
                        strokeColor = OndeeTheme.BORDER_ACTIVE,
                        radiusDp = 4f,
                        strokeWidthDp = 1.2f,
                    )
                tv.setTextColor(OndeeTheme.TEXT_PRIMARY)
                tv.paintFlags = tv.paintFlags and Paint.STRIKE_THRU_TEXT_FLAG.inv()
            }
        }
        applyCheckVisual()
        row.addView(box, LayoutParams(boxSz, boxSz))
        row.addView(
            tv,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 7f)
            },
        )
        row.setOnClickListener {
            checked = !checked
            applyCheckVisual()
            if (cardId.isNotEmpty()) {
                onToggleLine(cardId, lineIndex)
            }
        }
        return row
    }

    private fun parseChecklistLine(raw: String): Pair<Boolean, String>? {
        val t = raw.trimStart()
        if (t.length < 5) return null
        val bullet = t[0]
        if ((bullet != '-' && bullet != '*') || t[1] != ' ' || t[2] != '[' || t[4] != ']') {
            return null
        }
        val body = t.substring(5).trim()
        return when (t[3]) {
            ' ' -> false to body
            'x',
            'X' -> true to body
            else -> null
        }
    }
}
