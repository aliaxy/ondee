package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.Widget
import kotlin.math.ceil

/**
 * Shared deterministic canvas grid math mirroring Go config.ActionGridCapacity and Web Console
 * preview.js.
 */
object CanvasGridMath {
    const val DENSITY_AUTO = "auto"
    const val DENSITY_COMFORTABLE = "comfortable"
    const val DENSITY_COMPACT = "compact"

    /**
     * Returns (cols, rows, capacity) for an action_grid card spanning (w12, h4) in 12x4 logical
     * units.
     */
    fun actionGridCapacity(
        w12: Int,
        h4: Int,
        density: String,
        gridCols: Int = 0,
        gridRows: Int = 0,
    ): Triple<Int, Int, Int> {
        val w = w12.coerceAtLeast(1)
        val h = h4.coerceAtLeast(1)
        var cols: Int
        var rows: Int
        when (density.trim().lowercase()) {
            DENSITY_COMFORTABLE -> {
                cols = (w / 3).coerceAtLeast(1)
                rows = (h / 2).coerceAtLeast(1)
            }
            DENSITY_COMPACT -> {
                cols =
                    when {
                        w >= 10 -> 5
                        w >= 8 -> 4
                        w >= 6 -> 3
                        w >= 4 -> 2
                        else -> 1
                    }
                rows = h.coerceAtMost(3)
            }
            else -> {
                cols = (w / 3).coerceAtLeast(1)
                rows =
                    when {
                        h >= 4 -> 3
                        h >= 2 -> 2
                        else -> 1
                    }
            }
        }
        if (gridCols > 0) cols = gridCols.coerceAtMost(8)
        if (gridRows > 0) rows = gridRows.coerceAtMost(6)
        return Triple(cols, rows, cols * rows)
    }

    /**
     * Groups canvas widgets into portrait reading-order rows (sorted by y, then x). Wide cards (>
     * half grid width) span a full row; consecutive half/narrow cards pair 2-up.
     */
    fun portraitRows(widgets: List<Widget>, cols: Int): List<List<Widget>> {
        val safeCols = cols.coerceAtLeast(1)
        val sorted = widgets.sortedWith(compareBy<Widget>({ it.y }, { it.x }))
        val rows = ArrayList<List<Widget>>()
        var pendingNarrow: Widget? = null

        for (w in sorted) {
            val isWide = w.w * 2 > safeCols
            if (isWide) {
                pendingNarrow?.let {
                    rows.add(listOf(it))
                    pendingNarrow = null
                }
                rows.add(listOf(w))
            } else {
                val prev = pendingNarrow
                if (prev == null) {
                    pendingNarrow = w
                } else {
                    rows.add(listOf(prev, w))
                    pendingNarrow = null
                }
            }
        }
        pendingNarrow?.let { rows.add(listOf(it)) }
        return rows
    }
}

/**
 * Scroll-free adaptive N x M action grid container supporting anything from a compact Home bar up
 * to a full-page 12x4 launcher using [CanvasGridMath.actionGridCapacity].
 */
class CanvasActionGridCardView(
    context: Context,
    private val compact: Boolean,
    private val w12: Int,
    private val h4: Int,
    private val onActionClick: (LayoutAction) -> Unit,
    private val onRequestIcon: (String, (Bitmap?) -> Unit) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private var lastItems: List<LayoutAction> = emptyList()
    private var lastGridSig: String = ""

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val pad = OndeeTheme.dp(context, if (compact) 6f else 8f)
        setPadding(pad, pad, pad, pad)
    }

    override fun bind(widget: Widget) {
        val density = widget.density.ifBlank { CanvasGridMath.DENSITY_AUTO }
        val (cols, maxRows, capacity) =
            CanvasGridMath.actionGridCapacity(
                w12,
                h4,
                density,
                widget.gridCols,
                widget.gridRows,
            )
        val items = widget.items.take(capacity)
        val gridSig = "$density:${widget.gridCols}x${widget.gridRows}"
        if (items == lastItems && gridSig == lastGridSig && childCount > 0) return
        lastItems = items
        lastGridSig = gridSig
        removeAllViews()
        if (items.isEmpty()) return

        val actualRows = ceil(items.size.toDouble() / cols).toInt().coerceIn(1, maxRows)
        val gap = OndeeTheme.dp(context, if (compact) 5f else 7f)
        val dense =
            actualRows >= 3 || (cols >= 4 && h4 <= 2) || h4 <= 1 || (w12 <= 6 && actualRows >= 2)
        val ultraCompact = h4 <= 1

        var itemIdx = 0
        for (r in 0 until actualRows) {
            val row =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                }
            for (c in 0 until cols) {
                if (itemIdx >= items.size) {
                    // Keep grid columns aligned on partial last rows.
                    row.addView(
                        android.view.View(context),
                        LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                            if (c > 0) leftMargin = gap
                        },
                    )
                    continue
                }
                val action = items[itemIdx++]
                val tile =
                    ActionTileView(
                        context = context,
                        compact = compact,
                        dense = dense,
                        action = action,
                        onTap = onActionClick,
                        ultraCompact = ultraCompact,
                    )
                if (action.icon.isNotEmpty() && !action.icon.startsWith("sys:")) {
                    val expected = action.icon
                    onRequestIcon(expected) { bmp ->
                        if (action.icon == expected) tile.setIconBitmap(bmp)
                    }
                }
                row.addView(
                    tile,
                    LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                        if (c > 0) leftMargin = gap
                    },
                )
            }
            addView(
                row,
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                    if (r > 0) topMargin = gap
                },
            )
        }
    }
}

