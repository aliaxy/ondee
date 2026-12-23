package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.text.style.RelativeSizeSpan
import android.text.style.SuperscriptSpan
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.Widget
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
    private val hero: Boolean = false,
    private val short: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val cardBackground =
        OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
    private val borderlessBackground =
        OndeeTheme.roundedCardDrawable(
            context,
            radiusDp = if (compact) 9f else 11f,
            strokeWidthDp = 0f,
        )
    private val timeView: TextView
    private val dateView: TextView
    private val weatherRow: LinearLayout
    private val weatherIconView: ImageView
    private val weatherIconDrawable = WeatherIconDrawable()
    private val weatherTextView: TextView
    private val weatherStack: LinearLayout
    private val weatherTopView: TextView
    private val weatherBotView: TextView
    private val hostBarView: TextView
    private val subView: TextView
    private val hhFmt = SimpleDateFormat("HH", Locale.getDefault())
    private val mmFmt = SimpleDateFormat("mm", Locale.getDefault())
    private val ssFmt = SimpleDateFormat("ss", Locale.getDefault())
    private val dateFmt = OndeeTheme.localizedShortDateFormat()

    private var heroTypography = true
    private var centeredLayout = false
    private var lastTimeKey = ""

    var wantsSeconds: Boolean = false
        private set

    init {
        orientation = if (short) HORIZONTAL else VERTICAL
        gravity = Gravity.CENTER_VERTICAL
        background = cardBackground
        val padH = OndeeTheme.dp(context, if (short) 9f else if (compact) 11f else 14f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 8f else 10f)
        setPadding(padH, padV, padH, padV)

        timeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short && narrow -> 20f
                        short -> 28f
                        hero && compact -> 60f
                        hero -> 74f
                        narrow -> 25f
                        tall && compact -> 48f
                        tall -> 56f
                        compact -> 38f
                        else -> 46f
                    },
                )
                typeface = Typeface.create("sans-serif-light", Typeface.NORMAL)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
            }
        dateView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                alpha = 0.85f
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (narrow) 10.5f else if (compact) 13f else 14.5f,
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
        val iconPx = OndeeTheme.dp(context, if (tall) 28f else if (narrow) 16f else 22f)
        weatherIconView =
            ImageView(context).apply {
                setImageDrawable(weatherIconDrawable)
            }
        weatherTextView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (tall) 24f else if (narrow) 14f else 20f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
            }
        weatherStack =
            LinearLayout(context).apply {
                orientation = VERTICAL
                visibility = if (narrow) GONE else VISIBLE
            }
        weatherTopView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (tall) 12f else 10.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherBotView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (tall) 11f else 9.5f)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherStack.addView(weatherTopView)
        weatherStack.addView(weatherBotView)

        weatherRow.addView(weatherIconView, LayoutParams(iconPx, iconPx))
        weatherRow.addView(
            weatherTextView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, if (narrow) 4f else 6f)
            },
        )
        weatherRow.addView(
            weatherStack,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 8f)
            },
        )
        hostBarView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 9.5f else 10.5f)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }
        subView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 11.5f)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                visibility = GONE
            }

        if (short) {
            addView(timeView, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            val rightCol =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.END or Gravity.CENTER_VERTICAL
                }
            dateView.gravity = Gravity.END
            dateView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 10.5f)
            weatherRow.gravity = Gravity.END or Gravity.CENTER_VERTICAL
            weatherStack.visibility = GONE
            weatherTextView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
            rightCol.addView(
                dateView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
            rightCol.addView(
                weatherRow,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 1f)
                },
            )
            addView(
                rightCol,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 6f)
                },
            )
        } else {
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
                hostBarView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 5f)
                },
            )
            addView(
                subView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 2f)
                },
            )
        }
        tickClock(Date())
    }

    override fun bind(widget: Widget) {
        wantsSeconds = widget.showSeconds
        val wantCenter = hero && !short
        if (centeredLayout != wantCenter) {
            centeredLayout = wantCenter
            val hGrav = if (wantCenter) Gravity.CENTER_HORIZONTAL else Gravity.START
            gravity = if (wantCenter) Gravity.CENTER else Gravity.CENTER_VERTICAL
            timeView.gravity = hGrav
            if (!short) {
                dateView.gravity = hGrav
                weatherRow.gravity =
                    if (wantCenter) Gravity.CENTER else Gravity.START or Gravity.CENTER_VERTICAL
            }
            hostBarView.gravity = hGrav
            subView.gravity = hGrav
        }
        if (narrow && !short) {
            timeView.setTextSize(TypedValue.COMPLEX_UNIT_SP, if (wantsSeconds) 21f else 25f)
        }
        background = if (widget.borderless) borderlessBackground else cardBackground

        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        timeView.setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)

        val wx = widget.weather
        if (wx != null) {
            weatherRow.visibility = VISIBLE
            weatherIconDrawable.setIcon(wx.icon)
            val tempStr = "${wx.temp.roundToInt()}°"
            if (weatherTextView.text.toString() != tempStr) weatherTextView.text = tempStr
            if (!narrow && !short) {
                weatherStack.visibility = VISIBLE
                val topParts = ArrayList<String>(3)
                if (wx.condition.isNotEmpty()) topParts.add(wx.condition)
                if (wx.city.isNotEmpty()) topParts.add(wx.city)
                if (wx.aqi > 0) topParts.add("AQI ${wx.aqi}")
                val topTxt = topParts.joinToString(" · ")
                if (weatherTopView.text.toString() != topTxt) weatherTopView.text = topTxt
                val feels = context.getString(R.string.weather_feels, wx.feelsLike.roundToInt())
                val botTxt = "↑${wx.hi.roundToInt()}° ↓${wx.lo.roundToInt()}° · $feels"
                if (weatherBotView.text.toString() != botTxt) weatherBotView.text = botTxt
            } else {
                weatherStack.visibility = GONE
            }
        } else {
            weatherRow.visibility = GONE
        }

        if (widget.showHostBar && widget.kvItems.isNotEmpty()) {
            val barTxt = widget.kvItems.joinToString("  ·  ") { "${it.key} ${it.value}" }
            if (hostBarView.text.toString() != barTxt) hostBarView.text = barTxt
            hostBarView.visibility = VISIBLE
        } else {
            hostBarView.visibility = GONE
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
                gravity = if (wide) Gravity.CENTER_VERTICAL else Gravity.CENTER
            }
        val iconPx = OndeeTheme.dp(context, if (wide) 34f else 24f)
        iconView =
            ImageView(context).apply {
                setImageDrawable(iconDrawable)
            }
        tempView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (wide) 34f else 24f)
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
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (!wide) 9.5f else if (compact) 10.5f else 12f,
                )
                fontFeatureSettings = "tnum"
                gravity = if (wide) Gravity.START else Gravity.CENTER_HORIZONTAL
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        addView(detailView, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }

    override fun bind(widget: Widget) {
        val wx = widget.weather
        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        tempView.setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)
        if (wx == null) {
            titleView.text = widget.label.ifEmpty { "WEATHER" }
            condView.visibility = GONE
            tempView.text = "—"
            tempView.setTextColor(OndeeTheme.TEXT_DIM)
            iconView.visibility = GONE
            detailView.setTextColor(OndeeTheme.TEXT_DIM)
            detailView.text = context.getString(R.string.weather_unconfigured)
            detailView.visibility = VISIBLE
            return
        }
        iconView.visibility = VISIBLE
        iconDrawable.setIcon(wx.icon)
        titleView.text = widget.label.ifEmpty { wx.city.ifEmpty { "WEATHER" } }
        val unitSym = if (wx.unit == "f") "°F" else "°C"
        val tempText = "${wx.temp.roundToInt()}$unitSym"
        if (tempView.text.toString() != tempText) tempView.text = tempText
        detailView.setTextColor(OndeeTheme.TEXT_SECONDARY)
        if (wide) {
            condView.visibility = if (wx.condition.isEmpty()) GONE else VISIBLE
            if (condView.text.toString() != wx.condition) condView.text = wx.condition
            val feels = context.getString(R.string.weather_feels, wx.feelsLike.roundToInt())
            val det = "${wx.lo.roundToInt()}° / ${wx.hi.roundToInt()}° · $feels"
            detailView.visibility = VISIBLE
            if (detailView.text.toString() != det) detailView.text = det
        } else {
            condView.visibility = GONE
            val range = "${wx.lo.roundToInt()}°/${wx.hi.roundToInt()}°"
            val det = if (wx.condition.isNotEmpty()) "${wx.condition} · $range" else range
            detailView.visibility = VISIBLE
            if (detailView.text.toString() != det) detailView.text = det
        }
    }
}

