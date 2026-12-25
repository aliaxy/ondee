package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.DashPathEffect
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Shader
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.WeatherInfo
import dev.ondee.panel.protocol.Widget
import java.util.Calendar
import java.util.Locale
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.roundToInt

/**
 * 4-mode PhoneBox-inspired weather primitive card:
 * - "overview": current temp + condition + hi/lo + feels-like + AQI/humidity pill
 * - "forecast": compact header + 3..5 upcoming hourly forecast cards
 * - "aqi": color-coded US AQI grade bar + PM2.5 / PM10 / RH / UV 2x2 grid
 * - "sun_moon": pure-Canvas sunrise-to-sunset daylight arc + local zero-network moon phase
 */
class CanvasWeatherCardView(
    context: Context,
    private val compact: Boolean,
    private val wide: Boolean,
    private val short: Boolean = false,
    private val tall: Boolean = false,
    private val hero: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val headerRow: LinearLayout
    private val titleView: TextView
    private val pillView: TextView
    private val bodyContainer: LinearLayout
    private var lastBindSig = ""

    init {
        orientation = VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (short) 8f else if (compact) 9f else 12f)
        val padV = OndeeTheme.dp(context, if (short) 4f else if (compact) 7f else 9f)
        setPadding(padH, padV, padH, padV)

        headerRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                visibility = if (short) GONE else VISIBLE
            }
        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        pillView =
            TextView(context).apply {
                setTextColor(OndeeTheme.ACCENT_MOON)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 8.5f else 9.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                val bh = OndeeTheme.dp(context, 5.5f)
                val bv = OndeeTheme.dp(context, 1.5f)
                setPadding(bh, bv, bh, bv)
                maxLines = 1
                visibility = GONE
            }
        headerRow.addView(titleView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        headerRow.addView(
            pillView,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        addView(headerRow, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))

        bodyContainer =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.CENTER_VERTICAL
            }
        addView(
            bodyContainer,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                if (!short) topMargin = OndeeTheme.dp(context, 4f)
            },
        )
    }

    override fun bind(widget: Widget) {
        val mode = widget.weatherMode.ifEmpty { "overview" }
        val wx = widget.weather
        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        val sig = "$mode|$short|${widget.label}|${widget.color}|$wx"
        if (sig == lastBindSig) return
        lastBindSig = sig

        bodyContainer.removeAllViews()
        if (short) {
            bindShortStrip(mode, widget, wx, customColor)
            return
        }
        if (mode == "sun_moon") {
            bindSunMoon(widget, wx)
            return
        }
        if (wx == null) {
            bindUnconfigured(widget)
            return
        }
        when (mode) {
            "forecast" -> bindForecast(widget, wx)
            "aqi" -> bindAqi(widget, wx)
            else -> bindOverview(widget, wx, customColor)
        }
    }

    private fun bindShortStrip(
        mode: String,
        widget: Widget,
        wx: WeatherInfo?,
        customColor: Int?,
    ) {
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        when (mode) {
            "sun_moon" -> bindShortSunMoon(row, wx)
            "aqi" -> bindShortAqi(row, wx)
            "forecast" -> bindShortForecast(row, wx)
            else -> bindShortOverview(row, widget, wx, customColor)
        }
        bodyContainer.addView(
            row,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )
    }

    private fun bindShortOverview(
        row: LinearLayout,
        widget: Widget,
        wx: WeatherInfo?,
        customColor: Int?,
    ) {
        if (wx == null) {
            row.addView(
                makeShortText(widget.label.ifEmpty { "WEATHER" }, OndeeTheme.TEXT_SECONDARY, 11f)
            )
            row.addView(
                makeShortText("—", OndeeTheme.TEXT_DIM, 13f, Gravity.END),
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
            )
            return
        }
        val iconPx = OndeeTheme.dp(context, 22f)
        row.addView(
            ImageView(context).apply {
                setImageDrawable(WeatherIconDrawable().apply { setIcon(wx.icon) })
            },
            LayoutParams(iconPx, iconPx),
        )
        val uSym = if (wx.unit == "f") "°F" else "°C"
        row.addView(
            makeShortText(
                "${wx.temp.roundToInt()}$uSym",
                customColor ?: OndeeTheme.TEXT_PRIMARY,
                18f,
                bold = true,
            ),
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
        val meta =
            listOfNotNull(
                    wx.condition.takeIf { it.isNotEmpty() },
                    "↑${wx.hi.roundToInt()}° ↓${wx.lo.roundToInt()}°",
                )
                .joinToString(" · ")
        row.addView(
            makeShortText(meta, OndeeTheme.TEXT_SECONDARY, 10.5f, Gravity.END),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
    }

    private fun bindShortForecast(row: LinearLayout, wx: WeatherInfo?) {
        val hours = wx?.hourly?.take(if (wide) 6 else 3).orEmpty()
        if (hours.isEmpty()) {
            row.addView(
                makeShortText("—", OndeeTheme.TEXT_DIM, 12f, Gravity.CENTER),
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
            )
            return
        }
        val iconPx = OndeeTheme.dp(context, 13f)
        for (h in hours) {
            val col =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER
                }
            val hrLbl = h.time.take(2).let { if (it.isNotEmpty()) "${it}h" else h.time }
            col.addView(makeShortText(hrLbl, OndeeTheme.TEXT_SECONDARY, 8.5f, Gravity.CENTER))
            col.addView(
                ImageView(context).apply {
                    setImageDrawable(WeatherIconDrawable().apply { setIcon(h.icon) })
                },
                LayoutParams(iconPx, iconPx),
            )
            col.addView(
                makeShortText(
                    "${h.temp.roundToInt()}°",
                    OndeeTheme.TEXT_PRIMARY,
                    10f,
                    Gravity.CENTER,
                    bold = true,
                )
            )
            row.addView(col, LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
        }
    }

    private fun bindShortAqi(row: LinearLayout, wx: WeatherInfo?) {
        val aqi = wx?.aqi ?: 0
        val col = aqiColor(aqi)
        val pill =
            makeShortText(if (aqi > 0) "AQI $aqi" else "AQI —", col, 10f, bold = true).apply {
                background = OndeeTheme.tintedPillDrawable(context, col)
                val ph = OndeeTheme.dp(context, 6f)
                val pv = OndeeTheme.dp(context, 2f)
                setPadding(ph, pv, ph, pv)
            }
        row.addView(pill)
        val pm25 =
            if (wx != null && wx.pm25 > 0) String.format(Locale.US, "PM2.5 %.1f", wx.pm25)
            else "PM2.5 —"
        val pm10 =
            if (wx != null && wx.pm10 > 0) String.format(Locale.US, " · PM10 %.1f", wx.pm10) else ""
        row.addView(
            makeShortText(
                if (wide) "$pm25$pm10" else pm25,
                OndeeTheme.TEXT_SECONDARY,
                10.5f,
                Gravity.END,
            ),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
    }

    private fun bindShortSunMoon(row: LinearLayout, wx: WeatherInfo?) {
        val moon = computeMoonPhase()
        val sr = wx?.sunrise?.ifEmpty { "06:30" } ?: "06:30"
        val ss = wx?.sunset?.ifEmpty { "18:00" } ?: "18:00"
        row.addView(makeIconTimeChip("sun", sr, Gravity.START))
        row.addView(
            makeIconTimeChip("moon", ss, Gravity.CENTER),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        val pill =
            makeShortText(
                    "${moon.symbol} ${moon.illumPct}%",
                    OndeeTheme.LEVEL_WARN,
                    9.5f,
                    bold = true,
                )
                .apply {
                    background = OndeeTheme.tintedPillDrawable(context, OndeeTheme.LEVEL_WARN)
                    val ph = OndeeTheme.dp(context, 6f)
                    val pv = OndeeTheme.dp(context, 2f)
                    setPadding(ph, pv, ph, pv)
                }
        row.addView(pill)
    }

    private fun makeShortText(
        textStr: String,
        color: Int,
        sp: Float,
        grav: Int = Gravity.START,
        bold: Boolean = false,
    ): TextView =
        TextView(context).apply {
            text = textStr
            setTextColor(color)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, sp)
            if (bold) typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            fontFeatureSettings = "tnum"
            includeFontPadding = false
            gravity = grav
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }

    private fun bindUnconfigured(widget: Widget) {
        titleView.text = widget.label.ifEmpty { "WEATHER" }
        pillView.visibility = GONE
        val dash =
            TextView(context).apply {
                text = "—"
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 24f)
                gravity = Gravity.CENTER
            }
        val hint =
            TextView(context).apply {
                text = context.getString(R.string.weather_unconfigured)
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 9.5f)
                gravity = Gravity.CENTER
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        bodyContainer.addView(
            dash,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
        bodyContainer.addView(
            hint,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
    }

    private fun bindOverview(widget: Widget, wx: WeatherInfo, customColor: Int?) {
        titleView.text = widget.label.ifEmpty { wx.city.ifEmpty { "WEATHER" } }
        if (wx.aqi > 0) {
            val col = aqiColor(wx.aqi)
            pillView.text = "AQI ${wx.aqi}"
            pillView.setTextColor(col)
            pillView.background = OndeeTheme.tintedPillDrawable(context, col)
            pillView.visibility = VISIBLE
        } else if (wx.condition.isNotEmpty() && wide) {
            pillView.text = wx.condition
            pillView.setTextColor(OndeeTheme.TEXT_SECONDARY)
            pillView.background = OndeeTheme.pillBadgeDrawable(context)
            pillView.visibility = VISIBLE
        } else {
            pillView.visibility = GONE
        }

        val mid =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val iconPx =
            OndeeTheme.dp(
                context,
                when {
                    hero -> 52f
                    tall -> 44f
                    wide -> 36f
                    else -> 26f
                },
            )
        val iconView =
            ImageView(context).apply {
                setImageDrawable(WeatherIconDrawable().apply { setIcon(wx.icon) })
            }
        val uSym = if (wx.unit == "f") "°F" else "°C"
        val tempView =
            TextView(context).apply {
                text = "${wx.temp.roundToInt()}$uSym"
                setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    when {
                        hero -> 54f
                        tall -> 44f
                        wide -> 36f
                        else -> 25f
                    },
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                maxLines = 1
            }
        if (wide) {
            mid.addView(tempView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            mid.addView(iconView, LayoutParams(iconPx, iconPx))
        } else {
            mid.gravity = Gravity.CENTER
            mid.addView(iconView, LayoutParams(iconPx, iconPx))
            mid.addView(
                tempView,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 5f)
                },
            )
        }
        bodyContainer.addView(mid, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        val feels = context.getString(R.string.weather_feels, wx.feelsLike.roundToInt())
        val rh = if (wx.humidity > 0) " · ${wx.humidity}%" else ""
        val detailTxt =
            if (wide) {
                "↑${wx.hi.roundToInt()}° ↓${wx.lo.roundToInt()}° · $feels$rh"
            } else {
                val range = "${wx.lo.roundToInt()}°/${wx.hi.roundToInt()}°"
                if (wx.condition.isNotEmpty()) "${wx.condition} · $range" else range
            }
        val detail =
            TextView(context).apply {
                text = detailTxt
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (wide) 10.5f else 9.5f)
                fontFeatureSettings = "tnum"
                gravity = if (wide) Gravity.START else Gravity.CENTER_HORIZONTAL
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        bodyContainer.addView(
            detail,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
    }

    private fun bindForecast(widget: Widget, wx: WeatherInfo) {
        val uSym = if (wx.unit == "f") "°F" else "°C"
        titleView.text = widget.label.ifEmpty { wx.city.ifEmpty { "FORECAST" } }
        pillView.text =
            "${wx.temp.roundToInt()}$uSym · ${wx.lo.roundToInt()}°/${wx.hi.roundToInt()}°"
        pillView.setTextColor(OndeeTheme.ACCENT_SKY)
        pillView.background = OndeeTheme.tintedPillDrawable(context, OndeeTheme.ACCENT_SKY)
        pillView.visibility = VISIBLE

        val hours = wx.hourly.take(if (hero) 7 else if (wide) 5 else 3)
        if (hours.isEmpty()) {
            val fallback =
                TextView(context).apply {
                    text = "${wx.condition} · ${wx.lo.roundToInt()}° / ${wx.hi.roundToInt()}°"
                    setTextColor(OndeeTheme.TEXT_SECONDARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f)
                    gravity = Gravity.CENTER
                }
            bodyContainer.addView(fallback, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
            return
        }

        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val gap = OndeeTheme.dp(context, 4f)
        val iconPx = OndeeTheme.dp(context, 16f)
        for ((idx, h) in hours.withIndex()) {
            val isFirst = idx == 0
            val col =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER
                    background =
                        if (isFirst) {
                            OndeeTheme.glassPillDrawable(
                                context,
                                radiusDp = 9f,
                                accentColor = OndeeTheme.ACCENT_MOON,
                            )
                        } else {
                            OndeeTheme.subTileDrawable(context, radiusDp = 9f)
                        }
                    val pv = OndeeTheme.dp(context, 4f)
                    setPadding(OndeeTheme.dp(context, 2f), pv, OndeeTheme.dp(context, 2f), pv)
                }
            val hrLbl = h.time.take(2).let { if (it.isNotEmpty()) "${it}h" else h.time }
            val tView =
                TextView(context).apply {
                    text = hrLbl
                    setTextColor(if (isFirst) OndeeTheme.ACCENT_MOON else OndeeTheme.TEXT_SECONDARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 9.5f)
                    if (isFirst) typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                    fontFeatureSettings = "tnum"
                    maxLines = 1
                }
            val iView =
                ImageView(context).apply {
                    setImageDrawable(WeatherIconDrawable().apply { setIcon(h.icon) })
                }
            val vView =
                TextView(context).apply {
                    text = "${h.temp.roundToInt()}°"
                    setTextColor(OndeeTheme.TEXT_PRIMARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f)
                    typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                    fontFeatureSettings = "tnum"
                    maxLines = 1
                }
            col.addView(tView)
            col.addView(
                iView,
                LayoutParams(iconPx, iconPx).apply {
                    topMargin = OndeeTheme.dp(context, 3f)
                    bottomMargin = OndeeTheme.dp(context, 3f)
                },
            )
            col.addView(vView)
            if (h.pop >= 20) {
                val pView =
                    TextView(context).apply {
                        text = "${h.pop}%"
                        setTextColor(OndeeTheme.ACCENT_SKY)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, 8f)
                        fontFeatureSettings = "tnum"
                        maxLines = 1
                    }
                col.addView(pView)
            }
            row.addView(
                col,
                LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply {
                    if (idx > 0) leftMargin = gap
                },
            )
        }
        bodyContainer.addView(row, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
    }

    private fun bindAqi(widget: Widget, wx: WeatherInfo) {
        titleView.text = widget.label.ifEmpty { wx.city.ifEmpty { "AQI" } }
        val col = aqiColor(wx.aqi)
        pillView.text = if (wx.aqi > 0) "${wx.aqi} · ${wx.aqiLabel.ifEmpty { "Good" }}" else "N/A"
        pillView.setTextColor(col)
        pillView.background = OndeeTheme.tintedPillDrawable(context, col)
        pillView.visibility = VISIBLE

        val bar =
            MetricProgressBar(context).apply {
                setProgress((wx.aqi / 200f).coerceIn(0.04f, 1f), col)
            }
        bodyContainer.addView(
            bar,
            LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 5.5f)).apply {
                topMargin = OndeeTheme.dp(context, 2f)
                bottomMargin = OndeeTheme.dp(context, 7f)
            },
        )

        val pairs =
            listOf(
                "PM2.5" to if (wx.pm25 > 0) String.format(Locale.US, "%.1f", wx.pm25) else "—",
                "PM10" to if (wx.pm10 > 0) String.format(Locale.US, "%.1f", wx.pm10) else "—",
                context.getString(R.string.weather_humidity) to
                    if (wx.humidity > 0) "${wx.humidity}%" else "—",
                context.getString(R.string.weather_uv) to
                    String.format(Locale.US, "%.1f", wx.uvIndex),
            )
        for (r in 0 until 2) {
            val row = LinearLayout(context).apply { orientation = HORIZONTAL }
            for (c in 0 until 2) {
                val (k, v) = pairs[r * 2 + c]
                val cell = LinearLayout(context).apply { orientation = HORIZONTAL }
                val kView =
                    TextView(context).apply {
                        text = k
                        setTextColor(OndeeTheme.TEXT_SECONDARY)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, 9.5f)
                        maxLines = 1
                    }
                val vView =
                    TextView(context).apply {
                        text = v
                        setTextColor(OndeeTheme.TEXT_PRIMARY)
                        setTextSize(TypedValue.COMPLEX_UNIT_SP, 10.5f)
                        typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                        fontFeatureSettings = "tnum"
                        gravity = Gravity.END
                        maxLines = 1
                    }
                cell.addView(kView)
                cell.addView(vView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
                row.addView(
                    cell,
                    LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                        if (c > 0) leftMargin = OndeeTheme.dp(context, 10f)
                    },
                )
            }
            bodyContainer.addView(
                row,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (r > 0) topMargin = OndeeTheme.dp(context, 4f)
                },
            )
        }
    }

    private fun bindSunMoon(widget: Widget, wx: WeatherInfo?) {
        val moon = computeMoonPhase()
        titleView.text = widget.label.ifEmpty { context.getString(R.string.weather_sun_moon) }
        val amber = OndeeTheme.LEVEL_WARN
        pillView.text = "${moon.illumPct}%"
        pillView.setTextColor(amber)
        pillView.background = OndeeTheme.tintedPillDrawable(context, amber)
        pillView.visibility = VISIBLE

        val sunrise = wx?.sunrise?.ifEmpty { "06:30" } ?: "06:30"
        val sunset = wx?.sunset?.ifEmpty { "18:00" } ?: "18:00"
        val progress = computeDaylightProgress(sunrise, sunset)

        val arc = SunArcView(context).apply { setDayProgress(progress) }
        bodyContainer.addView(arc, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        val timesRow = LinearLayout(context).apply { orientation = HORIZONTAL }
        timesRow.addView(
            makeIconTimeChip("sun", sunrise, Gravity.START),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        timesRow.addView(
            makeIconTimeChip("moon", sunset, Gravity.END),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        bodyContainer.addView(
            timesRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        val moonName =
            if (Locale.getDefault().language == Locale.CHINESE.language) moon.zh else moon.en
        val moonRow =
            TextView(context).apply {
                text = "$moonName · ${moon.illumPct}%"
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 10.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                gravity = Gravity.CENTER_HORIZONTAL
                maxLines = 1
            }
        bodyContainer.addView(
            moonRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 3f)
            },
        )
    }

    private fun makeIconTimeChip(iconKey: String, timeStr: String, grav: Int): LinearLayout {
        val sz = OndeeTheme.dp(context, 12f)
        val icon = ImageView(context).apply { setImageDrawable(WeatherIconDrawable(iconKey)) }
        val tv =
            TextView(context).apply {
                text = timeStr
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 10f)
                fontFeatureSettings = "tnum"
                maxLines = 1
            }
        return LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = grav or Gravity.CENTER_VERTICAL
            addView(icon, LayoutParams(sz, sz))
            addView(
                tv,
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 3.5f)
                },
            )
        }
    }

    private fun aqiColor(aqi: Int): Int =
        when {
            aqi <= 0 -> OndeeTheme.TEXT_DIM
            aqi <= 50 -> OndeeTheme.SEMANTIC_CPU
            aqi <= 100 -> OndeeTheme.LEVEL_WARN
            aqi <= 150 -> 0xFFFB923C.toInt()
            else -> OndeeTheme.LEVEL_CRIT
        }
}