/**
 * Single quick-action button card for WidgetKind.ACTION_TILE. Uses a compact horizontal strip on
 * wide 1-row tiles (w >= 3, h == 1), a tight vertical stack on near-square 2x1 tiles, and a
 * centered tile when taller. Always provides a crisp monogram fallback when no icon is available.
 */
class CanvasActionTileCardView(
    context: Context,
    private val compact: Boolean,
    private val short: Boolean,
    private val onActionClick: (LayoutAction) -> Unit,
    private val narrow: Boolean = false,
    private val onRequestIcon: (String, (Bitmap?) -> Unit) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private val horizontalStrip = short && !narrow
    private val compactSquare = short && narrow
    private val iconView: ImageView
    private val monogramView: TextView
    private val labelView: TextView
    private var boundAction: LayoutAction? = null
    private var lastAccent: Int? = null
    private var lastIconKey: String? = null

    init {
        orientation = if (horizontalStrip) HORIZONTAL else VERTICAL
        gravity = Gravity.CENTER
        val padH =
            OndeeTheme.dp(
                context,
                when {
                    compactSquare -> 5f
                    compact -> 8f
                    else -> 11f
                },
            )
        val padV =
            OndeeTheme.dp(
                context,
                when {
                    short -> 4f
                    compact -> 6f
                    else -> 9f
                },
            )
        setPadding(padH, padV, padH, padV)
        background = OndeeTheme.glassTileDrawable(context, null, pressed = false, radiusDp = 10f)
        isClickable = true

        val iconPx =
            OndeeTheme.dp(
                context,
                when {
                    compactSquare -> 22f
                    horizontalStrip -> 20f
                    narrow -> 30f
                    compact -> 40f
                    else -> 46f
                },
            )
        val iconFrame = FrameLayout(context)
        monogramView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short -> 10f
                        narrow -> 12f
                        compact -> 14.5f
                        else -> 16.5f
                    },
                )
                typeface =
                    android.graphics.Typeface.create(
                        "sans-serif-medium",
                        android.graphics.Typeface.BOLD,
                    )
                gravity = Gravity.CENTER
                background = makeMonogramBackground(context, null, short)
            }
        iconView =
            ImageView(context).apply {
                scaleType = ImageView.ScaleType.FIT_CENTER
                visibility = GONE
            }
        iconFrame.addView(monogramView, FrameLayout.LayoutParams(iconPx, iconPx))
        iconFrame.addView(iconView, FrameLayout.LayoutParams(iconPx, iconPx))

        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        compactSquare -> 10.5f
                        horizontalStrip -> 11.5f
                        narrow -> 11f
                        compact -> 12f
                        else -> 13.5f
                    },
                )
                typeface =
                    android.graphics.Typeface.create(
                        "sans-serif-medium",
                        android.graphics.Typeface.BOLD,
                    )
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                gravity =
                    if (horizontalStrip) Gravity.START or Gravity.CENTER_VERTICAL
                    else Gravity.CENTER
            }

        addView(iconFrame, LayoutParams(iconPx, iconPx))
        addView(
            labelView,
            LayoutParams(
                    if (horizontalStrip) LayoutParams.WRAP_CONTENT else LayoutParams.MATCH_PARENT,
                    LayoutParams.WRAP_CONTENT,
                )
                .apply {
                    when {
                        horizontalStrip -> leftMargin = OndeeTheme.dp(context, 7f)
                        compactSquare -> topMargin = OndeeTheme.dp(context, 2f)
                        else -> topMargin = OndeeTheme.dp(context, 5f)
                    }
                },
        )

        setOnClickListener { boundAction?.let(onActionClick) }
        setOnTouchListener { v, ev ->
            when (ev.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    v.background =
                        OndeeTheme.glassTileDrawable(
                            context,
                            lastAccent,
                            pressed = true,
                            radiusDp = 10f,
                        )
                    v.scaleX = 0.96f
                    v.scaleY = 0.96f
                }
                MotionEvent.ACTION_UP,
                MotionEvent.ACTION_CANCEL -> {
                    v.background =
                        OndeeTheme.glassTileDrawable(
                            context,
                            lastAccent,
                            pressed = false,
                            radiusDp = 10f,
                        )
                    v.scaleX = 1f
                    v.scaleY = 1f
                }
            }
            false
        }
    }

    override fun bind(widget: Widget) {
        val action = widget.items.firstOrNull()
        boundAction = action
        val accent =
            OndeeTheme.parseColorOrNull(widget.color)
                ?: action?.let { OndeeTheme.parseColorOrNull(it.color) }
        val accentChanged = accent != lastAccent
        if (accentChanged) {
            lastAccent = accent
            background =
                OndeeTheme.glassTileDrawable(context, accent, pressed = false, radiusDp = 10f)
            monogramView.background = makeMonogramBackground(context, accent, short)
        }
        val title = widget.label.ifBlank { action?.label.orEmpty() }.ifBlank { "—" }
        if (labelView.text.toString() != title) labelView.text = title
        val monogram = formatMonogram(title)
        if (monogramView.text.toString() != monogram) monogramView.text = monogram

        val iconKey = action?.icon.orEmpty()
        if (iconKey == lastIconKey && !(accentChanged && iconKey.startsWith("sys:"))) return
        lastIconKey = iconKey
        when {
            iconKey.startsWith("sys:") -> {
                val tint = accent ?: OndeeTheme.ACCENT_MOON
                val pad = OndeeTheme.dp(context, if (short) 4f else 8f)
                iconView.setPadding(pad, pad, pad, pad)
                iconView.background =
                    OndeeTheme.iconWellDrawable(context, tint, radiusDp = if (short) 8f else 11f)
                iconView.setImageDrawable(SystemIconDrawable(iconKey.removePrefix("sys:"), tint))
                iconView.visibility = VISIBLE
                monogramView.visibility = GONE
            }
            iconKey.isNotEmpty() -> {
                iconView.background = null
                iconView.setPadding(0, 0, 0, 0)
                iconView.setImageDrawable(null)
                iconView.visibility = GONE
                monogramView.visibility = VISIBLE
                onRequestIcon(iconKey) { bmp ->
                    if (lastIconKey == iconKey && bmp != null) {
                        iconView.setImageBitmap(bmp)
                        iconView.visibility = VISIBLE
                        monogramView.visibility = GONE
                    }
                }
            }
            else -> {
                iconView.background = null
                iconView.setImageDrawable(null)
                iconView.visibility = GONE
                monogramView.visibility = VISIBLE
            }
        }
    }

    private fun makeMonogramBackground(
        context: Context,
        accent: Int?,
        isShort: Boolean,
    ) =
        OndeeTheme.roundedCardDrawable(
            context = context,
            fillColor =
                OndeeTheme.blendColor(
                    OndeeTheme.SURFACE_ELEVATED,
                    accent ?: OndeeTheme.ACCENT_SKY,
                    0.30f,
                ),
            strokeColor =
                OndeeTheme.blendColor(
                    OndeeTheme.BORDER,
                    accent ?: OndeeTheme.ACCENT_SKY,
                    0.38f,
                ),
            radiusDp = if (isShort) 6f else 9f,
            strokeWidthDp = 1f,
        )
}

internal fun formatMonogram(label: String): String {
    val trimmed = label.trim()
    if (trimmed.isEmpty()) return "?"
    val first = trimmed[0]
    return if (first.code > 0x7F) first.toString() else trimmed.take(2).uppercase()
}