/** PhoneBox-style 2x2 rounded glass capsule hardware summary card (CPU / GPU / RAM / NET). */
class StatsQuadCardView(
    context: Context,
    private val compact: Boolean,
    private val narrow: Boolean = false,
    private val short: Boolean = false,
    private val tall: Boolean = false,
    private val hero: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val titleView: TextView
    private val cellLabels = ArrayList<TextView>(4)
    private val cellValues = ArrayList<TextView>(4)
    private val cellSubs = ArrayList<TextView>(4)
    private val cellBars = ArrayList<MetricProgressBar>(4)
    private val cells = ArrayList<LinearLayout>(4)

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val pad =
            OndeeTheme.dp(context, if (short) 5f else if (narrow) 6f else if (compact) 7f else 9f)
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

        val gap = OndeeTheme.dp(context, if (short || narrow) 4f else if (compact) 5f else 6f)
        val rowCount = if (short) 1 else 2
        val colCount = if (short) 4 else 2
        val stackCell = narrow || short
        for (rowIdx in 0 until rowCount) {
            val row =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                }
            for (colIdx in 0 until colCount) {
                val cell =
                    LinearLayout(context).apply {
                        orientation = VERTICAL
                        gravity = Gravity.CENTER_VERTICAL
                        background =
                            OndeeTheme.roundedCardDrawable(
                                context = context,
                                fillColor = OndeeTheme.SURFACE_ELEVATED,
                                strokeColor = OndeeTheme.BORDER,
                                radiusDp = if (short) 8f else 11f,
                                strokeWidthDp = 0.8f,
                            )
                        val cpH =
                            OndeeTheme.dp(
                                context,
                                if (short || narrow) 5f else if (compact) 8f else 10f,
                            )
                        val cpV = OndeeTheme.dp(context, if (short || narrow) 3f else 5f)
                        setPadding(cpH, cpV, cpH, cpV)
                    }
                val topRow =
                    LinearLayout(context).apply {
                        orientation = if (stackCell) VERTICAL else HORIZONTAL
                        gravity = if (stackCell) Gravity.START else Gravity.CENTER_VERTICAL
                    }
                val lbl =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_SECONDARY)
                        setTextSize(
                            TypedValue.COMPLEX_UNIT_SP,
                            when {
                                stackCell -> 8.5f
                                hero -> 13f
                                tall -> 12f
                                compact -> 10.5f
                                else -> 11.5f
                            },
                        )
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        includeFontPadding = false
                        maxLines = 1
                    }
                val value =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_PRIMARY)
                        setTextSize(
                            TypedValue.COMPLEX_UNIT_SP,
                            when {
                                stackCell -> 12f
                                hero -> 24f
                                tall -> 19f
                                compact -> 14f
                                else -> 16f
                            },
                        )
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        fontFeatureSettings = "tnum"
                        includeFontPadding = false
                        gravity = if (stackCell) Gravity.START else Gravity.END
                        maxLines = 1
                        ellipsize = TextUtils.TruncateAt.END
                    }
                val sub =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_DIM)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, if (stackCell) 7.5f else 8.5f)
                        fontFeatureSettings = "tnum"
                        includeFontPadding = false
                        maxLines = 1
                        ellipsize = TextUtils.TruncateAt.END
                        visibility = GONE
                    }
                val bar = MetricProgressBar(context)

                if (stackCell) {
                    topRow.addView(lbl)
                    topRow.addView(
                        value,
                        LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                            topMargin = OndeeTheme.dp(context, 1.5f)
                        },
                    )
                } else {
                    topRow.addView(lbl)
                    topRow.addView(value, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
                }
                cell.addView(
                    topRow,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
                )
                cell.addView(
                    sub,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                        topMargin = OndeeTheme.dp(context, 1.5f)
                    },
                )
                cell.addView(
                    bar,
                    LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 2.5f)).apply {
                        topMargin = OndeeTheme.dp(context, 3.5f)
                    },
                )
                row.addView(
                    cell,
                    LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                        if (colIdx > 0) leftMargin = gap
                    },
                )
                cells.add(cell)
                cellLabels.add(lbl)
                cellValues.add(value)
                cellSubs.add(sub)
                cellBars.add(bar)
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
        if (!short && widget.label.isNotEmpty()) {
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
                val showSub = !narrow && !short && tile.sub.isNotEmpty()
                cellSubs[i].visibility = if (showSub) VISIBLE else GONE
                if (showSub && cellSubs[i].text.toString() != tile.sub) cellSubs[i].text = tile.sub
                val semantic = OndeeTheme.parseColorOrNull(tile.color)
                val accent = semantic ?: OndeeTheme.levelColor(tile.level)
                cellLabels[i].setTextColor(semantic ?: OndeeTheme.TEXT_SECONDARY)
                val valCol =
                    if (tile.level == dev.ondee.panel.protocol.MetricLevel.OK) {
                        OndeeTheme.TEXT_PRIMARY
                    } else {
                        OndeeTheme.levelColor(tile.level)
                    }
                cellValues[i].setTextColor(valCol)
                val prog = tile.progress
                if (prog != null) {
                    cellBars[i].visibility = VISIBLE
                    cellBars[i].setProgress(prog.coerceAtLeast(0.05f), accent)
                } else {
                    cellBars[i].visibility = VISIBLE
                    cellBars[i].setProgress(0.32f, accent)
                }
            } else {
                cells[i].visibility = INVISIBLE
            }
        }
    }
}

