package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.drawable.GradientDrawable
import android.os.SystemClock
import android.view.View
import android.view.ViewGroup
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.LyricsPayload
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.protocol.WidgetKind
import java.util.Date
import kotlin.math.roundToInt

/** Bundled interaction callbacks for all interactive cards mounted on a [CanvasPageView]. */
interface CanvasCallbacks {
    fun onActionClick(action: LayoutAction)

    fun onVolumeOp(op: String)

    fun onRequestIcon(hash: String, cb: (Bitmap?) -> Unit)

    fun onMediaOp(op: String) = Unit

    fun onRequestMediaArt(hash: String, cb: (Bitmap?) -> Unit) = cb(null)

    val onRequestMediaLyrics: (String, (LyricsPayload?) -> Unit) -> Unit
        get() = { _, cb -> cb(null) }

    fun onRequestPhoto(id: String, cb: (Bitmap?) -> Unit) = cb(null)

    fun onMarkNotificationRead(id: String) = Unit

    fun onClearNotifications(id: String?) = Unit

    fun onToggleNoteLine(cardId: String, lineIndex: Int) = Unit

    fun onLocalTickNeedChanged() = Unit
}

/**
 * Generic multi-device 12x4 (and legacy 4x2 Bento) canvas ViewGroup laying out heterogeneous cards
 * proportionally in landscape and reflowing them in reading order (y, x) in portrait mode.
 */
