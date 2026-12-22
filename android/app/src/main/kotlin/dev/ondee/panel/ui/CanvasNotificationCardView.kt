package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.NotificationItem
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.service.ScreenWakeHelper

/**
 * Reverse-chronological Notification Center card with lightweight vertical scrolling (zero conflict
 * with HorizontalPagerView), tap-row-to-mark-read, long-press-to-delete, and a header Clear pill.
 */
class CanvasNotificationCardView(
    context: Context,
    private val compact: Boolean,
    private val onMarkRead: (String) -> Unit,
    private val onClear: (String?) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val unreadBadge: TextView
    private val clearBtn: TextView
    private val listContainer: LinearLayout
    private val emptyView: TextView
    private var lastItems: List<NotificationItem> = emptyList()
    private var lastUnread: Int = -1
    private var lastTitle: String = ""

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 9f else 12f)
        val padV = OndeeTheme.dp(context, if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        val header =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11f else 12.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        unreadBadge =
            TextView(context).apply {
                setTextColor(OndeeTheme.ACCENT_SKY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 9.5f else 10.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                val bh = OndeeTheme.dp(context, 5.5f)
                val bv = OndeeTheme.dp(context, 1f)
                setPadding(bh, bv, bh, bv)
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor =
                            OndeeTheme.blendColor(
                                OndeeTheme.SURFACE_ELEVATED,
                                OndeeTheme.ACCENT_SKY,
                                0.22f,
                            ),
                        strokeColor =
                            OndeeTheme.blendColor(OndeeTheme.BORDER, OndeeTheme.ACCENT_SKY, 0.45f),
                        radiusDp = 8f,
                        strokeWidthDp = 0.8f,
                    )
                visibility = GONE
            }
        clearBtn =
            TextView(context).apply {
                text = context.getString(R.string.notify_clear)
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10f else 11f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                val ch = OndeeTheme.dp(context, 7f)
                val cv = OndeeTheme.dp(context, 2f)
                setPadding(ch, cv, ch, cv)
                background =
                    OndeeTheme.glassTileDrawable(context, null, pressed = false, radiusDp = 7f)
                isClickable = true
                setOnClickListener {
                    ScreenWakeHelper.triggerHapticTick(context)
                    onClear(null)
                }
            }
        header.addView(titleView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        header.addView(
            unreadBadge,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                rightMargin = OndeeTheme.dp(context, 6f)
            },
        )
        header.addView(clearBtn, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        listContainer =
            LinearLayout(context).apply {
                orientation = VERTICAL
            }
        val scroll =
            ScrollView(context).apply {
                isVerticalScrollBarEnabled = false
                overScrollMode = OVER_SCROLL_NEVER
                addView(
                    listContainer,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
                )
            }
        addView(
            scroll,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 5f)
            },
        )

        emptyView =
            TextView(context).apply {
                text = context.getString(R.string.notify_empty)
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11.5f else 13f)
                gravity = Gravity.CENTER
                visibility = GONE
            }
        addView(emptyView, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
    }

    override fun bind(widget: Widget) {
        val title = widget.label.ifEmpty { context.getString(R.string.notify_title) }
        val items = widget.notifications
        val unread = widget.unreadCount
        if (title == lastTitle && items == lastItems && unread == lastUnread) return
        lastTitle = title
        lastItems = items
        lastUnread = unread

        titleView.text = title
        if (unread > 0) {
            unreadBadge.text = unread.toString()
            unreadBadge.visibility = VISIBLE
        } else {
            unreadBadge.visibility = GONE
        }
        clearBtn.visibility = if (items.isEmpty()) GONE else VISIBLE

        listContainer.removeAllViews()
        if (items.isEmpty()) {
            (listContainer.parent as? View)?.visibility = GONE
            emptyView.visibility = VISIBLE
            return
        }
        (listContainer.parent as? View)?.visibility = VISIBLE
        emptyView.visibility = GONE

        val nowSec = System.currentTimeMillis() / 1000L
        val rowGap = OndeeTheme.dp(context, 4f)
        for ((idx, item) in items.withIndex()) {
            val row = buildItemRow(item, nowSec)
            listContainer.addView(
                row,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (idx > 0) topMargin = rowGap
                },
            )
        }
    }

    private fun buildItemRow(item: NotificationItem, nowSec: Long): LinearLayout {
        val levelColor =
            when (item.level) {
                "crit" -> OndeeTheme.LEVEL_CRIT
                "warn" -> OndeeTheme.LEVEL_WARN
                else -> OndeeTheme.ACCENT_SKY
            }
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                alpha = if (item.read) 0.52f else 1f
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = OndeeTheme.SURFACE_ELEVATED,
                        strokeColor =
                            if (item.read) OndeeTheme.BORDER
                            else OndeeTheme.blendColor(OndeeTheme.BORDER, levelColor, 0.35f),
                        radiusDp = 7f,
                        strokeWidthDp = 0.8f,
                    )
                val rh = OndeeTheme.dp(context, 7f)
                val rv = OndeeTheme.dp(context, 5f)
                setPadding(rh, rv, rh, rv)
                isClickable = true
                setOnClickListener {
                    if (!item.read) {
                        ScreenWakeHelper.triggerHapticTick(context)
                        onMarkRead(item.id)
                    }
                }
                setOnLongClickListener {
                    ScreenWakeHelper.triggerHapticTick(context)
                    onClear(item.id)
                    true
                }
            }

        val dot =
            View(context).apply {
                background =
                    OndeeTheme.circleDrawable(if (item.read) OndeeTheme.TEXT_DIM else levelColor)
            }
        val dotPx = OndeeTheme.dp(context, 6f)
        row.addView(
            dot,
            LayoutParams(dotPx, dotPx).apply {
                rightMargin = OndeeTheme.dp(context, 6f)
            },
        )

        val textCol = LinearLayout(context).apply { orientation = VERTICAL }
        val topLine =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val titleTv =
            TextView(context).apply {
                text = item.title
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11.5f else 13f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        val metaParts = ArrayList<String>(2)
        if (item.source.isNotEmpty()) metaParts.add(item.source)
        if (item.ts > 0L) metaParts.add(formatRelative(nowSec - item.ts))
        val metaTv =
            TextView(context).apply {
                text = metaParts.joinToString(" · ")
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 9.5f else 10.5f)
                fontFeatureSettings = "tnum"
                maxLines = 1
            }
        topLine.addView(titleTv, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        if (metaParts.isNotEmpty()) {
            topLine.addView(
                metaTv,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 5f)
                },
            )
        }
        textCol.addView(topLine, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        if (item.body.isNotEmpty()) {
            val bodyTv =
                TextView(context).apply {
                    text = item.body
                    setTextColor(OndeeTheme.TEXT_SECONDARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10f else 11.5f)
                    maxLines = 2
                    ellipsize = TextUtils.TruncateAt.END
                }
            textCol.addView(
                bodyTv,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 1.5f)
                },
            )
        }
        row.addView(textCol, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        return row
    }

    private fun formatRelative(diffSec: Long): String {
        val d = diffSec.coerceAtLeast(0L)
        return when {
            d < 60L -> "${d}s"
            d < 3600L -> "${d / 60L}m"
            d < 86400L -> "${d / 3600L}h"
            else -> "${d / 86400L}d"
        }
    }
}