/**
 * Fastfetch-style PC identity card with OS/Battery pills and user-selectable 1–2 column KV grid.
 */
class HostCardView(
    context: Context,
    private val compact: Boolean,
    private val narrow: Boolean = false,
    private val short: Boolean = false,
    private val tall: Boolean = false,
    private val hero: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val osView: TextView
    private val nameView: TextView
    private val batPillView: TextView
    private val kvContainer: LinearLayout
    private var lastKvSig = ""

    init {
        orientation = if (short) HORIZONTAL else VERTICAL
        if (short) gravity = Gravity.CENTER_VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH =
            OndeeTheme.dp(
                context,
                when {
                    short || narrow -> 8f
                    hero -> 16f
                    tall -> 13f
                    compact -> 10f
                    else -> 13f
                },
            )
        val padV =
            OndeeTheme.dp(
                context,
                when {
                    short -> 4f
                    hero -> 12f
                    tall -> 10f
                    narrow -> 6f
                    compact -> 7f
                    else -> 9f
                },
            )
        setPadding(padH, padV, padH, padV)

        val head =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        labelView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        narrow -> 10f
                        hero -> 12.5f
                        tall -> 11.5f
                        compact -> 11f
                        else -> 12f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
            }
        osView =
            TextView(context).apply {
                setTextColor(OndeeTheme.ACCENT_MOON)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (hero) 11f else if (tall) 10f else if (narrow) 8.5f else 9.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                background = OndeeTheme.tintedPillDrawable(context, OndeeTheme.ACCENT_SKY)
                val bh = OndeeTheme.dp(context, if (hero) 8f else 6f)
                val bv = OndeeTheme.dp(context, if (hero) 2.5f else 1.5f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        val titleRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        nameView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        hero -> 23f
                        tall -> 18.5f
                        narrow -> 13.5f
                        compact -> 15.5f
                        else -> 17.5f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        batPillView =
            TextView(context).apply {
                setTextColor(OndeeTheme.SEMANTIC_CPU)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (hero) 11f else if (tall) 10f else if (narrow) 8.5f else 9.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                background = OndeeTheme.tintedPillDrawable(context, OndeeTheme.SEMANTIC_CPU)
                val bh = OndeeTheme.dp(context, if (hero) 7.5f else 5.5f)
                val bv = OndeeTheme.dp(context, if (hero) 2.5f else 1.5f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                visibility = GONE
            }
        if (short) {
            kvContainer =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            nameView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
            addView(nameView, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            addView(
                kvContainer,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 8f)
                },
            )
            addView(
                batPillView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 6f)
                },
            )
            addView(
                osView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 4f)
                },
            )
        } else {
            head.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            head.addView(
                osView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 4f)
                },
            )
            addView(head, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            titleRow.addView(nameView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            titleRow.addView(
                batPillView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 6f)
                },
            )
            addView(
                titleRow,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 3f)
                },
            )

            kvContainer =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            addView(
                kvContainer,
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                    topMargin = OndeeTheme.dp(context, 4f)
                },
            )
        }
    }

    override fun bind(widget: Widget) {
        if (labelView.text.toString() != widget.label) labelView.text = widget.label
        val showOs = widget.sub.isNotEmpty() && (!short || widget.badge.isEmpty())
        osView.visibility = if (showOs) VISIBLE else GONE
        val osDisplay = compactHostText(widget.sub, tight = narrow || short)
        if (osView.text.toString() != osDisplay) osView.text = osDisplay
        if (nameView.text.toString() != widget.value) nameView.text = widget.value
        batPillView.visibility = if (widget.badge.isEmpty()) GONE else VISIBLE
        if (widget.badge.isNotEmpty() && batPillView.text.toString() != widget.badge) {
            batPillView.text = widget.badge
        }

        val items =
            if (widget.kvItems.isNotEmpty()) {
                widget.kvItems
            } else {
                listOfNotNull(
                    widget.aLabel
                        .takeIf { it.isNotEmpty() }
                        ?.let {
                            dev.ondee.panel.protocol.KVItem(it, widget.aValue, "#38BDF8")
                        },
                    widget.bLabel
                        .takeIf { it.isNotEmpty() }
                        ?.let {
                            dev.ondee.panel.protocol.KVItem(it, widget.bValue, "#34D399")
                        },
                )
            }
        val maxShow =
            when {
                short -> if (narrow) 1 else 3
                tall || hero -> 12
                narrow -> 4
                else -> 6
            }
        val visible = items.take(maxShow)
        val sig = visible.joinToString("|") { "${it.key}=${it.value}" }
        if (sig == lastKvSig) return
        lastKvSig = sig

        kvContainer.removeAllViews()
        if (short) {
            for ((idx, kv) in visible.withIndex()) {
                kvContainer.addView(
                    buildKvCell(kv, tight = true),
                    LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                        if (idx > 0) leftMargin = OndeeTheme.dp(context, 6f)
                    },
                )
            }
        } else {
            renderKvGrid(visible)
        }
    }

    private fun renderKvGrid(visible: List<dev.ondee.panel.protocol.KVItem>) {
        val cols = if (narrow || visible.size <= 4) 1 else 2
        val rowCount = (visible.size + cols - 1) / cols
        val tight = narrow || (!hero && cols == 2)
        val colGap = OndeeTheme.dp(context, if (hero) 18f else if (tall) 12f else 8f)
        for (r in 0 until rowCount) {
            val row =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            for (c in 0 until cols) {
                val cell = buildKvCell(visible.getOrNull(r * cols + c), tight = tight)
                row.addView(
                    cell,
                    LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                        if (c > 0) leftMargin = colGap
                    },
                )
            }
            kvContainer.addView(row, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        }
    }

    private fun buildKvCell(item: dev.ondee.panel.protocol.KVItem?, tight: Boolean): LinearLayout {
        val cell =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        if (item == null) return cell
        val kColor = OndeeTheme.parseColorOrDefault(item.color, OndeeTheme.ACCENT_SKY)
        val keySp =
            when {
                hero -> 12f
                tall -> 10.5f
                narrow -> 8.5f
                else -> 9.5f
            }
        val valSp =
            when {
                hero -> 13.5f
                tall -> 12f
                narrow -> 9.5f
                else -> 10.5f
            }
        val kView =
            TextView(context).apply {
                text = item.key
                setTextColor(kColor)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, keySp)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                minWidth = OndeeTheme.dp(context, if (hero) 40f else if (tall) 35f else 30f)
                maxLines = 1
            }
        val vView =
            TextView(context).apply {
                text = compactHostText(item.value, tight = tight)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                alpha = 0.9f
                setTextSize(TypedValue.COMPLEX_UNIT_SP, valSp)
                fontFeatureSettings = "tnum"
                maxLines = if (tall || hero) 2 else 1
                ellipsize = TextUtils.TruncateAt.END
            }
        cell.addView(kView)
        cell.addView(
            vView,
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, if (hero) 6f else 4f)
            },
        )
        return cell
    }

    private fun compactHostText(raw: String, tight: Boolean): String {
        val s = raw.trim()
        if (s.isEmpty() || !tight) return s
        return s.replace("(R)", "")
            .replace("(TM)", "")
            .replace("Intel Core ", "")
            .replace("AMD Ryzen ", "Ryzen ")
            .replace("NVIDIA GeForce ", "")
            .replace("AMD Radeon ", "Radeon ")
            .replace("Microsoft Windows ", "Win ")
            .replace("Windows ", "Win ")
            .replace(" Processor", "")
            .replace(" · arm64", "")
            .replace(" · amd64", "")
            .replace("  ", " ")
            .trim()
    }
}

