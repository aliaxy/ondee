package dev.ondee.panel.ui

import android.app.AlertDialog
import android.content.Context
import android.graphics.Typeface
import android.os.SystemClock
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.service.ScreenWakeHelper

/**
 * Pure-local zero-traffic Pomodoro focus/break timer backed by [PomodoroStateStore] so active
 * countdowns survive off-screen page dematerialization. Highlights gently on completion without
 * audio interruption.
 */
class CanvasPomodoroCardView(
    context: Context,
    private val compact: Boolean,
    private val narrow: Boolean,
    private val onStateToggled: () -> Unit,
    private val short: Boolean = false,
    private val tall: Boolean = false,
    private val hero: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val phasePill: TextView
    private val timeView: TextView
    private val progressBar: MetricProgressBar
    private val playDrawable = MediaIconDrawable("play", OndeeTheme.TEXT_PRIMARY)
    private var cardId: String = ""
    private var focusColor = DEFAULT_FOCUS_COLOR
    private var breakColor = OndeeTheme.LEVEL_OK

    val isRunning: Boolean
        get() = cardId.isNotEmpty() && PomodoroStateStore.hasRunning(cardId)

    init {
        orientation = if (short) HORIZONTAL else VERTICAL
        if (short) gravity = Gravity.CENTER_VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (short || narrow) 8f else if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (short) 4f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        val header =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 10f else if (compact) 11f else 12.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        phasePill =
            TextView(context).apply {
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (short || narrow) 9f else 10.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                val ph = OndeeTheme.dp(context, 6f)
                val pv = OndeeTheme.dp(context, 1.5f)
                setPadding(ph, pv, ph, pv)
                isClickable = true
                setOnClickListener {
                    if (cardId.isNotEmpty()) {
                        ScreenWakeHelper.triggerHapticTick(context)
                        PomodoroStateStore.switchPhase(cardId)?.let(::renderSnapshot)
                        onStateToggled()
                    }
                }
            }
        timeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short -> 21f
                        hero -> 62f
                        tall -> 46f
                        narrow -> 24f
                        compact -> 32f
                        else -> 38f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                gravity = Gravity.CENTER
                maxLines = 1
                isClickable = true
                setOnClickListener {
                    if (cardId.isNotEmpty()) {
                        ScreenWakeHelper.triggerHapticTick(context)
                        openDurationPicker()
                    }
                }
            }
        progressBar = MetricProgressBar(context)

        val gap = OndeeTheme.dp(context, if (short) 4f else 6f)
        val iconPx = OndeeTheme.dp(context, if (short || narrow) 13f else 16f)
        val toggleBtn =
            createBtn(context, playDrawable, iconPx) {
                if (cardId.isNotEmpty()) {
                    ScreenWakeHelper.triggerHapticTick(context)
                    PomodoroStateStore.toggleRun(cardId)?.let(::renderSnapshot)
                    onStateToggled()
                }
            }
        val resetBtn =
            createBtn(context, MediaIconDrawable("reset", OndeeTheme.TEXT_SECONDARY), iconPx) {
                if (cardId.isNotEmpty()) {
                    ScreenWakeHelper.triggerHapticTick(context)
                    PomodoroStateStore.reset(cardId)?.let(::renderSnapshot)
                    onStateToggled()
                }
            }

        if (short) {
            addView(phasePill, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            addView(
                timeView,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 6f)
                    rightMargin = OndeeTheme.dp(context, 6f)
                },
            )
            val btnSz = OndeeTheme.dp(context, 28f)
            addView(toggleBtn, LayoutParams(btnSz, btnSz))
            addView(resetBtn, LayoutParams(btnSz, btnSz).apply { leftMargin = gap })
        } else {
            header.addView(titleView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            header.addView(
                phasePill,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            addView(timeView, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
            addView(
                progressBar,
                LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 4.5f)).apply {
                    bottomMargin = OndeeTheme.dp(context, 6f)
                },
            )
            val btnRow =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            val btnH =
                OndeeTheme.dp(
                    context,
                    when {
                        hero -> 46f
                        tall -> 38f
                        compact -> 28f
                        else -> 34f
                    },
                )
            btnRow.addView(toggleBtn, LayoutParams(0, btnH, 2f))
            btnRow.addView(
                resetBtn,
                LayoutParams(0, btnH, 1f).apply {
                    leftMargin = gap
                },
            )
            addView(btnRow, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        }
    }

    private fun createBtn(
        context: Context,
        drawable: MediaIconDrawable,
        iconPx: Int,
        onClick: () -> Unit,
    ): FrameLayout {
        val normalBg = OndeeTheme.glassTileDrawable(context, null, pressed = false, radiusDp = 7f)
        val pressedBg =
            OndeeTheme.glassTileDrawable(context, focusColor, pressed = true, radiusDp = 7f)
        val iv = ImageView(context).apply { setImageDrawable(drawable) }
        return FrameLayout(context).apply {
            background = normalBg
            isClickable = true
            addView(iv, FrameLayout.LayoutParams(iconPx, iconPx, Gravity.CENTER))
            setOnClickListener { onClick() }
            setOnTouchListener { v, ev ->
                when (ev.actionMasked) {
                    MotionEvent.ACTION_DOWN -> {
                        v.background = pressedBg
                        v.scaleX = 0.96f
                        v.scaleY = 0.96f
                    }
                    MotionEvent.ACTION_UP,
                    MotionEvent.ACTION_CANCEL -> {
                        v.background = normalBg
                        v.scaleX = 1f
                        v.scaleY = 1f
                    }
                }
                false
            }
        }
    }

    override fun bind(widget: Widget) {
        cardId = widget.id
        focusColor = OndeeTheme.parseColorOrNull(widget.color) ?: DEFAULT_FOCUS_COLOR
        val lbl = widget.label.ifEmpty { context.getString(R.string.pomo_title) }
        if (titleView.text.toString() != lbl) titleView.text = lbl
        val cfg = widget.pomodoro
        val snap =
            PomodoroStateStore.configure(
                cardId = cardId,
                focusMin = cfg?.focusMin ?: 25,
                breakMin = cfg?.breakMin ?: 5,
                context = context,
            )
        renderSnapshot(snap)
    }

    private fun openDurationPicker() {
        val (curFocus, curBreak) = PomodoroStateStore.currentDurations(cardId)
        var focusMin = curFocus
        var breakMin = curBreak

        val pad = OndeeTheme.dp(context, 14f)
        val root =
            LinearLayout(context).apply {
                orientation = VERTICAL
                setBackgroundColor(OndeeTheme.SURFACE)
                setPadding(pad, pad, pad, pad)
            }
        val title =
            TextView(context).apply {
                text = context.getString(R.string.pomo_set_time)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            }
        root.addView(title)

        val focusValView = buildStepperValue(focusMin)
        val breakValView = buildStepperValue(breakMin)
        root.addView(
            buildDurationSection(
                label = context.getString(R.string.pomo_focus_min),
                valueView = focusValView,
                presets = listOf(15, 25, 45, 60),
                onDelta = { d ->
                    focusMin = (focusMin + d).coerceIn(1, 180)
                    focusValView.text = "${focusMin}m"
                },
                onPreset = { v ->
                    focusMin = v
                    focusValView.text = "${focusMin}m"
                },
            ),
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 10f)
            },
        )
        root.addView(
            buildDurationSection(
                label = context.getString(R.string.pomo_break_min),
                valueView = breakValView,
                presets = listOf(5, 10, 15),
                onDelta = { d ->
                    breakMin = (breakMin + d).coerceIn(1, 60)
                    breakValView.text = "${breakMin}m"
                },
                onPreset = { v ->
                    breakMin = v
                    breakValView.text = "${breakMin}m"
                },
            ),
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 10f)
            },
        )

        val dialog = AlertDialog.Builder(context).setView(root).create()
        val actionRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.END
            }
        val cancelBtn =
            makeDialogChip(context.getString(R.string.pair_cancel), accent = false) {
                dialog.dismiss()
            }
        val saveBtn =
            makeDialogChip(context.getString(R.string.pomo_save), accent = true) {
                ScreenWakeHelper.triggerHapticTick(context)
                val updated =
                    PomodoroStateStore.setLocalDurations(context, cardId, focusMin, breakMin)
                renderSnapshot(updated)
                onStateToggled()
                dialog.dismiss()
            }
        actionRow.addView(cancelBtn)
        actionRow.addView(
            saveBtn,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 8f)
            },
        )
        root.addView(
            actionRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 12f)
            },
        )
        dialog.show()
    }

    private fun buildStepperValue(initial: Int): TextView =
        TextView(context).apply {
            text = "${initial}m"
            setTextColor(OndeeTheme.TEXT_PRIMARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            fontFeatureSettings = "tnum"
            gravity = Gravity.CENTER
            minWidth = OndeeTheme.dp(context, 48f)
        }

    private fun buildDurationSection(
        label: String,
        valueView: TextView,
        presets: List<Int>,
        onDelta: (Int) -> Unit,
        onPreset: (Int) -> Unit,
    ): LinearLayout {
        val box = LinearLayout(context).apply { orientation = VERTICAL }
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val lbl =
            TextView(context).apply {
                text = label
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            }
        row.addView(lbl, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        row.addView(makeDialogChip("−", accent = false) { onDelta(-1) })
        row.addView(valueView)
        row.addView(makeDialogChip("+", accent = false) { onDelta(1) })
        box.addView(row, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val presetRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.START
            }
        for ((idx, v) in presets.withIndex()) {
            presetRow.addView(
                makeDialogChip("${v}m", accent = false) { onPreset(v) },
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    if (idx > 0) leftMargin = OndeeTheme.dp(context, 6f)
                },
            )
        }
        box.addView(
            presetRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )
        return box
    }

    private fun makeDialogChip(label: String, accent: Boolean, onClick: () -> Unit): TextView =
        TextView(context).apply {
            text = label
            setTextColor(if (accent) 0xFF0B0E14.toInt() else OndeeTheme.TEXT_PRIMARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            gravity = Gravity.CENTER
            background =
                if (accent) {
                    OndeeTheme.roundedCardDrawable(
                        context,
                        OndeeTheme.ACCENT_SKY,
                        OndeeTheme.ACCENT_SKY,
                        8f,
                        0f,
                    )
                } else {
                    OndeeTheme.roundedCardDrawable(
                        context,
                        OndeeTheme.SURFACE_ELEVATED,
                        OndeeTheme.BORDER_ACTIVE,
                        8f,
                        0.8f,
                    )
                }
            val ph = OndeeTheme.dp(context, 12f)
            val pv = OndeeTheme.dp(context, 6f)
            setPadding(ph, pv, ph, pv)
            isClickable = true
            setOnClickListener { onClick() }
        }

    fun tickPomodoro() {
        if (cardId.isEmpty()) return
        val (snap, justCompleted) = PomodoroStateStore.tick(cardId, SystemClock.elapsedRealtime())
        if (snap != null) {
            renderSnapshot(snap)
        }
        if (justCompleted) {
            ScreenWakeHelper.triggerHapticTick(context)
            onStateToggled()
        }
    }

    private fun renderSnapshot(snap: PomodoroStateStore.Snapshot) {
        val activeCol = if (snap.phase == PomodoroStateStore.Phase.FOCUS) focusColor else breakColor
        val mins = snap.remainingSec / 60
        val secs = snap.remainingSec % 60
        val timeText = "%02d:%02d".format(mins, secs)
        if (timeView.text.toString() != timeText) timeView.text = timeText
        timeView.setTextColor(if (snap.completed) activeCol else OndeeTheme.TEXT_PRIMARY)

        val pillText =
            when {
                snap.completed -> context.getString(R.string.pomo_done)
                snap.phase == PomodoroStateStore.Phase.FOCUS ->
                    context.getString(R.string.pomo_focus)
                else -> context.getString(R.string.pomo_break)
            }
        if (phasePill.text.toString() != pillText) phasePill.text = pillText
        phasePill.setTextColor(activeCol)
        phasePill.background =
            OndeeTheme.roundedCardDrawable(
                context = context,
                fillColor = OndeeTheme.blendColor(OndeeTheme.SURFACE_ELEVATED, activeCol, 0.22f),
                strokeColor = OndeeTheme.blendColor(OndeeTheme.BORDER, activeCol, 0.45f),
                radiusDp = 8f,
                strokeWidthDp = 0.8f,
            )

        val elapsedRatio = 1f - (snap.remainingSec.toFloat() / snap.totalSec.toFloat())
        progressBar.setProgress(if (snap.completed) 1f else elapsedRatio, activeCol)
        playDrawable.setIcon(
            if (snap.running) "pause" else "play",
            if (snap.running) activeCol else OndeeTheme.TEXT_PRIMARY,
        )

        val borderCol = if (snap.completed) activeCol else OndeeTheme.BORDER
        background =
            OndeeTheme.roundedCardDrawable(
                context = context,
                fillColor = OndeeTheme.SURFACE,
                strokeColor = borderCol,
                radiusDp = if (compact) 9f else 11f,
                strokeWidthDp = if (snap.completed) 1.5f else 1f,
            )
    }

    companion object {
        private const val DEFAULT_FOCUS_COLOR = 0xFFF43F5E.toInt()
    }
}