/** Zero-allocation pure-Canvas daylight arc with warm elapsed gradient fill & live sun marker. */
private class SunArcView(context: Context) : View(context) {
    private var progress = 0.5f
    private val horizonPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.TRACK
            strokeWidth = OndeeTheme.dpF(context, 1f)
            style = Paint.Style.STROKE
            pathEffect = DashPathEffect(floatArrayOf(5f, 4f), 0f)
        }
    private val trackArcPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.TRACK
            strokeWidth = OndeeTheme.dpF(context, 2f)
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
        }
    private val elapsedArcPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.LEVEL_WARN
            strokeWidth = OndeeTheme.dpF(context, 2.4f)
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
        }
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val haloPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.withAlpha(OndeeTheme.LEVEL_WARN, 0x42)
            style = Paint.Style.FILL
        }
    private val sunPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.LEVEL_WARN
            style = Paint.Style.FILL
        }
    private val arcPath = Path()
    private val elapsedPath = Path()
    private val fillPath = Path()
    private val sunRadius = OndeeTheme.dpF(context, 4.5f)
    private var lastFillH = 0f

    fun setDayProgress(p: Float) {
        progress = p.coerceIn(0f, 1f)
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 8f || h <= 8f) return
        val pad = sunRadius * 2f
        val baseY = h - pad
        canvas.drawLine(pad * 0.5f, baseY, w - pad * 0.5f, baseY, horizonPaint)

        val x0 = pad
        val x2 = w - pad
        val cx = w / 2f
        val cy = -(h - pad * 2f) * 0.35f + pad
        arcPath.reset()
        arcPath.moveTo(x0, baseY)
        arcPath.quadTo(cx, cy, x2, baseY)
        canvas.drawPath(arcPath, trackArcPaint)

        val t = progress
        if (lastFillH != h) {
            lastFillH = h
            fillPaint.shader =
                LinearGradient(
                    0f,
                    pad,
                    0f,
                    baseY,
                    intArrayOf(OndeeTheme.withAlpha(OndeeTheme.LEVEL_WARN, 0x4D), 0x00000000),
                    null,
                    Shader.TileMode.CLAMP,
                )
        }
        val omt = 1f - t
        val sx = omt * omt * x0 + 2f * omt * t * cx + t * t * x2
        val sy = omt * omt * baseY + 2f * omt * t * cy + t * t * baseY
        val subCx = omt * x0 + t * cx
        val subCy = omt * baseY + t * cy

        if (t > 0.01f) {
            elapsedPath.reset()
            elapsedPath.moveTo(x0, baseY)
            elapsedPath.quadTo(subCx, subCy, sx, sy)
            fillPath.reset()
            fillPath.moveTo(x0, baseY)
            fillPath.quadTo(subCx, subCy, sx, sy)
            fillPath.lineTo(sx, baseY)
            fillPath.close()
            canvas.drawPath(fillPath, fillPaint)
            canvas.drawPath(elapsedPath, elapsedArcPaint)
        }
        canvas.drawCircle(sx, sy, sunRadius * 1.7f, haloPaint)
        canvas.drawCircle(sx, sy, sunRadius, sunPaint)
    }
}