class CanvasPageView(
    context: Context,
    private val callbacks: CanvasCallbacks,
) : ViewGroup(context) {
    private var cols = 12
    private var rows = 4
    private var compact = true
    private var isPortrait = false
    private var gapPx = OndeeTheme.dp(context, 7f)
    private var padPx = OndeeTheme.dp(context, 8f)
    private var widgets: List<Widget> = emptyList()
    private var portraitRows: List<List<Widget>> = emptyList()
    private var lastSignature: List<String> = emptyList()
    private var materialized = false
    private var hasPendingState = false

    fun setMaterialized(active: Boolean) {
        if (materialized == active) return
        materialized = active
        if (!active) {
            removeAllViews()
            lastSignature = emptyList()
            visibility = INVISIBLE
        } else {
            visibility = VISIBLE
            if (hasPendingState) {
                applyState(forceRebuild = true)
            }
        }
    }

    fun update(
        widgets: List<Widget>,
        cols: Int,
        rows: Int,
        compact: Boolean,
        isPortrait: Boolean,
    ) {
        val safeCols = cols.coerceAtLeast(1)
        val safeRows = rows.coerceAtLeast(1)
        val layoutChanged =
            this.cols != safeCols ||
                this.rows != safeRows ||
                this.compact != compact ||
                this.isPortrait != isPortrait
        this.cols = safeCols
        this.rows = safeRows
        this.compact = compact
        this.isPortrait = isPortrait
        this.widgets = widgets
        this.portraitRows =
            if (isPortrait) CanvasGridMath.portraitRows(widgets, safeCols) else emptyList()
        gapPx = OndeeTheme.dp(context, if (compact) 6f else 9f)
        padPx = OndeeTheme.dp(context, if (compact) 8f else 12f)
        hasPendingState = true
        if (!materialized) return
        applyState(forceRebuild = layoutChanged)
    }

    private fun applyState(forceRebuild: Boolean) {
        val ordered = if (isPortrait) portraitRows.flatten() else widgets
        val signature = ordered.map { w ->
            "${w.id}:${w.kind.wireValue}:${w.x},${w.y},${w.w},${w.h}" +
                ":${w.density}:${w.gridCols}x${w.gridRows}:${w.borderless}"
        }
        if (forceRebuild || signature != lastSignature) {
            removeAllViews()
            lastSignature = signature
            for (w in ordered) {
                val card = createCardView(w)
                (card as WidgetBindable).bind(w)
                applyOuterBorderless(card, w)
                addView(card)
            }
            requestLayout()
        } else {
            for (i in ordered.indices) {
                val child = getChildAt(i)
                (child as? WidgetBindable)?.bind(ordered[i])
                applyOuterBorderless(child, ordered[i])
            }
        }
    }

    private fun applyOuterBorderless(card: View, w: Widget) {
        if (!w.borderless) return
        if (
            card is CanvasActionTileCardView || card is CanvasMediaCardView || card is ClockCardView
        ) {
            return
        }
        val bg = card.background
        when (bg) {
            is LiquidGlassCardDrawable -> bg.setBorderless(true)
            is GradientDrawable -> bg.setStroke(0, 0)
            else ->
                card.background =
                    OndeeTheme.glassCardDrawable(
                        context = context,
                        radiusDp = if (compact) 13f else 14f,
                        borderless = true,
                    )
        }
    }

    fun tickClocks(now: Date) {
        val nowMs = now.time
        val elapsedMs = SystemClock.elapsedRealtime()
        for (i in 0 until childCount) {
            when (val child = getChildAt(i)) {
                is ClockCardView -> child.tickClock(now)
                is CanvasMediaCardView -> child.tickProgress(nowMs)
                is CanvasPomodoroCardView -> child.tickPomodoro()
                is CanvasPhotoCardView -> child.tickSlideshow(elapsedMs)
            }
        }
    }

    fun wantsSecondTicks(): Boolean {
        for (i in 0 until childCount) {
            when (val child = getChildAt(i)) {
                is ClockCardView -> if (child.wantsSeconds) return true
                is CanvasMediaCardView -> if (child.isPlayingLive) return true
                is CanvasPomodoroCardView -> if (child.isRunning) return true
                is CanvasPhotoCardView -> if (child.hasSlideshow) return true
            }
        }
        return false
    }

    fun applyVolumeState(volume: Int, muted: Boolean, available: Boolean) {
        for (i in 0 until childCount) {
            (getChildAt(i) as? VolumeCardView)?.applyVolumeState(volume, muted, available)
        }
    }

    private fun createCardView(w: Widget): View {
        val widthFrac = w.w.toFloat() / cols.toFloat()
        val heightFrac = w.h.toFloat() / rows.toFloat()
        val narrow = widthFrac <= 0.34f
        val wide = widthFrac >= 0.5f
        val tall = heightFrac >= 0.70f
        val short = heightFrac <= 0.30f && !isPortrait
        val hero = wide && tall
        val fullHero = widthFrac >= 0.72f && tall

        val w12 = ((w.w * 12f) / cols).roundToInt().coerceIn(1, 12)
        val h4 = ((w.h * 4f) / rows).roundToInt().coerceIn(1, 4)

        return when (w.kind) {
            WidgetKind.CLOCK ->
                ClockCardView(
                    context,
                    compact,
                    narrow,
                    tall = tall,
                    hero = fullHero,
                    short = short,
                )
            WidgetKind.WEATHER ->
                CanvasWeatherCardView(
                    context,
                    compact,
                    wide = wide,
                    short = short,
                    tall = tall,
                    hero = fullHero,
                )
            WidgetKind.STORAGE_RAM -> StorageRamCardView(context, compact, narrow)
            WidgetKind.STATS_QUAD ->
                StatsQuadCardView(
                    context,
                    compact,
                    narrow = w12 <= 4,
                    short = short,
                    tall = tall,
                    hero = fullHero,
                )
            WidgetKind.HOST ->
                HostCardView(
                    context,
                    compact,
                    narrow = w12 <= 4,
                    short = short,
                    tall = tall,
                    hero = fullHero,
                )
            WidgetKind.VOLUME ->
                VolumeCardView(
                    context,
                    compact,
                    callbacks::onVolumeOp,
                    short = short,
                    tall = tall,
                    hero = fullHero,
                )
            WidgetKind.ACTION_GRID ->
                CanvasActionGridCardView(
                    context,
                    compact,
                    w12,
                    h4,
                    callbacks::onActionClick,
                    callbacks::onRequestIcon,
                )
            WidgetKind.ACTION_TILE ->
                CanvasActionTileCardView(
                    context = context,
                    compact = compact,
                    short = short,
                    onActionClick = callbacks::onActionClick,
                    onRequestIcon = callbacks::onRequestIcon,
                    narrow = w12 <= 2,
                )
            WidgetKind.MEDIA ->
                CanvasMediaCardView(
                    context = context,
                    layout =
                        MediaCardLayout(
                            compact = compact,
                            short = short,
                            tall = tall,
                            wide = w12 >= 8 && !short,
                        ),
                    onMediaOp = callbacks::onMediaOp,
                    onRequestArt = callbacks::onRequestMediaArt,
                    onRequestLyrics = callbacks.onRequestMediaLyrics,
                )
            WidgetKind.POMODORO ->
                CanvasPomodoroCardView(
                    context = context,
                    compact = compact,
                    narrow = narrow,
                    onStateToggled = callbacks::onLocalTickNeedChanged,
                    short = short,
                    tall = tall,
                    hero = fullHero,
                )
            WidgetKind.NOTE ->
                CanvasNoteCardView(context, compact, short = short, callbacks::onToggleNoteLine)
            WidgetKind.PHOTO ->
                CanvasPhotoCardView(
                    context = context,
                    compact = compact,
                    onRequestPhoto = callbacks::onRequestPhoto,
                )
            WidgetKind.NOTIFICATION_CENTER ->
                CanvasNotificationCardView(
                    context = context,
                    compact = compact,
                    onMarkRead = callbacks::onMarkNotificationRead,
                    onClear = callbacks::onClearNotifications,
                )
            WidgetKind.METRIC ->
                MetricCardView(context, compact || narrow, short = short, narrow = narrow)
            WidgetKind.RING -> RingCardView(context, compact, hero, narrow)
            WidgetKind.SPARKLINE -> SparklineCardView(context, compact, hero, narrow, short = short)
            WidgetKind.STAT_PAIR ->
                StatPairCardView(context, compact || narrow, narrow = narrow, short = short)
            WidgetKind.TEXT -> TextCardView(context, compact || narrow, short = short)
            WidgetKind.EMPTY -> EmptySlotView(context, compact)
        }
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w, h)
        if (childCount == 0) return

        if (isPortrait) {
            measurePortrait(w, h)
            return
        }

        val innerW = (w - padPx * 2).coerceAtLeast(1)
        val innerH = (h - padPx * 2).coerceAtLeast(1)
        val stepW = (innerW + gapPx).toFloat() / cols
        val stepH = (innerH + gapPx).toFloat() / rows

        for (i in 0 until childCount) {
            val card = widgets.getOrNull(i) ?: continue
            val gx = card.x.coerceIn(0, cols - 1)
            val gy = card.y.coerceIn(0, rows - 1)
            val spanW = card.w.coerceIn(1, cols - gx)
            val spanH = card.h.coerceIn(1, rows - gy)
            val left = (gx * stepW).roundToInt()
            val right = ((gx + spanW) * stepW).roundToInt() - gapPx
            val top = (gy * stepH).roundToInt()
            val bottom = ((gy + spanH) * stepH).roundToInt() - gapPx
            val cw = (right - left).coerceAtLeast(1)
            val ch = (bottom - top).coerceAtLeast(1)
            getChildAt(i)
                .measure(
                    MeasureSpec.makeMeasureSpec(cw, MeasureSpec.EXACTLY),
                    MeasureSpec.makeMeasureSpec(ch, MeasureSpec.EXACTLY),
                )
        }
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        if (childCount == 0) return
        val w = r - l
        val h = b - t

        if (isPortrait) {
            layoutPortrait(w, h)
            return
        }

        val innerW = (w - padPx * 2).coerceAtLeast(1)
        val innerH = (h - padPx * 2).coerceAtLeast(1)
        val stepW = (innerW + gapPx).toFloat() / cols
        val stepH = (innerH + gapPx).toFloat() / rows

        for (i in 0 until childCount) {
            val card = widgets.getOrNull(i) ?: continue
            val gx = card.x.coerceIn(0, cols - 1)
            val gy = card.y.coerceIn(0, rows - 1)
            val spanW = card.w.coerceIn(1, cols - gx)
            val spanH = card.h.coerceIn(1, rows - gy)
            val cx = padPx + (gx * stepW).roundToInt()
            val cr = padPx + ((gx + spanW) * stepW).roundToInt() - gapPx
            val cy = padPx + (gy * stepH).roundToInt()
            val cb = padPx + ((gy + spanH) * stepH).roundToInt() - gapPx
            getChildAt(i).layout(cx, cy, cr.coerceAtLeast(cx + 1), cb.coerceAtLeast(cy + 1))
        }
    }

    private fun measurePortrait(w: Int, h: Int) {
        val rowCount = portraitRows.size.coerceAtLeast(1)
        val availW = (w - padPx * 2).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (rowCount - 1)).coerceAtLeast(1)
        val rowWeights = portraitRows.map { row -> row.maxOf { it.h.coerceAtLeast(1) } }
        val totalWeight = rowWeights.sum().coerceAtLeast(1)

        var childIdx = 0
        for ((rIdx, row) in portraitRows.withIndex()) {
            val rowH =
                ((availH.toFloat() * rowWeights[rIdx]) / totalWeight).roundToInt().coerceAtLeast(1)
            val colCount = row.size.coerceAtLeast(1)
            val cellW = ((availW - gapPx * (colCount - 1)) / colCount).coerceAtLeast(1)
            for (c in 0 until colCount) {
                if (childIdx >= childCount) break
                getChildAt(childIdx++)
                    .measure(
                        MeasureSpec.makeMeasureSpec(cellW, MeasureSpec.EXACTLY),
                        MeasureSpec.makeMeasureSpec(rowH, MeasureSpec.EXACTLY),
                    )
            }
        }
    }

    private fun layoutPortrait(w: Int, h: Int) {
        val rowCount = portraitRows.size.coerceAtLeast(1)
        val availW = (w - padPx * 2).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (rowCount - 1)).coerceAtLeast(1)
        val rowWeights = portraitRows.map { row -> row.maxOf { it.h.coerceAtLeast(1) } }
        val totalWeight = rowWeights.sum().coerceAtLeast(1)

        var childIdx = 0
        var cy = padPx
        for ((rIdx, row) in portraitRows.withIndex()) {
            val rowH =
                ((availH.toFloat() * rowWeights[rIdx]) / totalWeight).roundToInt().coerceAtLeast(1)
            val colCount = row.size.coerceAtLeast(1)
            val cellW = ((availW - gapPx * (colCount - 1)) / colCount).coerceAtLeast(1)
            for (c in 0 until colCount) {
                if (childIdx >= childCount) break
                val cx = padPx + c * (cellW + gapPx)
                getChildAt(childIdx++).layout(cx, cy, cx + cellW, cy + rowH)
            }
            cy += rowH + gapPx
        }
    }
}