/**
 * Pure-button Control-Center system volume card with clean visual pill progress bar (no swipe
 * hijacking) and tactile "- 5 / Mute / + 5" buttons.
 */
class VolumeCardView(
    context: Context,
    private val compact: Boolean,
    private val onVolumeOp: (String) -> Unit,
    private val short: Boolean = false,
    private val tall: Boolean = false,
    private val hero: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val labelView: TextView
    private val statusView: TextView
    private val slider: VolumeSliderView
    private val minusBtn: TextView
    private val plusBtn: TextView
    private val muteIcon: ImageView
    private val muteBtn: FrameLayout
    private var muteNormalBg: Drawable =
        OndeeTheme.glassTileDrawable(context, accentColor = null, pressed = false, radiusDp = 8f)
    private var accentColor: Int = OndeeTheme.ACCENT_SKY

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 12f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 7f else 9f)
        setPadding(padH, padV, padH, padV)

        labelView =
            TextView(context).apply {
                text = "VOLUME"
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
            }
        statusView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short -> 11.5f
                        hero -> 42f
                        tall -> 32f
                        compact -> 21f
                        else -> 25f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                gravity = Gravity.END
                maxLines = 1
            }
        slider = VolumeSliderView(context)

        val gap = OndeeTheme.dp(context, 6f)
        minusBtn = createTextButton(context, if (short) "−" else "− 5") { onVolumeOp("down") }
        muteIcon =
            ImageView(context).apply {
                scaleType = ImageView.ScaleType.FIT_CENTER
            }
        muteBtn = createFrameButton(context, muteIcon) { onVolumeOp("mute_toggle") }
        plusBtn = createTextButton(context, if (short) "+" else "+ 5") { onVolumeOp("up") }

        if (short) {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            val btnSz = OndeeTheme.dp(context, 28f)
            val sGap = OndeeTheme.dp(context, 5f)
            addView(muteBtn, LayoutParams(btnSz, btnSz))
            addView(
                slider,
                LayoutParams(0, OndeeTheme.dp(context, 18f), 1f).apply {
                    leftMargin = sGap
                    rightMargin = sGap
                },
            )
            addView(minusBtn, LayoutParams(btnSz, btnSz))
            addView(
                plusBtn,
                LayoutParams(btnSz, btnSz).apply {
                    leftMargin = OndeeTheme.dp(context, 4f)
                },
            )
        } else {
            val head =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            head.addView(labelView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            head.addView(
                statusView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            addView(head, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            addView(
                slider,
                LayoutParams(
                        LayoutParams.MATCH_PARENT,
                        OndeeTheme.dp(context, if (compact) 12f else 14f),
                    )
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
            setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 13.5f else 15.5f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            fontFeatureSettings = "tnum"
            gravity = Gravity.CENTER
            background = normalBg
            isClickable = true
            setOnClickListener { onClick() }
            setOnTouchListener { v, ev ->
                if (!v.isEnabled) return@setOnTouchListener false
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
        val iconPx = OndeeTheme.dp(context, if (compact) 16f else 20f)
        val pressedBg =
            OndeeTheme.glassTileDrawable(
                context,
                accentColor = OndeeTheme.LEVEL_WARN,
                pressed = true,
                radiusDp = 8f,
            )
        return FrameLayout(context).apply {
            background = muteNormalBg
            isClickable = true
            addView(iconView, FrameLayout.LayoutParams(iconPx, iconPx, Gravity.CENTER))
            setOnClickListener { onClick() }
            setOnTouchListener { v, ev ->
                if (!v.isEnabled) return@setOnTouchListener false
                when (ev.actionMasked) {
                    MotionEvent.ACTION_DOWN -> {
                        v.background = pressedBg
                        v.scaleX = 0.96f
                        v.scaleY = 0.96f
                    }
                    MotionEvent.ACTION_UP,
                    MotionEvent.ACTION_CANCEL -> {
                        v.background = muteNormalBg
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
        val btnAlpha = if (available) 1f else 0.38f
        minusBtn.isEnabled = available
        muteBtn.isEnabled = available
        plusBtn.isEnabled = available
        slider.isEnabled = available
        minusBtn.alpha = btnAlpha
        muteBtn.alpha = btnAlpha
        plusBtn.alpha = btnAlpha
        slider.alpha = btnAlpha
        if (!available) {
            val na = context.getString(R.string.volume_unavailable)
            statusView.text = na
            statusView.setTextColor(OndeeTheme.TEXT_DIM)
            slider.setVolumeState(0, OndeeTheme.TEXT_DIM, if (short) na else "")
            muteIcon.setImageDrawable(SystemIconDrawable("mute_toggle", OndeeTheme.TEXT_DIM))
            return
        }
        val statusText = if (muted) context.getString(R.string.volume_muted) else "$clamped%"
        if (statusView.text.toString() != statusText) statusView.text = statusText
        statusView.setTextColor(if (muted) OndeeTheme.LEVEL_WARN else OndeeTheme.TEXT_PRIMARY)
        val barColor = if (muted) OndeeTheme.LEVEL_WARN else accentColor
        slider.setVolumeState(clamped, barColor, if (short) statusText else "")
        muteIcon.setImageDrawable(
            SystemIconDrawable(
                if (muted) "mute_toggle" else "volume_up",
                if (muted) OndeeTheme.LEVEL_WARN else OndeeTheme.TEXT_PRIMARY,
            )
        )
        muteNormalBg =
            OndeeTheme.glassTileDrawable(
                context = context,
                accentColor = if (muted) OndeeTheme.LEVEL_WARN else null,
                pressed = false,
                radiusDp = 8f,
            )
        muteBtn.background = muteNormalBg
    }
}