private data class MoonPhaseInfo(
    val symbol: String,
    val zh: String,
    val en: String,
    val illumPct: Int,
)

private fun computeMoonPhase(nowMs: Long = System.currentTimeMillis()): MoonPhaseInfo {
    val synodic = 29.53058867
    val knownNewMoonMs = 947_182_440_000L // 2000-01-06T18:14:00Z
    val days = (nowMs - knownNewMoonMs) / 86_400_000.0
    val age = ((days % synodic) + synodic) % synodic
    val phase = age / synodic
    val illum = (((1.0 - cos(2.0 * PI * phase)) / 2.0) * 100.0).roundToInt().coerceIn(0, 100)
    val idx = ((phase * 8.0 + 0.5).toInt()) % 8
    return when (idx) {
        0 -> MoonPhaseInfo("🌑", "新月", "New Moon", illum)
        1 -> MoonPhaseInfo("🌒", "蛾眉月", "Waxing Crescent", illum)
        2 -> MoonPhaseInfo("🌓", "上弦月", "First Quarter", illum)
        3 -> MoonPhaseInfo("🌔", "盈凸月", "Waxing Gibbous", illum)
        4 -> MoonPhaseInfo("🌕", "满月", "Full Moon", illum)
        5 -> MoonPhaseInfo("🌖", "亏凸月", "Waning Gibbous", illum)
        6 -> MoonPhaseInfo("🌗", "下弦月", "Last Quarter", illum)
        else -> MoonPhaseInfo("🌘", "残月", "Waning Crescent", illum)
    }
}

private fun computeDaylightProgress(sunrise: String, sunset: String): Float {
    val sr = parseHHMM(sunrise) ?: return 0.5f
    val ss = parseHHMM(sunset) ?: return 0.5f
    if (ss <= sr) return 0.5f
    val cal = Calendar.getInstance()
    val nowMin = cal.get(Calendar.HOUR_OF_DAY) * 60 + cal.get(Calendar.MINUTE)
    return ((nowMin - sr).toFloat() / (ss - sr).toFloat()).coerceIn(0f, 1f)
}

private fun parseHHMM(raw: String): Int? {
    val parts = raw.split(":")
    if (parts.size < 2) return null
    val h = parts[0].trim().toIntOrNull() ?: return null
    val m = parts[1].trim().toIntOrNull() ?: return null
    return h * 60 + m
}
