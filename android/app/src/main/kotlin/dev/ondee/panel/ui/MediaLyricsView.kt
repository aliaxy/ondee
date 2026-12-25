package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.protocol.LyricLine

/**
 * Pure-local binary-search LRC lyric index resolver. Returns the active lyric index for
 * [positionMs], or -1 before the first timestamped line.
 */
object LyricsSyncMath {
    fun activeLineIndex(lines: List<LyricLine>, positionMs: Long): Int {
        if (lines.isEmpty()) return -1
        var lo = 0
        var hi = lines.lastIndex
        var ans = -1
        while (lo <= hi) {
            val mid = (lo + hi) ushr 1
            if (lines[mid].timeMs <= positionMs) {
                ans = mid
                lo = mid + 1
            } else {
                hi = mid - 1
            }
        }
        return ans
    }
}

/**
 * Discrete synced lyrics pane displaying 3 (compact/medium) or 5 (wide/tall) lines around the
 * active lyric index. Redraws strictly when the active line index changes — zero continuous scroll
 * animation and zero per-frame allocations.
 */
class MediaLyricsView(
    context: Context,
    private val lineSlots: Int = 3,
    compact: Boolean = true,
    private val trayStyle: Boolean = false,
) : LinearLayout(context) {
    private val rows: List<TextView>
    private val centerSlot: Int = lineSlots / 2
    private var lines: List<LyricLine> = emptyList()
    private var lastActiveIndex: Int = Int.MIN_VALUE

    init {
        orientation = VERTICAL
        gravity = Gravity.CENTER_VERTICAL
        if (trayStyle) {
            background = OndeeTheme.subTileDrawable(context, radiusDp = 9f)
            val ph = OndeeTheme.dp(context, 9f)
            val pv = OndeeTheme.dp(context, 7f)
            setPadding(ph, pv, ph, pv)
        }
        val list = ArrayList<TextView>(lineSlots)
        for (i in 0 until lineSlots) {
            val isCenter = i == centerSlot
            val tv =
                TextView(context).apply {
                    setTextColor(if (isCenter) OndeeTheme.TEXT_PRIMARY else OndeeTheme.TEXT_DIM)
                    setTextSize(
                        TypedValue.COMPLEX_UNIT_SP,
                        when {
                            isCenter && compact -> 11.5f
                            isCenter -> 13f
                            compact -> 9.5f
                            else -> 11f
                        },
                    )
                    typeface =
                        Typeface.create(
                            if (isCenter) "sans-serif-medium" else "sans-serif",
                            if (isCenter) Typeface.BOLD else Typeface.NORMAL,
                        )
                    maxLines = 1
                    ellipsize = TextUtils.TruncateAt.END
                    gravity = if (trayStyle) Gravity.START else Gravity.CENTER_HORIZONTAL
                }
            val lp =
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (i > 0) topMargin = OndeeTheme.dp(context, if (compact) 3f else 4.5f)
                }
            addView(tv, lp)
            list.add(tv)
        }
        rows = list
    }

    fun setLines(nextLines: List<LyricLine>) {
        if (lines === nextLines) return
        lines = nextLines
        lastActiveIndex = Int.MIN_VALUE
        if (nextLines.isEmpty()) {
            visibility = GONE
        }
    }

    fun updatePosition(positionMs: Long, accentColor: Int) {
        if (lines.isEmpty()) {
            visibility = GONE
            return
        }
        val active = LyricsSyncMath.activeLineIndex(lines, positionMs).coerceAtLeast(0)
        if (active == lastActiveIndex && visibility == VISIBLE) return
        lastActiveIndex = active
        visibility = VISIBLE

        for (slot in rows.indices) {
            val idx = active + (slot - centerSlot)
            val tv = rows[slot]
            val text = if (idx in lines.indices) lines[idx].text else ""
            if (tv.text.toString() != text) {
                tv.text = text
            }
            val dist = kotlin.math.abs(slot - centerSlot)
            val color =
                when (dist) {
                    0 -> if (OndeeTheme.isLight) accentColor else OndeeTheme.TEXT_PRIMARY
                    1 -> OndeeTheme.TEXT_SECONDARY
                    else -> OndeeTheme.TEXT_DIM
                }
            tv.setTextColor(color)
        }
    }
}
