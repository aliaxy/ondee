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
import android.view.View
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
        OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
    private val borderlessBackground =
        OndeeTheme.glassCardDrawable(
            context,
            radiusDp = if (compact) 13f else 14f,
            borderless = true,
        )
    private val balancedMode = !short && !narrow && !hero
    private val timeView: TextView
    private val dateView: TextView
    private val weatherRow: LinearLayout
    private val weatherIconView: ImageView
    private val weatherIconDrawable = WeatherIconDrawable()
    private val weatherTextView: TextView
    private val weatherStack: LinearLayout
    private val weatherTopView: TextView
    private val weatherBotView: TextView
    private val aqiBadgeView: TextView
    private val bottomBarRow: LinearLayout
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
        val padH = OndeeTheme.dp(context, if (short) 10f else if (compact) 12f else 15f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 9f else 11f)
        setPadding(padH, padV, padH, padV)

        timeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        short && narrow -> 20f
                        short -> 25f
                        hero && compact -> 58f
                        hero -> 72f
                        narrow -> 26f
                        tall && compact -> 48f
                        tall -> 56f
                        compact -> 42f
                        else -> 48f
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
                    if (narrow) 10.5f else if (compact) 12f else 13.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherRow =
            LinearLayout(context).apply {
                orientation = if (balancedMode) VERTICAL else HORIZONTAL
                gravity = if (balancedMode) Gravity.END or Gravity.TOP else Gravity.CENTER_VERTICAL
                visibility = GONE
            }
        val iconPx =
            OndeeTheme.dp(
                context,
                when {
                    tall && !balancedMode -> 28f
                    balancedMode -> 26f
                    narrow -> 16f
                    else -> 22f
                },
            )
        weatherIconView =
            ImageView(context).apply {
                setImageDrawable(weatherIconDrawable)
            }
        weatherTextView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        balancedMode -> 28f
                        tall -> 24f
                        narrow -> 14f
                        else -> 20f
                    },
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
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (balancedMode) 12f else if (tall) 12f else 11f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
                gravity = if (balancedMode) Gravity.END else Gravity.START
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherBotView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (tall) 11.5f else 11f)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        aqiBadgeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.BADGE_TEXT)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 9.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                background = OndeeTheme.pillBadgeDrawable(context)
                val bh = OndeeTheme.dp(context, 7f)
                val bv = OndeeTheme.dp(context, 2f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                visibility = GONE
            }
        bottomBarRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                visibility = GONE
            }
        if (balancedMode) {
            val tempRow =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.END or Gravity.CENTER_VERTICAL
                }
            tempRow.addView(weatherIconView, LayoutParams(iconPx, iconPx))
            tempRow.addView(
                weatherTextView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 5f)
                },
            )
            weatherRow.addView(
                tempRow,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            weatherRow.addView(
                weatherTopView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 3f)
                },
            )
            bottomBarRow.addView(weatherBotView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            bottomBarRow.addView(
                aqiBadgeView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 6f)
                },
            )
        } else {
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
        }
        hostBarView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10f else 11f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                if (hero) {
                    background = OndeeTheme.glassPillDrawable(context, 999f)
                    val ph = OndeeTheme.dp(context, 11f)
                    val pv = OndeeTheme.dp(context, 3.5f)
                    setPadding(ph, pv, ph, pv)
                }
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
            weatherTextView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f)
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
        } else if (balancedMode) {
            val topSplit =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.TOP
                }
            val leftCol = LinearLayout(context).apply { orientation = VERTICAL }
            leftCol.addView(
                timeView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            leftCol.addView(
                dateView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 5f)
                },
            )
            topSplit.addView(leftCol, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            topSplit.addView(
                weatherRow,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 8f)
                },
            )
            addView(topSplit, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            addView(View(context), LayoutParams(1, 0, 1f))
            addView(
                bottomBarRow,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
            addView(
                hostBarView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 4f)
                },
            )
            addView(
                subView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 2f)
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
                LayoutParams(
                        if (hero) LayoutParams.WRAP_CONTENT else LayoutParams.MATCH_PARENT,
                        LayoutParams.WRAP_CONTENT,
                    )
                    .apply {
                        if (hero) gravity = Gravity.CENTER_HORIZONTAL
                        topMargin = OndeeTheme.dp(context, if (hero) 10f else 5f)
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
            if (!short && !balancedMode) {
                dateView.gravity = hGrav
                weatherRow.gravity =
                    if (wantCenter) Gravity.CENTER else Gravity.START or Gravity.CENTER_VERTICAL
            }
            hostBarView.gravity = hGrav
            subView.gravity = hGrav
        }
        if (narrow && !short) {
            timeView.setTextSize(TypedValue.COMPLEX_UNIT_SP, if (wantsSeconds) 21f else 26f)
        }
        background = if (widget.borderless) borderlessBackground else cardBackground

        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        timeView.setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)

        bindWeather(widget.weather)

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
        lastTimeKey = ""
        tickClock(Date())
    }

    private fun bindWeather(wx: dev.ondee.panel.protocol.WeatherInfo?) {
        if (wx == null) {
            weatherRow.visibility = GONE
            bottomBarRow.visibility = GONE
            return
        }
        weatherRow.visibility = VISIBLE
        weatherIconDrawable.setIcon(wx.icon)
        val tempStr = "${wx.temp.roundToInt()}°"
        if (weatherTextView.text.toString() != tempStr) weatherTextView.text = tempStr
        if (balancedMode) {
            bindBalancedWeather(wx)
        } else if (!narrow && !short) {
            weatherStack.visibility = VISIBLE
            val topParts = ArrayList<String>(3)
            val condTxt = localizeWeatherCondition(wx.condition, wx.icon)
            if (condTxt.isNotEmpty()) topParts.add(condTxt)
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
    }

    private fun bindBalancedWeather(wx: dev.ondee.panel.protocol.WeatherInfo) {
        val topParts = ArrayList<String>(2)
        val condTxt = localizeWeatherCondition(wx.condition, wx.icon)
        if (condTxt.isNotEmpty()) topParts.add(condTxt)
        if (wx.city.isNotEmpty()) topParts.add(wx.city)
        val topTxt = topParts.joinToString(" · ")
        if (weatherTopView.text.toString() != topTxt) weatherTopView.text = topTxt
        val feels = context.getString(R.string.weather_feels, wx.feelsLike.roundToInt())
        val botTxt = "$feels · ↑${wx.hi.roundToInt()}° ↓${wx.lo.roundToInt()}°"
        if (weatherBotView.text.toString() != botTxt) weatherBotView.text = botTxt
        if (wx.aqi > 0) {
            val locAqi = localizeAqiLabel(wx.aqiLabel, compact = true)
            val aqiTxt = if (locAqi.isNotEmpty()) "AQI ${wx.aqi} $locAqi" else "AQI ${wx.aqi}"
            if (aqiBadgeView.text.toString() != aqiTxt) aqiBadgeView.text = aqiTxt
            aqiBadgeView.visibility = VISIBLE
        } else {
            aqiBadgeView.visibility = GONE
        }
        bottomBarRow.visibility = VISIBLE
    }

    fun tickClock(now: Date) {
        val hh = hhFmt.format(now)
        val mm = mmFmt.format(now)
        val ss = if (wantsSeconds) ssFmt.format(now) else ""
        val key = "$hh:$mm:$ss:$heroTypography:${timeView.currentTextColor}"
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
            ForegroundColorSpan(OndeeTheme.withAlpha(timeView.currentTextColor, 0x7A)),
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
                RelativeSizeSpan(0.38f),
                secStart,
                sb.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
            sb.setSpan(
                ForegroundColorSpan(OndeeTheme.ACCENT_MOON),
                secStart,
                sb.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
        }
        return sb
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
    private val cellDots = ArrayList<View>(4)
    private val cellLabels = ArrayList<TextView>(4)
    private val cellValues = ArrayList<TextView>(4)
    private val cellSubs = ArrayList<TextView>(4)
    private val cellBars = ArrayList<MetricProgressBar>(4)
    private val cells = ArrayList<LinearLayout>(4)

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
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

        val gap = OndeeTheme.dp(context, if (short || narrow) 4f else if (compact) 5.5f else 6.5f)
        val rowCount = if (short) 1 else 2
        val colCount = if (short) 4 else 2
        val stackCell = narrow || short
        val dotSize = OndeeTheme.dp(context, if (stackCell) 4.5f else 5.5f)
        for (rowIdx in 0 until rowCount) {
            val row = LinearLayout(context).apply { orientation = HORIZONTAL }
            for (colIdx in 0 until colCount) {
                val cell =
                    LinearLayout(context).apply {
                        orientation = VERTICAL
                        gravity = Gravity.CENTER_VERTICAL
                        background =
                            OndeeTheme.subTileDrawable(context, radiusDp = if (short) 8f else 10f)
                        val cpH =
                            OndeeTheme.dp(
                                context,
                                if (short || narrow) 5.5f else if (compact) 8.5f else 10f,
                            )
                        val cpV = OndeeTheme.dp(context, if (short || narrow) 3.5f else 6f)
                        setPadding(cpH, cpV, cpH, cpV)
                    }
                val topRow =
                    LinearLayout(context).apply {
                        orientation = if (stackCell) VERTICAL else HORIZONTAL
                        gravity = if (stackCell) Gravity.START else Gravity.CENTER_VERTICAL
                    }
                val dot =
                    View(context).apply {
                        background = OndeeTheme.circleDrawable(OndeeTheme.ACCENT_MOON)
                    }
                val lbl =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_SECONDARY)
                        setTextSize(
                            TypedValue.COMPLEX_UNIT_SP,
                            when {
                                stackCell -> 8.5f
                                hero -> 12.5f
                                tall -> 11.5f
                                compact -> 9.5f
                                else -> 11f
                            },
                        )
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        includeFontPadding = false
                        maxLines = 1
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
                val value =
                    TextView(context).apply {
                        setTextColor(OndeeTheme.TEXT_PRIMARY)
                        setTextSize(
                            TypedValue.COMPLEX_UNIT_SP,
                            when {
                                stackCell -> 12.5f
                                hero -> 24f
                                tall -> 19f
                                compact -> 15.5f
                                else -> 17f
                            },
                        )
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        fontFeatureSettings = "tnum"
                        includeFontPadding = false
                        gravity = if (stackCell) Gravity.START else Gravity.END
                        maxLines = 1
                        ellipsize = TextUtils.TruncateAt.END
                    }
                val bar = MetricProgressBar(context)

                if (stackCell) {
                    val lblLine =
                        LinearLayout(context).apply {
                            orientation = HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                            addView(dot, LayoutParams(dotSize, dotSize))
                            addView(
                                lbl,
                                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT)
                                    .apply {
                                        leftMargin = OndeeTheme.dp(context, 3.5f)
                                    },
                            )
                        }
                    topRow.addView(lblLine)
                    topRow.addView(
                        value,
                        LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                            topMargin = OndeeTheme.dp(context, 1.5f)
                        },
                    )
                } else {
                    topRow.addView(dot, LayoutParams(dotSize, dotSize))
                    topRow.addView(
                        lbl,
                        LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                            leftMargin = OndeeTheme.dp(context, 4f)
                        },
                    )
                    topRow.addView(
                        sub,
                        LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                            leftMargin = OndeeTheme.dp(context, 4f)
                            rightMargin = OndeeTheme.dp(context, 4f)
                        },
                    )
                    topRow.addView(
                        value,
                        LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
                    )
                }
                cell.addView(
                    topRow,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
                )
                cell.addView(
                    bar,
                    LayoutParams(
                            LayoutParams.MATCH_PARENT,
                            OndeeTheme.dp(context, if (stackCell) 3.5f else 5f),
                        )
                        .apply {
                            topMargin = OndeeTheme.dp(context, if (stackCell) 3.5f else 6f)
                        },
                )
                row.addView(
                    cell,
                    LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                        if (colIdx > 0) leftMargin = gap
                    },
                )
                cells.add(cell)
                cellDots.add(dot)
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
                val subTxt =
                    if (!showSub) {
                        ""
                    } else if (!hero && !tall && tile.sub.contains("/")) {
                        "${tile.sub.substringBefore("/").trim()}G"
                    } else {
                        tile.sub
                    }
                cellSubs[i].visibility = if (narrow || short) GONE else VISIBLE
                if (cellSubs[i].text.toString() != subTxt) cellSubs[i].text = subTxt
                val semantic = OndeeTheme.parseColorOrNull(tile.color)
                val accent = semantic ?: OndeeTheme.levelColor(tile.level)
                cellDots[i].background = OndeeTheme.circleDrawable(accent)
                cellLabels[i].setTextColor(semantic ?: OndeeTheme.TEXT_SECONDARY)
                val valCol =
                    if (tile.level == dev.ondee.panel.protocol.MetricLevel.OK) {
                        OndeeTheme.TEXT_PRIMARY
                    } else {
                        OndeeTheme.levelColor(tile.level)
                    }
                cellValues[i].setTextColor(valCol)
                val prog = tile.progress
                cellBars[i].visibility = VISIBLE
                cellBars[i].setProgress((prog ?: 0.32f).coerceAtLeast(0.05f), accent)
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
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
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
            head.addView(nameView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            head.addView(
                osView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 5f)
                },
            )
            head.addView(
                batPillView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 4f)
                },
            )
            addView(head, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

            kvContainer =
                LinearLayout(context).apply {
                    orientation = if (hero || tall) HORIZONTAL else VERTICAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            addView(
                kvContainer,
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                    topMargin = OndeeTheme.dp(context, if (hero) 8f else 5f)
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
        val tight = narrow || (!hero && cols == 2)
        if ((hero || tall) && cols == 2) {
            val mid = (visible.size + 1) / 2
            val leftItems = visible.subList(0, mid)
            val rightItems = visible.subList(mid, visible.size)
            val trayGap = OndeeTheme.dp(context, if (hero) 10f else 7f)
            kvContainer.addView(
                buildKvTray(leftItems, tight = tight),
                LayoutParams(0, LayoutParams.MATCH_PARENT, 1f),
            )
            kvContainer.addView(
                buildKvTray(rightItems, tight = tight),
                LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply { leftMargin = trayGap },
            )
            return
        }
        val rowCount = (visible.size + cols - 1) / cols
        val colGap = OndeeTheme.dp(context, if (tall) 12f else 10f)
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
            if (r < rowCount - 1) {
                kvContainer.addView(
                    View(context).apply { setBackgroundColor(OndeeTheme.TRACK) },
                    LayoutParams(LayoutParams.MATCH_PARENT, 1),
                )
            }
        }
    }

    private fun buildKvTray(
        items: List<dev.ondee.panel.protocol.KVItem>,
        tight: Boolean,
    ): LinearLayout {
        val tray =
            LinearLayout(context).apply {
                orientation = VERTICAL
                background = OndeeTheme.subTileDrawable(context, radiusDp = 10f)
                val ph = OndeeTheme.dp(context, if (hero) 10f else 8f)
                val pv = OndeeTheme.dp(context, if (hero) 6f else 4f)
                setPadding(ph, pv, ph, pv)
            }
        for ((idx, item) in items.withIndex()) {
            tray.addView(
                buildKvCell(item, tight = tight),
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f),
            )
            if (idx < items.lastIndex) {
                tray.addView(
                    View(context).apply { setBackgroundColor(OndeeTheme.TRACK) },
                    LayoutParams(LayoutParams.MATCH_PARENT, 1),
                )
            }
        }
        return tray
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
                hero -> 11f
                tall -> 10f
                narrow -> 8.5f
                else -> 9f
            }
        val valSp =
            when {
                hero -> 12f
                tall -> 11f
                narrow -> 9.5f
                else -> 10f
            }
        val dotSz = OndeeTheme.dp(context, if (hero) 5f else 4.5f)
        val dot = View(context).apply { background = OndeeTheme.circleDrawable(kColor) }
        val kView =
            TextView(context).apply {
                text = item.key
                setTextColor(kColor)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, keySp)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
            }
        val vView =
            TextView(context).apply {
                text = compactHostText(item.value, tight = tight)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, valSp)
                fontFeatureSettings = "tnum"
                gravity = Gravity.END
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        cell.addView(dot, LayoutParams(dotSz, dotSz))
        cell.addView(
            kView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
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
    private var muteNormalBg: Drawable = OndeeTheme.glassPillDrawable(context, radiusDp = 999f)
    private var accentColor: Int = OndeeTheme.ACCENT_SKY

    init {
        orientation = VERTICAL
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
        val padH = OndeeTheme.dp(context, if (compact) 11f else 13f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 9f else 11f)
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
                        short -> 12f
                        hero -> 44f
                        tall -> 34f
                        compact -> 26f
                        else -> 30f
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
        val normalBg = OndeeTheme.glassPillDrawable(context, radiusDp = 999f)
        val pressedBg =
            OndeeTheme.glassPillDrawable(
                context,
                radiusDp = 999f,
                accentColor = OndeeTheme.ACCENT_MOON,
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
            OndeeTheme.glassPillDrawable(
                context,
                radiusDp = 999f,
                accentColor = OndeeTheme.LEVEL_WARN,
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
            OndeeTheme.glassPillDrawable(
                context = context,
                radiusDp = 999f,
                accentColor = if (muted) OndeeTheme.LEVEL_WARN else null,
            )
        muteBtn.background = muteNormalBg
    }
}
