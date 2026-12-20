package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Switch
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.state.HostStatus

/**
 * Lightweight modal overlay triggered by tapping the top-bar host pill. Lists paired hosts with
 * live status dots for instant switching, host removal, "+ Pair New Host", and the "Always-on
 * standby clock" toggle.
 */
class HostSwitcherOverlay(
    context: Context,
    private val onSelectHost: (PairedHost) -> Unit,
    private val onRemoveHost: (PairedHost) -> Unit,
    private val onAddHost: () -> Unit,
    private val onToggleKeepClock: (Boolean) -> Unit,
) : FrameLayout(context) {
    private val card: LinearLayout
    private val listContainer: LinearLayout
    private val keepClockSwitch: Switch
    private var suppressSwitchCallback = false

    init {
        setBackgroundColor(OndeeTheme.SCRIM)
        visibility = GONE
        isClickable = true
        setOnClickListener { hide() }

        card =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = OndeeTheme.SURFACE,
                        strokeColor = OndeeTheme.BORDER_ACTIVE,
                        radiusDp = 12f,
                    )
                val pad = OndeeTheme.dp(context, 14f)
                setPadding(pad, pad, pad, pad)
                isClickable = true // consume taps inside card
            }

        // Header row
        val header =
            LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val title =
            TextView(context).apply {
                text = context.getString(R.string.hosts_title)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            }
        val addBtn =
            TextView(context).apply {
                text = context.getString(R.string.hosts_add)
                setTextColor(OndeeTheme.ACCENT_MOON)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = OndeeTheme.SURFACE_ELEVATED,
                        strokeColor = OndeeTheme.BORDER_ACTIVE,
                        radiusDp = 14f,
                    )
                val ph = OndeeTheme.dp(context, 10f)
                val pv = OndeeTheme.dp(context, 5f)
                setPadding(ph, pv, ph, pv)
                setOnClickListener {
                    hide()
                    onAddHost()
                }
            }
        header.addView(title, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        header.addView(
            addBtn,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        card.addView(
            header,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        // Scrollable host list
        listContainer =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
            }
        val scroll =
            ScrollView(context).apply {
                addView(
                    listContainer,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
                )
            }
        card.addView(
            scroll,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 10f)
                bottomMargin = OndeeTheme.dp(context, 10f)
            },
        )

        // Divider + Always-on standby clock toggle
        val divider = View(context).apply { setBackgroundColor(OndeeTheme.BORDER) }
        card.addView(
            divider,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 1f)),
        )

        val toggleRow =
            LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(0, OndeeTheme.dp(context, 8f), 0, 0)
            }
        val toggleLabel =
            TextView(context).apply {
                text = context.getString(R.string.hosts_keep_clock)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
            }
        keepClockSwitch =
            Switch(context).apply {
                setOnCheckedChangeListener { _, isChecked ->
                    if (!suppressSwitchCallback) {
                        onToggleKeepClock(isChecked)
                    }
                }
            }
        toggleRow.addView(toggleLabel, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        toggleRow.addView(
            keepClockSwitch,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        card.addView(
            toggleRow,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        val cardW = OndeeTheme.dp(context, 360f)
        val cardH = OndeeTheme.dp(context, 250f)
        addView(
            card,
            LayoutParams(cardW, cardH, Gravity.CENTER).apply {
                val m = OndeeTheme.dp(context, 16f)
                setMargins(m, m, m, m)
            },
        )
    }

    fun show(
        hosts: List<PairedHost>,
        activeHostId: String?,
        statuses: Map<String, HostStatus>,
        keepClockAlwaysOn: Boolean,
    ) {
        updateContent(hosts, activeHostId, statuses, keepClockAlwaysOn)
        visibility = VISIBLE
    }

    fun updateIfVisible(
        hosts: List<PairedHost>,
        activeHostId: String?,
        statuses: Map<String, HostStatus>,
        keepClockAlwaysOn: Boolean,
    ) {
        if (visibility == VISIBLE) {
            updateContent(hosts, activeHostId, statuses, keepClockAlwaysOn)
        }
    }

    fun hide() {
        visibility = GONE
    }

    private fun updateContent(
        hosts: List<PairedHost>,
        activeHostId: String?,
        statuses: Map<String, HostStatus>,
        keepClockAlwaysOn: Boolean,
    ) {
        suppressSwitchCallback = true
        keepClockSwitch.isChecked = keepClockAlwaysOn
        suppressSwitchCallback = false

        listContainer.removeAllViews()
        for (host in hosts) {
            val isActive = host.hostId == activeHostId
            val status = statuses[host.hostId] ?: HostStatus.OFFLINE
            val row =
                LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    background =
                        OndeeTheme.roundedCardDrawable(
                            context = context,
                            fillColor =
                                if (isActive) OndeeTheme.SURFACE_ELEVATED else OndeeTheme.BG,
                            strokeColor =
                                if (isActive) OndeeTheme.ACCENT_MOON else OndeeTheme.BORDER,
                            radiusDp = 8f,
                        )
                    val ph = OndeeTheme.dp(context, 10f)
                    val pv = OndeeTheme.dp(context, 8f)
                    setPadding(ph, pv, ph, pv)
                    setOnClickListener {
                        hide()
                        onSelectHost(host)
                    }
                }

            val dot =
                View(context).apply {
                    background = OndeeTheme.circleDrawable(OndeeTheme.statusColor(status))
                }
            val dotSize = OndeeTheme.dp(context, 8f)
            row.addView(
                dot,
                LinearLayout.LayoutParams(dotSize, dotSize).apply {
                    rightMargin = OndeeTheme.dp(context, 8f)
                },
            )

            val info = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
            val nameTv =
                TextView(context).apply {
                    text = host.name
                    setTextColor(OndeeTheme.TEXT_PRIMARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
                    typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                    maxLines = 1
                    ellipsize = TextUtils.TruncateAt.END
                }
            val subTv =
                TextView(context).apply {
                    text = "${host.primaryAddress}:${host.port}"
                    setTextColor(OndeeTheme.TEXT_SECONDARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f)
                    fontFeatureSettings = "tnum"
                    maxLines = 1
                    ellipsize = TextUtils.TruncateAt.END
                }
            info.addView(nameTv)
            info.addView(subTv)
            row.addView(info, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))

            val removeBtn =
                TextView(context).apply {
                    text = "×"
                    setTextColor(OndeeTheme.TEXT_SECONDARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 18f)
                    gravity = Gravity.CENTER
                    val p = OndeeTheme.dp(context, 6f)
                    setPadding(p, 0, p, 0)
                    setOnClickListener { onRemoveHost(host) }
                }
            row.addView(
                removeBtn,
                LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )

            listContainer.addView(
                row,
                LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT)
                    .apply {
                        bottomMargin = OndeeTheme.dp(context, 6f)
                    },
            )
        }
    }
}
