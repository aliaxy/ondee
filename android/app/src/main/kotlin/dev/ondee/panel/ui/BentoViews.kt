package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Typeface
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.text.style.RelativeSizeSpan
import android.text.style.SuperscriptSpan
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.WeatherInfo
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.protocol.WidgetKind
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.roundToInt

/**
 * Local zero-traffic Home Bento clock card supporting borderless Hero typography (dimmed colon +
 * superscript seconds), date/weekday, and optional weather summary (h==1: icon+temp; h>=2: full).
 */
class ClockCardView(
    context: Context,
    private val compact: Boolean,
    private val narrow: Boolean,
    private val tall: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val cardBackground =
        OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
    private val timeView: TextView
    private val dateView: TextView
    private val weatherRow: LinearLayout
    private val weatherIconView: ImageView
    private val weatherIconDrawable = WeatherIconDrawable()
    private val weatherTextView: TextView
    private val subView: TextView
    private val hhFmt = SimpleDateFormat("HH", Locale.getDefault())
    private val mmFmt = SimpleDateFormat("mm", Locale.getDefault())
    private val ssFmt = SimpleDateFormat("ss", Locale.getDefault())
    private val dateFmt = SimpleDateFormat("EEE, MMM d", Locale.getDefault())

    private var heroTypography = false
    private var lastTimeKey = ""

    var wantsSeconds: Boolean = false
        private set

    init {
        orientation = VERTICAL
        gravity = Gravity.CENTER_VERTICAL
        background = cardBackground
        val padH = OndeeTheme.dp(context, if (compact) 11f else 14f)
        val padV = OndeeTheme.dp(context, if (compact) 8f else 10f)
        setPadding(padH, padV, padH, padV)

        timeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        narrow -> 26f
                        tall && compact -> 44f
                        tall -> 54f
                        compact -> 38f
                        else -> 46f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
            }
        dateView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 11f else if (compact) 12.5f else 14f,
                )
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                visibility = GONE
            }
        val iconPx = OndeeTheme.dp(context, if (tall) 24f else if (narrow) 16f else 20f)
        weatherIconView =
            ImageView(context).apply {
                setImageDrawable(weatherIconDrawable)
            }
        weatherTextView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (tall) 18f else if (narrow) 13.5f else 16.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherRow.addView(weatherIconView, LayoutParams(iconPx, iconPx))
        weatherRow.addView(
            weatherTextView,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, if (narrow) 4f else 6f)
            },
        )
        subView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 11.5f)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }

        addView(timeView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        addView(
            dateView,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 3f)
            },
        )
        addView(
            weatherRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, if (tall) 8f else 5f)
            },
        )
        addView(
            subView,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 2f)
            },
        )
        tickClock(Date())
    }

    override fun bind(widget: Widget) {
        wantsSeconds = widget.showSeconds
        val wantHero = widget.borderless || widget.weather != null
        if (heroTypography != wantHero) {
            heroTypography = wantHero
            lastTimeKey = ""
            timeView.typeface =
                if (widget.borderless) {
                    Typeface.create("sans-serif-light", Typeface.NORMAL)
                } else {
                    Typeface.create("sans-serif-medium", Typeface.BOLD)
                }
        }
        background = if (widget.borderless) null else cardBackground

        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        timeView.setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)

        val wx = widget.weather
        if (wx != null) {
            weatherRow.visibility = VISIBLE
            weatherIconDrawable.setIcon(wx.icon)
            val txt = formatClockWeatherText(wx, tall)
            if (weatherTextView.text.toString() != txt.toString()) weatherTextView.text = txt
        } else {
            weatherRow.visibility = GONE
        }

        if (widget.label.isNotEmpty()) {
            subView.text = widget.label
            subView.visibility = VISIBLE
        } else {
            subView.visibility = GONE
        }
        tickClock(Date())
    }

    fun tickClock(now: Date) {
        val hh = hhFmt.format(now)
        val mm = mmFmt.format(now)
        val ss = if (wantsSeconds) ssFmt.format(now) else ""
        val key = "$hh:$mm:$ss:$heroTypography"
        if (lastTimeKey != key) {
            lastTimeKey = key
            timeView.text = buildFormattedTime(hh, mm, ss, heroTypography)
        }
        val dateText = dateFmt.format(now)
        if (dateView.text.toString() != dateText) dateView.text = dateText
    }

    private fun buildFormattedTime(
        hh: String,
        mm: String,
        ss: String,
        hero: Boolean,
    ): CharSequence {
        if (!hero) {
            return if (ss.isNotEmpty()) "$hh:$mm:$ss" else "$hh:$mm"
        }
        val sb = SpannableStringBuilder()
        sb.append(hh)
        val colonStart = sb.length
        sb.append(":")
        sb.setSpan(
            ForegroundColorSpan(COLON_DIM),
            colonStart,
            colonStart + 1,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        sb.append(mm)
        if (ss.isNotEmpty()) {
            val secStart = sb.length
            sb.append(" ")
            sb.append(ss)
            sb.setSpan(SuperscriptSpan(), secStart, sb.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            sb.setSpan(
                RelativeSizeSpan(0.42f),
                secStart,
                sb.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
            sb.setSpan(
                ForegroundColorSpan(OndeeTheme.TEXT_SECONDARY),
                secStart,
                sb.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
        }
        return sb
    }

    private fun formatClockWeatherText(wx: WeatherInfo, full: Boolean): CharSequence {
        val unitSym = if (wx.unit == "f") "°F" else "°C"
        val tStr = "${wx.temp.roundToInt()}$unitSym"
        if (!full) return tStr
        val sb = SpannableStringBuilder(tStr)
        val detailStart = sb.length
        val cond = if (wx.condition.isNotEmpty()) " ${wx.condition}" else ""
        sb.append("$cond · ${wx.lo.roundToInt()}°/${wx.hi.roundToInt()}°")
        sb.setSpan(
            RelativeSizeSpan(0.72f),
            detailStart,
            sb.length,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        sb.setSpan(
            ForegroundColorSpan(OndeeTheme.TEXT_SECONDARY),
            detailStart,
            sb.length,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        return sb
    }

    companion object {
        private const val COLON_DIM = 0x77EDF2F9
    }
}

/**
 * Standalone native 'weather' primitive card (1x1 compact or 2x1 detailed with hi/lo & feels-like).
 */
class WeatherCardView(
    context: Context,
    compact: Boolean,
    private val wide: Boolean,
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val condView: TextView
    private val iconDrawable = WeatherIconDrawable()
    private val iconView: ImageView
    private val tempView: TextView
    private val detailView: TextView

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 13f)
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
        condView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10f else 11.5f)
                gravity = Gravity.END
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = if (wide) VISIBLE else GONE
            }
        header.addView(titleView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        header.addView(
            condView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        addView(header, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val mid =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val iconPx = OndeeTheme.dp(context, if (wide) 34f else 26f)
        iconView =
            ImageView(context).apply {
                setImageDrawable(iconDrawable)
            }
        tempView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (wide) 34f else 26f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
            }
        mid.addView(iconView, LayoutParams(iconPx, iconPx))
        mid.addView(
            tempView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, if (wide) 8f else 5f)
            },
        )
        addView(mid, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        detailView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = if (wide) VISIBLE else GONE
            }
        addView(detailView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }

    override fun bind(widget: Widget) {
        val wx = widget.weather
        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        tempView.setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)
        if (wx == null) {
            titleView.text = widget.label.ifEmpty { "WEATHER" }
            condView.text = ""
            tempView.text = "—"
            iconView.visibility = GONE
            detailView.visibility = GONE
            return
        }
        iconView.visibility = VISIBLE
        iconDrawable.setIcon(wx.icon)
        titleView.text = widget.label.ifEmpty { wx.city.ifEmpty { "WEATHER" } }
        val unitSym = if (wx.unit == "f") "°F" else "°C"
        val tempText = "${wx.temp.roundToInt()}$unitSym"
        if (tempView.text.toString() != tempText) tempView.text = tempText
        if (wide) {
            condView.visibility = if (wx.condition.isEmpty()) GONE else VISIBLE
            if (condView.text.toString() != wx.condition) condView.text = wx.condition
            val det =
                "${wx.lo.roundToInt()}° / ${wx.hi.roundToInt()}° · ${wx.feelsLike.roundToInt()}°"
            detailView.visibility = VISIBLE
            if (detailView.text.toString() != det) detailView.text = det
        } else {
            condView.visibility = GONE
            detailView.visibility = GONE
        }
    }
}

/** PhoneBox-style 2x2 compact hardware summary card (CPU / GPU / RAM / NET). */
class StatsQuadCardView(
    context: Context,
    private val compact: Boolean,
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val cellLabels = ArrayList<TextView>(4)
    private val cellValues = ArrayList<TextView>(4)
    private val cells = ArrayList<LinearLayout>(4)

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val pad = OndeeTheme.dp(context, if (compact) 7f else 9f)
        setPadding(pad, pad, pad, pad)

        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 11.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                visibility = GONE
            }
        addView(titleView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        val gap = OndeeTheme.dp(context, if (compact) 5f else 6f)
        for (rowIdx in 0 until 2) {
            val row =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                }
            for (colIdx in 0 until 2) {
                val cell =
                    LinearLayout(context).apply {
                        orientation = HORIZONTAL
                        gravity = Gravity.CENTER_VERTICAL
                        background =
                            OndeeTheme.roundedCardDrawable(
                                context = context,
                                fillColor = OndeeTheme.SURFACE_ELEVATED,
                                strokeColor = OndeeTheme.BORDER,
                                radiusDp = 6f,
                                strokeWidthDp = 0.8f,
                            )
                        val cpH = OndeeTheme.dp(context, if (compact) 7f else 9f)
                        val cpV = OndeeTheme.dp(context, 4f)
                        setPadding(cpH, cpV, cpH, cpV)
                    }
                val lbl =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_SECONDARY)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        maxLines = 1
                    }
                val value =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_PRIMARY)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 13f else 15f)
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        fontFeatureSettings = "tnum"
                        gravity = Gravity.END
                        maxLines = 1
                        ellipsize = TextUtils.TruncateAt.END
                    }
                cell.addView(
                    lbl,
                    LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
                )
                cell.addView(value, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
                row.addView(
                    cell,
                    LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                        if (colIdx > 0) leftMargin = gap
                    },
                )
                cells.add(cell)
                cellLabels.add(lbl)
                cellValues.add(value)
            }
            addView(
                row,
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                    if (rowIdx > 0) topMargin = gap
                },
            )
        }
    }

    override fun bind(widget: Widget) {
        if (widget.label.isNotEmpty()) {
            titleView.text = widget.label
            titleView.visibility = VISIBLE
        } else {
            titleView.visibility = GONE
        }
        val stats = widget.stats
        for (i in 0 until 4) {
            val tile = stats.getOrNull(i)
            if (tile != null) {
                cells[i].visibility = VISIBLE
                if (cellLabels[i].text.toString() != tile.label) cellLabels[i].text = tile.label
                if (cellValues[i].text.toString() != tile.value) cellValues[i].text = tile.value
                val col =
                    OndeeTheme.parseColorOrNull(tile.color)
                        ?: if (tile.level == dev.ondee.panel.protocol.MetricLevel.OK) {
                            OndeeTheme.TEXT_PRIMARY
                        } else {
                            OndeeTheme.levelColor(tile.level)
                        }
                cellValues[i].setTextColor(col)
            } else {
                cells[i].visibility = INVISIBLE
            }
        }
    }
}

