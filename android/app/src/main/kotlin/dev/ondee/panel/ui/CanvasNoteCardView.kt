package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Paint
import android.graphics.Typeface
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.text.style.StrikethroughSpan
import android.util.TypedValue
import android.view.Gravity
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.protocol.Widget

/**
 * Static Quick Note / Reminder card supporting left/center alignment, sm/md/lg font sizes, and
 * lightweight read-only rendering of "- [ ]" / "- [x]" checklist lines.
 */
class CanvasNoteCardView(
    context: Context,
    private val compact: Boolean,
    private val short: Boolean,
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val bodyView: TextView
    private var lastKey: String = ""

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 14f)
        val padV = OndeeTheme.dp(context, if (short) 6f else if (compact) 8f else 11f)
        setPadding(padH, padV, padH, padV)

        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11f else 12.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        bodyView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setLineSpacing(OndeeTheme.dpF(context, 2f), 1.05f)
                ellipsize = TextUtils.TruncateAt.END
                maxLines = if (short) 2 else 8
            }

        addView(titleView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        addView(
            bodyView,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, if (short) 2f else 4f)
            },
        )
    }

    override fun bind(widget: Widget) {
        val key =
            "${widget.label}|${widget.body}|${widget.align}|${widget.fontSize}|${widget.color}"
        if (key == lastKey) return
        lastKey = key

        val accent = OndeeTheme.parseColorOrNull(widget.color)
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
                "sm" -> if (compact) 11.5f else 13f
                "lg" -> if (short) 15f else if (compact) 17.5f else 20f
                else -> if (short) 12.5f else if (compact) 14f else 16f
            }
        bodyView.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp)
        bodyView.gravity = hGrav or Gravity.CENTER_VERTICAL
        bodyView.paintFlags = bodyView.paintFlags and Paint.STRIKE_THRU_TEXT_FLAG.inv()
        bodyView.text = formatNoteBody(widget.body)
    }

    private fun formatNoteBody(raw: String): CharSequence {
        val trimmedAll = raw.trim()
        if (trimmedAll.isEmpty()) return "—"
        val lines = trimmedAll.split('\n')
        val sb = SpannableStringBuilder()
        for ((idx, line) in lines.withIndex()) {
            if (idx > 0) sb.append('\n')
            val t = line.trim()
            val start = sb.length
            when {
                t.startsWith("- [x] ") || t.startsWith("- [X] ") -> {
                    sb.append("☑ ").append(t.substring(6))
                    sb.setSpan(
                        ForegroundColorSpan(OndeeTheme.TEXT_DIM),
                        start,
                        sb.length,
                        Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
                    )
                    sb.setSpan(
                        StrikethroughSpan(),
                        start + 2,
                        sb.length,
                        Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
                    )
                }
                t.startsWith("- [ ] ") -> {
                    sb.append("☐ ").append(t.substring(6))
                }
                else -> sb.append(line)
            }
        }
        return sb
    }
}