/** Compact PC identity, OS badge, uptime, and battery/RAM summary card. */
class HostCardView(
    context: Context,
    private val compact: Boolean,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val osView: TextView
    private val nameView: TextView
    private val aLabelView: TextView
    private val aValueView: TextView
    private val bLabelView: TextView
    private val bValueView: TextView

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (compact) 8f else 10f)
        setPadding(padH, padV, padH, padV)

        val head =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11f else 12.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
            }
        osView =
            TextView(context).apply {
                setTextColor(OndeeTheme.ACCENT_MOON)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10f else 11f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                gravity = Gravity.END
                maxLines = 1
            }
        head.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        head.addView(osView, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        addView(head, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        nameView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 17f else 20f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        addView(
            nameView,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 4f)
            },
        )

        val footer =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        aLabelView = makeMetaLabel(context)
        aValueView = makeMetaValue(context)
        bLabelView = makeMetaLabel(context)
        bValueView = makeMetaValue(context)
        footer.addView(aLabelView)
        footer.addView(
            aValueView,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        footer.addView(bLabelView)
        footer.addView(
            bValueView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        addView(footer, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }

    private fun makeMetaLabel(context: Context): TextView =
        TextView(context).apply {
            setTextColor(OndeeTheme.ACCENT_SKY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            maxLines = 1
        }

    private fun makeMetaValue(context: Context): TextView =
        TextView(context).apply {
            setTextColor(OndeeTheme.TEXT_SECONDARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11f else 12.5f)
            fontFeatureSettings = "tnum"
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        if (osView.text.toString() != widget.sub) osView.text = widget.sub
        if (nameView.text.toString() != widget.value) nameView.text = widget.value
        if (aLabelView.text.toString() != widget.aLabel) aLabelView.text = widget.aLabel
        if (aValueView.text.toString() != widget.aValue) aValueView.text = widget.aValue
        if (bLabelView.text.toString() != widget.bLabel) bLabelView.text = widget.bLabel
        if (bValueView.text.toString() != widget.bValue) bValueView.text = widget.bValue
    }
}

/**
 * Lightweight CoreAudio system volume card with live progress bar and touch-friendly "- / Mute / +"
 * buttons (zero horizontal drag conflict with HorizontalPagerView).
 */
class VolumeCardView(
    context: Context,
    private val compact: Boolean,
    private val onVolumeOp: (String) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val statusView: TextView
    private val progressBar: MetricProgressBar
    private val muteIcon: ImageView
    private val muteBtn: FrameLayout
    private var accentColor: Int = OndeeTheme.ACCENT_SKY

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 12f)
        val padV = OndeeTheme.dp(context, if (compact) 7f else 9f)
        setPadding(padH, padV, padH, padV)

        val head =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        labelView =
            TextView(context).apply {
                text = "VOLUME"
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 11f else 12.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
            }
        statusView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 12.5f else 14f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
            }
        head.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        head.addView(statusView, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        addView(head, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        progressBar = MetricProgressBar(context)
        addView(
            progressBar,
            LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, if (compact) 6f else 7f))
                .apply {
                    topMargin = OndeeTheme.dp(context, 6f)
                    bottomMargin = OndeeTheme.dp(context, 8f)
                },
        )

        val btnRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val gap = OndeeTheme.dp(context, 6f)
        val minusBtn = createTextButton(context, "−") { onVolumeOp("down") }
        muteIcon =
            ImageView(context).apply {
                scaleType = ImageView.ScaleType.FIT_CENTER
            }
        muteBtn = createFrameButton(context, muteIcon) { onVolumeOp("mute_toggle") }
        val plusBtn = createTextButton(context, "+") { onVolumeOp("up") }

        btnRow.addView(minusBtn, LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
        btnRow.addView(
            muteBtn,
            LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply { leftMargin = gap },
        )
        btnRow.addView(
            plusBtn,
            LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply { leftMargin = gap },
        )
        addView(btnRow, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
    }

    private fun createTextButton(
        context: Context,
        symbol: String,
        onClick: () -> Unit,
    ): TextView {
        val normalBg =
            OndeeTheme.glassTileDrawable(
                context,
                accentColor = null,
                pressed = false,
                radiusDp = 8f,
            )
        val pressedBg =
            OndeeTheme.glassTileDrawable(
                context,
                accentColor = OndeeTheme.ACCENT_SKY,
                pressed = true,
                radiusDp = 8f,
            )
        return TextView(context).apply {
            text = symbol
            setTextColor(OndeeTheme.TEXT_PRIMARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 18f else 21f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            gravity = Gravity.CENTER
            background = normalBg
            isClickable = true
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

    private fun createFrameButton(
        context: Context,
        iconView: ImageView,
        onClick: () -> Unit,
    ): FrameLayout {
        val iconPx = OndeeTheme.dp(context, if (compact) 18f else 22f)
        val normalBg =
            OndeeTheme.glassTileDrawable(
                context,
                accentColor = null,
                pressed = false,
                radiusDp = 8f,
            )
        val pressedBg =
            OndeeTheme.glassTileDrawable(
                context,
                accentColor = OndeeTheme.LEVEL_WARN,
                pressed = true,
                radiusDp = 8f,
            )
        return FrameLayout(context).apply {
            background = normalBg
            isClickable = true
            addView(iconView, FrameLayout.LayoutParams(iconPx, iconPx, Gravity.CENTER))
            setOnClickListener { onClick() }
            setOnTouchListener { v, ev ->
                when (ev.actionMasked) {
                    MotionEvent.ACTION_DOWN -> {
                        v.scaleX = 0.96f
                        v.scaleY = 0.96f
                    }
                    MotionEvent.ACTION_UP,
                    MotionEvent.ACTION_CANCEL -> {
                        v.scaleX = 1f
                        v.scaleY = 1f
                    }
                }
                false
            }
        }
    }

    override fun bind(widget: Widget) {
        if (widget.label.isNotEmpty() && labelView.text.toString() != widget.label) {
            labelView.text = widget.label
        }
        accentColor = OndeeTheme.parseColorOrNull(widget.color) ?: OndeeTheme.ACCENT_SKY
        val vol = widget.value.toIntOrNull() ?: ((widget.progress ?: 0f) * 100f).toInt()
        applyVolumeState(volume = vol, muted = widget.muted, available = widget.available)
    }

    fun applyVolumeState(volume: Int, muted: Boolean, available: Boolean) {
        val clamped = volume.coerceIn(0, 100)
        if (!available) {
            statusView.text = context.getString(R.string.volume_unavailable)
            statusView.setTextColor(OndeeTheme.TEXT_DIM)
            progressBar.setProgress(0f, OndeeTheme.TEXT_DIM)
            muteIcon.setImageDrawable(SystemIconDrawable("mute_toggle", OndeeTheme.TEXT_DIM))
            return
        }
        val statusText = if (muted) context.getString(R.string.volume_muted) else "$clamped%"
        if (statusView.text.toString() != statusText) statusView.text = statusText
        statusView.setTextColor(if (muted) OndeeTheme.LEVEL_WARN else OndeeTheme.TEXT_PRIMARY)
        val barColor = if (muted) OndeeTheme.LEVEL_WARN else accentColor
        progressBar.setProgress(clamped / 100f, barColor)
        muteIcon.setImageDrawable(
            SystemIconDrawable(
                if (muted) "mute_toggle" else "volume_up",
                if (muted) OndeeTheme.LEVEL_WARN else OndeeTheme.TEXT_PRIMARY,
            )
        )
        muteBtn.background =
            OndeeTheme.glassTileDrawable(
                context = context,
                accentColor = if (muted) OndeeTheme.LEVEL_WARN else null,
                pressed = false,
                radiusDp = 8f,
            )
    }
}

/** Touch-friendly 1..4 frosted-glass quick actions card for Home Bento slots. */
class HomeActionsCardView(
    context: Context,
    private val compact: Boolean,
    private val spanW: Int,
    private val spanH: Int,
    private val onActionClick: (LayoutAction) -> Unit,
    private val onRequestIcon: (String, (Bitmap?) -> Unit) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private var lastItems: List<LayoutAction> = emptyList()

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val pad = OndeeTheme.dp(context, if (compact) 6f else 8f)
        setPadding(pad, pad, pad, pad)
    }

    override fun bind(widget: Widget) {
        val items = widget.items.take(4)
        if (items == lastItems && childCount > 0) return
        lastItems = items
        removeAllViews()
        if (items.isEmpty()) return

        val useTwoRows = (spanH >= 2 && items.size > 2) || (spanW == 1 && items.size > 1)
        val cols = if (useTwoRows) ((items.size + 1) / 2).coerceAtLeast(1) else items.size
        val rows = if (useTwoRows) 2 else 1
        val gap = OndeeTheme.dp(context, if (compact) 5f else 7f)
        val dense = items.size >= 4 && spanH == 1

        var itemIdx = 0
        for (r in 0 until rows) {
            val row =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                }
            for (c in 0 until cols) {
                if (itemIdx >= items.size) break
                val action = items[itemIdx++]
                val tile = ActionTileView(context, compact, dense, action, onActionClick)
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
 * Composable 4x2 Bento ViewGroup laying out heterogeneous Home cards by (x, y, w, h) coordinates in
 * a single measure/layout pass with in-place diff updates.
 */
class BentoPageView(
    context: Context,
    private val onActionClick: (LayoutAction) -> Unit,
    private val onVolumeOp: (String) -> Unit,
    private val onRequestIcon: (String, (Bitmap?) -> Unit) -> Unit,
) : ViewGroup(context) {
    private var cols = 4
    private var rows = 2
    private var compact = true
    private var isPortrait = false
    private var gapPx = OndeeTheme.dp(context, 7f)
    private var padPx = OndeeTheme.dp(context, 8f)
    private var widgets: List<Widget> = emptyList()
    private var lastSignature: List<String> = emptyList()

    fun update(
        widgets: List<Widget>,
        cols: Int,
        rows: Int,
        compact: Boolean,
        isPortrait: Boolean,
    ) {
        val layoutChanged =
            this.cols != cols ||
                this.rows != rows ||
                this.compact != compact ||
                this.isPortrait != isPortrait
        this.cols = cols.coerceAtLeast(1)
        this.rows = rows.coerceAtLeast(1)
        this.compact = compact
        this.isPortrait = isPortrait
        this.widgets = widgets
        gapPx = OndeeTheme.dp(context, if (compact) 7f else 9f)
        padPx = OndeeTheme.dp(context, if (compact) 8f else 12f)

        val signature = widgets.map { w ->
            "${w.id}:${w.kind.wireValue}:${w.x},${w.y},${w.w},${w.h}"
        }
        if (layoutChanged || signature != lastSignature) {
            removeAllViews()
            lastSignature = signature
            for (w in widgets) {
                val card = createCardView(w)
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

    fun tickClocks(now: Date) {
        for (i in 0 until childCount) {
            (getChildAt(i) as? ClockCardView)?.tickClock(now)
        }
    }

    fun wantsSecondTicks(): Boolean {
        for (i in 0 until childCount) {
            if ((getChildAt(i) as? ClockCardView)?.wantsSeconds == true) return true
        }
        return false
    }

    fun applyVolumeState(volume: Int, muted: Boolean, available: Boolean) {
        for (i in 0 until childCount) {
            (getChildAt(i) as? VolumeCardView)?.applyVolumeState(volume, muted, available)
        }
    }

    private fun createCardView(w: Widget): View {
        val narrow = w.w == 1
        val hero = w.w >= 2 && w.h >= 2
        return when (w.kind) {
            WidgetKind.CLOCK -> ClockCardView(context, compact, narrow, tall = w.h >= 2)
            WidgetKind.WEATHER -> WeatherCardView(context, compact, wide = w.w >= 2)
            WidgetKind.STORAGE_RAM -> StorageRamCardView(context, compact, narrow)
            WidgetKind.STATS_QUAD -> StatsQuadCardView(context, compact)
            WidgetKind.HOST -> HostCardView(context, compact)
            WidgetKind.VOLUME -> VolumeCardView(context, compact, onVolumeOp)
            WidgetKind.ACTION_GRID ->
                HomeActionsCardView(context, compact, w.w, w.h, onActionClick, onRequestIcon)
            WidgetKind.METRIC -> MetricCardView(context, compact || narrow)
            WidgetKind.RING -> RingCardView(context, compact, hero, narrow)
            WidgetKind.SPARKLINE -> SparklineCardView(context, compact, hero, narrow)
            WidgetKind.STAT_PAIR -> StatPairCardView(context, compact || narrow)
            WidgetKind.TEXT -> TextCardView(context, compact || narrow)
            WidgetKind.EMPTY -> EmptySlotView(context, compact)
        }
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w, h)
        if (childCount == 0) return

        if (isPortrait) {
            val count = childCount
            val availW = (w - padPx * 2).coerceAtLeast(1)
            val availH = (h - padPx * 2 - gapPx * (count - 1)).coerceAtLeast(1)
            val itemH = availH / count
            val cwSpec = MeasureSpec.makeMeasureSpec(availW, MeasureSpec.EXACTLY)
            val chSpec = MeasureSpec.makeMeasureSpec(itemH, MeasureSpec.EXACTLY)
            for (i in 0 until count) {
                getChildAt(i).measure(cwSpec, chSpec)
            }
            return
        }

        val availW = (w - padPx * 2 - gapPx * (cols - 1)).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (rows - 1)).coerceAtLeast(1)
        val cellW = availW / cols
        val cellH = availH / rows

        for (i in 0 until childCount) {
            val card = widgets.getOrNull(i) ?: continue
            val spanW = card.w.coerceIn(1, cols)
            val spanH = card.h.coerceIn(1, rows)
            val cw = spanW * cellW + (spanW - 1) * gapPx
            val ch = spanH * cellH + (spanH - 1) * gapPx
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
            val count = childCount
            val availW = (w - padPx * 2).coerceAtLeast(1)
            val availH = (h - padPx * 2 - gapPx * (count - 1)).coerceAtLeast(1)
            val itemH = availH / count
            for (i in 0 until count) {
                val cy = padPx + i * (itemH + gapPx)
                getChildAt(i).layout(padPx, cy, padPx + availW, cy + itemH)
            }
            return
        }

        val availW = (w - padPx * 2 - gapPx * (cols - 1)).coerceAtLeast(1)
        val availH = (h - padPx * 2 - gapPx * (rows - 1)).coerceAtLeast(1)
        val cellW = availW / cols
        val cellH = availH / rows

        for (i in 0 until childCount) {
            val card = widgets.getOrNull(i) ?: continue
            val gx = card.x.coerceIn(0, cols - 1)
            val gy = card.y.coerceIn(0, rows - 1)
            val spanW = card.w.coerceIn(1, cols - gx)
            val spanH = card.h.coerceIn(1, rows - gy)
            val cx = padPx + gx * (cellW + gapPx)
            val cy = padPx + gy * (cellH + gapPx)
            val cw = spanW * cellW + (spanW - 1) * gapPx
            val ch = spanH * cellH + (spanH - 1) * gapPx
            getChildAt(i).layout(cx, cy, cx + cw, cy + ch)
        }
    }
}
