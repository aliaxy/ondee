package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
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
 * 4-mode Apple-Weather-inspired Liquid Glass weather card:
 * - "overview": sky atmosphere glow + city pin + light display temp + right icon/cond/H·L + footer
 * - "forecast": frameless 1-hour horizontal strip + smooth Bezier temperature trend curve
 * - "aqi": hero AQI score & grade + 5-segment Apple rainbow spectrum bar + borderless 2x2 metrics
 * - "sun_moon": next solar event hero + pure-vector Moon Phase disc + 24h sinusoidal horizon wave
 */
class CanvasWeatherCardView(
    context: Context,
    private val compact: Boolean,
    private val wide: Boolean,
    private val short: Boolean = false,
    private val tall: Boolean = false,
    private val hero: Boolean = false,
) : LinearLayout(context), WidgetBindable {
    private val cardBg: LiquidGlassCardDrawable
    private val bodyContainer: LinearLayout
    private var lastBindSig = ""

    init {
        orientation = VERTICAL
        cardBg =
            LiquidGlassCardDrawable(
                context = context,
                radiusDp = if (compact) 11f else 13f,
            )
        background = cardBg
        val padH = OndeeTheme.dp(context, if (short) 9f else if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (short) 4f else if (compact) 8f else 10f)
        setPadding(padH, padV, padH, padV)

        bodyContainer =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.CENTER_VERTICAL
            }
        addView(bodyContainer, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
    }

    override fun bind(widget: Widget) {
        val mode = widget.weatherMode.ifEmpty { "overview" }
        val wx = widget.weather
        val customColor = OndeeTheme.parseColorOrNull(widget.color)
        val sig = "$mode|$short|${widget.label}|${widget.color}|$wx"
        if (sig == lastBindSig) return
        lastBindSig = sig

        val atmoKey =
            when {
                mode == "sun_moon" -> "dusk"
                wx != null -> wx.icon
                else -> "cloud"
            }
        val (p1, p2) = weatherAtmospherePair(atmoKey)
        cardBg.setAtmosphereTint(p1, p2)

        bodyContainer.removeAllViews()
        if (short) {
            bindShortStrip(mode, widget, wx, customColor)
            return
        }
        if (mode == "sun_moon") {
            bindSunMoon(wx)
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
                makeText(widget.label.ifEmpty { "WEATHER" }, OndeeTheme.TEXT_SECONDARY, 11f)
            )
            row.addView(
                makeText("—", OndeeTheme.TEXT_DIM, 13f, Gravity.END),
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
            )
            return
        }
        val iconPx = OndeeTheme.dp(context, 22f)
        row.addView(
            ImageView(context).apply { setImageDrawable(WeatherIconDrawable(wx.icon)) },
            LayoutParams(iconPx, iconPx),
        )
        row.addView(
            makeText(
                "${wx.temp.roundToInt()}°",
                customColor ?: OndeeTheme.TEXT_PRIMARY,
                19f,
                bold = true,
            ),
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
        val cond = localizeWeatherCondition(wx.condition, wx.icon)
        val meta =
            listOfNotNull(
                    cond.takeIf { it.isNotEmpty() },
                    "↑${wx.hi.roundToInt()}° ↓${wx.lo.roundToInt()}°",
                )
                .joinToString(" · ")
        row.addView(
            makeText(meta, OndeeTheme.TEXT_SECONDARY, 10.5f, Gravity.END),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
    }

    private fun bindShortForecast(row: LinearLayout, wx: WeatherInfo?) {
        val hours = wx?.hourly?.take(if (wide) 6 else 4).orEmpty()
        if (hours.isEmpty()) {
            row.addView(
                makeText("—", OndeeTheme.TEXT_DIM, 12f, Gravity.CENTER),
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
            )
            return
        }
        val iconPx = OndeeTheme.dp(context, 14f)
        for ((idx, h) in hours.withIndex()) {
            val isNow = idx == 0
            val col =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER
                    if (isNow) background = nowHighlightDrawable()
                }
            val hrLbl = formatHourLabel(h.time, isNow)
            col.addView(
                makeText(
                    hrLbl,
                    if (isNow) OndeeTheme.TEXT_PRIMARY else OndeeTheme.TEXT_SECONDARY,
                    8.5f,
                    Gravity.CENTER,
                    bold = isNow,
                )
            )
            col.addView(
                ImageView(context).apply { setImageDrawable(WeatherIconDrawable(h.icon)) },
                LayoutParams(iconPx, iconPx),
            )
            col.addView(
                makeText(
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
        row.addView(makeText(if (aqi > 0) "AQI $aqi" else "AQI —", col, 12f, bold = true))
        val bar = AqiSpectrumBarView(context).apply { setAqi(aqi) }
        row.addView(
            bar,
            LayoutParams(0, OndeeTheme.dp(context, 12f), 1f).apply {
                leftMargin = OndeeTheme.dp(context, 8f)
                rightMargin = OndeeTheme.dp(context, 8f)
            },
        )
        val pm25 =
            if (wx != null && wx.pm25 > 0) String.format(Locale.US, "PM2.5 %.1f", wx.pm25)
            else "PM2.5 —"
        row.addView(makeText(pm25, OndeeTheme.TEXT_SECONDARY, 10f, Gravity.END))
    }

    private fun bindShortSunMoon(row: LinearLayout, wx: WeatherInfo?) {
        val moon = computeMoonPhase()
        val sr = wx?.sunrise?.ifEmpty { "06:30" } ?: "06:30"
        val ss = wx?.sunset?.ifEmpty { "18:00" } ?: "18:00"
        row.addView(makeMicroChip("sunrise", sr, Gravity.START))
        row.addView(
            makeMicroChip("sunset", ss, Gravity.CENTER),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        val discSz = OndeeTheme.dp(context, 16f)
        val moonBox =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        moonBox.addView(
            ImageView(context).apply { setImageDrawable(MoonPhaseDrawable(moon.phase)) },
            LayoutParams(discSz, discSz),
        )
        moonBox.addView(
            makeText("${moon.illumPct}%", OndeeTheme.TEXT_PRIMARY, 10f, bold = true),
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        row.addView(moonBox)
    }

    private fun bindUnconfigured(widget: Widget) {
        bodyContainer.addView(
            makeText(
                widget.label.ifEmpty { "WEATHER" },
                OndeeTheme.TEXT_SECONDARY,
                11f,
                Gravity.CENTER,
            )
        )
        bodyContainer.addView(makeText("—", OndeeTheme.TEXT_DIM, 24f, Gravity.CENTER))
        bodyContainer.addView(
            makeText(
                context.getString(R.string.weather_unconfigured),
                OndeeTheme.TEXT_DIM,
                9.5f,
                Gravity.CENTER,
            )
        )
    }

    private fun bindOverview(widget: Widget, wx: WeatherInfo, customColor: Int?) {
        val cityLabel = widget.label.ifEmpty { wx.city.ifEmpty { "WEATHER" } }

        if (!wide && !tall && !hero) {
            bindNarrowOverview(cityLabel, wx, customColor)
            return
        }

        // Standard 6x2 / Tall 6x4 / Hero Apple Weather split top
        val topRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.TOP
            }
        val leftCol = LinearLayout(context).apply { orientation = VERTICAL }
        leftCol.addView(makeLocationHeader(cityLabel))
        val tempSp = if (hero) 58f else if (tall) 50f else 44f
        leftCol.addView(
            makeHeroTemp(wx.temp.roundToInt(), customColor, tempSp),
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 2f)
            },
        )
        topRow.addView(
            leftCol,
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                rightMargin = OndeeTheme.dp(context, 8f)
            },
        )

        val rightCol =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.END
            }
        val icoPx = OndeeTheme.dp(context, if (hero) 48f else if (tall) 42f else 34f)
        rightCol.addView(
            ImageView(context).apply { setImageDrawable(WeatherIconDrawable(wx.icon)) },
            LayoutParams(icoPx, icoPx),
        )
        val condTxt = localizeWeatherCondition(wx.condition, wx.icon)
        if (condTxt.isNotEmpty()) {
            rightCol.addView(
                makeText(
                    condTxt,
                    OndeeTheme.TEXT_PRIMARY,
                    if (tall || hero) 14f else 12.5f,
                    Gravity.END,
                    true,
                ),
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 2f)
                },
            )
        }
        rightCol.addView(
            makeHiLoText(
                wx.hi.roundToInt(),
                wx.lo.roundToInt(),
                if (tall || hero) 11.5f else 10.5f,
                Gravity.END,
            ),
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 1.5f)
            },
        )
        topRow.addView(rightCol, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))

        bodyContainer.addView(topRow, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        bodyContainer.addView(makeDivider())
        bodyContainer.addView(
            makeOverviewFooter(wx),
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 5f)
            },
        )
    }

    private fun makeOverviewFooter(wx: WeatherInfo): LinearLayout {
        val feels = context.getString(R.string.weather_feels, wx.feelsLike.roundToInt())
        val sb = SpannableStringBuilder(feels)
        if (wx.humidity > 0) {
            sb.append(" · ")
            sb.append(context.getString(R.string.weather_humidity))
            sb.append(" ")
            val start = sb.length
            sb.append("${wx.humidity}%")
            sb.setSpan(
                ForegroundColorSpan(coolTempColor()),
                start,
                sb.length,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
        }
        val foot =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val metaTv =
            makeText("", OndeeTheme.TEXT_SECONDARY, if (tall || hero) 11.5f else 10.5f).apply {
                text = sb
            }
        foot.addView(metaTv, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        if (wx.aqi > 0) {
            val col = aqiColor(wx.aqi)
            val locAqi = localizeAqiLabel(wx.aqiLabel, compact = true)
            val lbl = locAqi.takeIf { it.isNotEmpty() }?.let { " $it" } ?: ""
            val chip =
                makeText("AQI ${wx.aqi}$lbl", col, 10f, bold = true).apply {
                    background = OndeeTheme.tintedPillDrawable(context, col)
                    val ph = OndeeTheme.dp(context, 6f)
                    val pv = OndeeTheme.dp(context, 1.5f)
                    setPadding(ph, pv, ph, pv)
                }
            foot.addView(chip)
        }
        return foot
    }

    private fun bindNarrowOverview(
        cityLabel: String,
        wx: WeatherInfo,
        customColor: Int?,
    ) {
        bodyContainer.addView(makeLocationHeader(cityLabel))
        bodyContainer.addView(makeHeroTemp(wx.temp.roundToInt(), customColor, 34f))
        bodyContainer.addView(View(context), LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        val bot =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.BOTTOM
            }
        val metaCol = LinearLayout(context).apply { orientation = VERTICAL }
        val condTxt = localizeWeatherCondition(wx.condition, wx.icon)
        if (condTxt.isNotEmpty()) {
            metaCol.addView(makeText(condTxt, OndeeTheme.TEXT_PRIMARY, 11.5f, bold = true))
        }
        metaCol.addView(makeHiLoText(wx.hi.roundToInt(), wx.lo.roundToInt(), 9.5f, Gravity.START))
        bot.addView(metaCol, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        val icoPx = OndeeTheme.dp(context, 24f)
        bot.addView(
            ImageView(context).apply { setImageDrawable(WeatherIconDrawable(wx.icon)) },
            LayoutParams(icoPx, icoPx),
        )
        bodyContainer.addView(
            bot,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
    }

    private fun bindForecast(widget: Widget, wx: WeatherInfo) {
        val cityLabel = widget.label.ifEmpty { wx.city.ifEmpty { "FORECAST" } }
        val headRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        headRow.addView(makeLocationHeader(cityLabel))
        headRow.addView(
            makeText("${wx.temp.roundToInt()}°", OndeeTheme.TEXT_PRIMARY, 15.5f, bold = true),
            LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )
        val summarySpan = makeForecastHeaderSummary(wx)
        val summaryTv =
            makeText("", OndeeTheme.TEXT_SECONDARY, 10.5f, Gravity.END).apply {
                text = summarySpan
            }
        headRow.addView(summaryTv, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        bodyContainer.addView(
            headRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
        bodyContainer.addView(
            makeDivider(),
            LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 1f)).apply {
                topMargin = OndeeTheme.dp(context, 4f)
                bottomMargin = OndeeTheme.dp(context, 4f)
            },
        )

        val maxN = if (hero) 8 else if (wide) 6 else 4
        val hours = wx.hourly.take(maxN)
        if (hours.isEmpty()) {
            bodyContainer.addView(
                makeText(summarySpan.toString(), OndeeTheme.TEXT_SECONDARY, 11f, Gravity.CENTER),
                LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f),
            )
            return
        }

        // Top frameless hourly time + icon + optional rain pop%
        val topCols =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val iconPx = OndeeTheme.dp(context, if (tall || hero) 22f else 18f)
        for ((idx, h) in hours.withIndex()) {
            val isNow = idx == 0
            val col =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER
                    if (isNow) {
                        background = nowHighlightDrawable()
                        val pv = OndeeTheme.dp(context, 2f)
                        setPadding(0, pv, 0, pv)
                    }
                }
            col.addView(
                makeText(
                    formatHourLabel(h.time, isNow),
                    if (isNow) coolTempColor() else OndeeTheme.TEXT_SECONDARY,
                    10.5f,
                    Gravity.CENTER,
                    bold = isNow,
                )
            )
            col.addView(
                ImageView(context).apply { setImageDrawable(WeatherIconDrawable(h.icon)) },
                LayoutParams(iconPx, iconPx).apply {
                    topMargin = OndeeTheme.dp(context, 3f)
                },
            )
            if (h.pop >= 20) {
                col.addView(
                    makeText("${h.pop}%", OndeeTheme.ACCENT_SKY, 8.5f, Gravity.CENTER, bold = true)
                )
            }
            topCols.addView(col, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        }
        bodyContainer.addView(
            topCols,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        // Smooth cubic Bezier temperature curve
        val curveView =
            HourlyTempCurveView(context).apply { setTemps(hours.map { it.temp.toFloat() }) }
        bodyContainer.addView(
            curveView,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 2f)
                bottomMargin = OndeeTheme.dp(context, 2f)
            },
        )

        // Bottom aligned hourly temperature labels
        val tempRow = LinearLayout(context).apply { orientation = HORIZONTAL }
        for ((idx, h) in hours.withIndex()) {
            tempRow.addView(
                makeText(
                    "${h.temp.roundToInt()}°",
                    if (idx == 0) coolTempColor() else OndeeTheme.TEXT_PRIMARY,
                    12f,
                    Gravity.CENTER,
                    bold = true,
                ),
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
            )
        }
        bodyContainer.addView(
            tempRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
    }

    private fun bindAqi(widget: Widget, wx: WeatherInfo) {
        val eyebrow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val icoSz = OndeeTheme.dp(context, 12f)
        eyebrow.addView(
            ImageView(context).apply {
                setImageDrawable(WeatherMicroGlyphDrawable("wind", coolTempColor()))
            },
            LayoutParams(icoSz, icoSz),
        )
        eyebrow.addView(
            makeText(
                widget.label.ifEmpty { context.getString(R.string.weather_aqi_title) },
                OndeeTheme.TEXT_SECONDARY,
                11f,
                bold = true,
            ),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                leftMargin = OndeeTheme.dp(context, 4f)
            },
        )
        if (wx.city.isNotEmpty()) {
            eyebrow.addView(makeText(wx.city, OndeeTheme.TEXT_DIM, 10.5f, Gravity.END))
        }
        bodyContainer.addView(
            eyebrow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        val col = aqiColor(wx.aqi)
        val heroRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.BOTTOM
            }
        heroRow.addView(
            makeText(
                if (wx.aqi > 0) "${wx.aqi}" else "—",
                OndeeTheme.TEXT_PRIMARY,
                30f,
                bold = true,
            )
        )
        if (wx.aqi > 0) {
            val locGrade = localizeAqiLabel(wx.aqiLabel.ifEmpty { "Good" }, compact = false)
            heroRow.addView(
                makeText(locGrade, col, 14f, bold = true),
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 7f)
                    bottomMargin = OndeeTheme.dp(context, 2f)
                },
            )
        }
        bodyContainer.addView(
            heroRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 3f)
            },
        )

        val spectrum = AqiSpectrumBarView(context).apply { setAqi(wx.aqi) }
        bodyContainer.addView(
            spectrum,
            LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 16f)).apply {
                topMargin = OndeeTheme.dp(context, 4f)
                bottomMargin = OndeeTheme.dp(context, 6f)
            },
        )
        bodyContainer.addView(makeDivider())

        val metrics =
            listOf(
                Triple(
                    "PM2.5",
                    if (wx.pm25 > 0) String.format(Locale.US, "%.1f", wx.pm25) else "—",
                    pmValueColor(wx.pm25, 35.0, 75.0),
                ),
                Triple(
                    "PM10",
                    if (wx.pm10 > 0) String.format(Locale.US, "%.1f", wx.pm10) else "—",
                    pmValueColor(wx.pm10, 50.0, 150.0),
                ),
                Triple(
                    context.getString(R.string.weather_humidity),
                    if (wx.humidity > 0) "${wx.humidity}%" else "—",
                    coolTempColor(),
                ),
                Triple(
                    context.getString(R.string.weather_uv),
                    String.format(Locale.US, "%.1f", wx.uvIndex),
                    solarGoldColor(),
                ),
            )
        val gridWrap =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.CENTER_VERTICAL
            }
        for (r in 0 until 2) {
            val row = LinearLayout(context).apply { orientation = HORIZONTAL }
            for (c in 0 until 2) {
                val (k, v, vc) = metrics[r * 2 + c]
                val cell = LinearLayout(context).apply { orientation = HORIZONTAL }
                cell.addView(makeText(k, OndeeTheme.TEXT_SECONDARY, 10.5f))
                cell.addView(
                    makeText(v, vc, 12.5f, Gravity.END, bold = true),
                    LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
                )
                row.addView(
                    cell,
                    LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                        if (c > 0) leftMargin = OndeeTheme.dp(context, 12f)
                    },
                )
            }
            gridWrap.addView(
                row,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    if (r > 0) topMargin = OndeeTheme.dp(context, 7f)
                },
            )
        }
        bodyContainer.addView(
            gridWrap,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )
    }

    private fun bindSunMoon(wx: WeatherInfo?) {
        val moon = computeMoonPhase()
        val sunrise = wx?.sunrise?.ifEmpty { "06:30" } ?: "06:30"
        val sunset = wx?.sunset?.ifEmpty { "18:00" } ?: "18:00"
        val solar = computeSolarCycle(sunrise, sunset)

        val topRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.TOP
            }
        val eventCol = LinearLayout(context).apply { orientation = VERTICAL }
        val nextKind = if (solar.nextIsSunrise) "sunrise" else "sunset"
        val nextTint = if (solar.nextIsSunrise) solarGoldColor() else sunsetCoralColor()
        val nextLbl =
            context.getString(
                if (solar.nextIsSunrise) R.string.weather_sunrise else R.string.weather_sunset
            )
        eventCol.addView(makeMicroChip(nextKind, nextLbl, Gravity.START, nextTint, 11f))
        eventCol.addView(
            makeText(
                if (solar.nextIsSunrise) sunrise else sunset,
                OndeeTheme.TEXT_PRIMARY,
                25f,
                bold = true,
            )
        )
        topRow.addView(eventCol, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))

        val moonBox =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val moonName =
            if (Locale.getDefault().language == Locale.CHINESE.language) moon.zh else moon.en
        val moonMeta =
            LinearLayout(context).apply {
                orientation = VERTICAL
                gravity = Gravity.END
            }
        moonMeta.addView(makeText(moonName, moonNameColor(), 12f, Gravity.END, bold = true))
        moonMeta.addView(
            makeText(
                context.getString(R.string.weather_illum, moon.illumPct),
                OndeeTheme.TEXT_SECONDARY,
                10f,
                Gravity.END,
            )
        )
        moonBox.addView(moonMeta)
        val discSz = OndeeTheme.dp(context, 28f)
        moonBox.addView(
            ImageView(context).apply { setImageDrawable(MoonPhaseDrawable(moon.phase)) },
            LayoutParams(discSz, discSz).apply { leftMargin = OndeeTheme.dp(context, 6f) },
        )
        topRow.addView(moonBox, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        bodyContainer.addView(
            topRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        val wave = SinusoidSunWaveView(context).apply { setSunCycle(solar.u24) }
        bodyContainer.addView(
            wave,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 2f)
                bottomMargin = OndeeTheme.dp(context, 2f)
            },
        )

        val foot = LinearLayout(context).apply { orientation = HORIZONTAL }
        foot.addView(
            makeSunTimeChip(
                "sunrise",
                context.getString(R.string.weather_sunrise),
                sunrise,
                Gravity.START,
                solarGoldColor(),
            ),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        foot.addView(
            makeSunTimeChip(
                "sunset",
                context.getString(R.string.weather_sunset),
                sunset,
                Gravity.END,
                sunsetCoralColor(),
            ),
            LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f),
        )
        bodyContainer.addView(
            foot,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )
    }

    private fun makeLocationHeader(city: String): LinearLayout {
        val sz = OndeeTheme.dp(context, 10.5f)
        return LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                ImageView(context).apply {
                    setImageDrawable(WeatherMicroGlyphDrawable("loc_pin", coolTempColor()))
                },
                LayoutParams(sz, sz),
            )
            addView(
                makeText(city, OndeeTheme.TEXT_PRIMARY, 13f, bold = true),
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 4f)
                },
            )
        }
    }

    private fun makeHeroTemp(tempInt: Int, customColor: Int?, sp: Float): TextView =
        TextView(context).apply {
            text = "${tempInt}°"
            setTextColor(customColor ?: OndeeTheme.TEXT_PRIMARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, sp)
            typeface = Typeface.create("sans-serif-light", Typeface.NORMAL)
            letterSpacing = -0.03f
            fontFeatureSettings = "tnum"
            includeFontPadding = false
            maxLines = 1
        }

    private fun makeDivider(): View =
        View(context).apply {
            setBackgroundColor(OndeeTheme.withAlpha(OndeeTheme.TEXT_DIM, 0x38))
            layoutParams = LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 1f))
        }

    private fun nowHighlightDrawable(): GradientDrawable =
        GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = OndeeTheme.dpF(context, 8f)
            setColor(OndeeTheme.withAlpha(OndeeTheme.ACCENT_MOON, 0x22))
        }

    private fun makeMicroChip(
        glyphKind: String,
        textStr: String,
        grav: Int,
        glyphColor: Int = OndeeTheme.TEXT_SECONDARY,
        sp: Float = 10f,
    ): LinearLayout {
        val sz = OndeeTheme.dp(context, 11.5f)
        return LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = grav or Gravity.CENTER_VERTICAL
            addView(
                ImageView(context).apply {
                    setImageDrawable(WeatherMicroGlyphDrawable(glyphKind, glyphColor))
                },
                LayoutParams(sz, sz),
            )
            addView(
                makeText(textStr, OndeeTheme.TEXT_SECONDARY, sp),
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 3.5f)
                },
            )
        }
    }

    private fun makeHiLoText(hi: Int, lo: Int, sp: Float, grav: Int): TextView {
        val isZh = Locale.getDefault().language == Locale.CHINESE.language
        val hiStr = if (isZh) "最高 $hi°" else "H:$hi°"
        val loStr = if (isZh) "最低 $lo°" else "L:$lo°"
        val sb = SpannableStringBuilder()
        sb.append(hiStr)
        sb.setSpan(
            ForegroundColorSpan(warmTempColor()),
            0,
            hiStr.length,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        sb.append(if (isZh) " · " else "  ")
        val loStart = sb.length
        sb.append(loStr)
        sb.setSpan(
            ForegroundColorSpan(coolTempColor()),
            loStart,
            sb.length,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        return makeText("", OndeeTheme.TEXT_SECONDARY, sp, grav, bold = true).apply { text = sb }
    }

    private fun makeSunTimeChip(
        glyphKind: String,
        label: String,
        timeStr: String,
        grav: Int,
        accentColor: Int,
    ): LinearLayout {
        val sz = OndeeTheme.dp(context, 11.5f)
        return LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = grav or Gravity.CENTER_VERTICAL
            addView(
                ImageView(context).apply {
                    setImageDrawable(WeatherMicroGlyphDrawable(glyphKind, accentColor))
                },
                LayoutParams(sz, sz),
            )
            addView(
                makeText(label, OndeeTheme.TEXT_SECONDARY, 10f),
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 3.5f)
                },
            )
            addView(
                makeText(timeStr, accentColor, 10.5f, bold = true),
                LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                    leftMargin = OndeeTheme.dp(context, 4f)
                },
            )
        }
    }

    private fun makeForecastHeaderSummary(wx: WeatherInfo): SpannableStringBuilder {
        val sb = SpannableStringBuilder()
        val condTxt = localizeWeatherCondition(wx.condition, wx.icon)
        if (condTxt.isNotEmpty()) {
            sb.append(condTxt)
            sb.append(" · ")
        }
        val hiStart = sb.length
        sb.append("↑${wx.hi.roundToInt()}°")
        sb.setSpan(
            ForegroundColorSpan(warmTempColor()),
            hiStart,
            sb.length,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        sb.append(" ")
        val loStart = sb.length
        sb.append("↓${wx.lo.roundToInt()}°")
        sb.setSpan(
            ForegroundColorSpan(coolTempColor()),
            loStart,
            sb.length,
            Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
        )
        return sb
    }

    private fun warmTempColor(): Int =
        if (OndeeTheme.isLight) 0xFFC2410C.toInt() else 0xFFF5B971.toInt()

    private fun coolTempColor(): Int =
        if (OndeeTheme.isLight) 0xFF0284C7.toInt() else 0xFF7DD3FC.toInt()

    private fun solarGoldColor(): Int =
        if (OndeeTheme.isLight) 0xFFD97706.toInt() else 0xFFFBBF24.toInt()

    private fun sunsetCoralColor(): Int =
        if (OndeeTheme.isLight) 0xFFC2410C.toInt() else 0xFFFB923C.toInt()

    private fun moonNameColor(): Int =
        if (OndeeTheme.isLight) 0xFF4F46E5.toInt() else 0xFFF8E7B5.toInt()

    private fun pmValueColor(v: Double, goodMax: Double, modMax: Double): Int =
        when {
            v <= 0.0 -> OndeeTheme.TEXT_PRIMARY
            v <= goodMax -> OndeeTheme.SEMANTIC_CPU
            v <= modMax -> OndeeTheme.LEVEL_WARN
            else -> OndeeTheme.LEVEL_CRIT
        }

    private fun makeText(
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

    private fun formatHourLabel(rawTime: String, isNow: Boolean): String {
        if (isNow) return context.getString(R.string.weather_now)
        val hh = rawTime.take(2)
        return if (hh.isNotEmpty()) context.getString(R.string.weather_hour_fmt, hh) else rawTime
    }

    private fun aqiColor(aqi: Int): Int =
        when {
            aqi <= 0 -> OndeeTheme.TEXT_DIM
            aqi <= 50 -> OndeeTheme.SEMANTIC_CPU
            aqi <= 100 -> OndeeTheme.LEVEL_WARN
            aqi <= 150 -> if (OndeeTheme.isLight) 0xFFC2410C.toInt() else 0xFFFB923C.toInt()
            else -> OndeeTheme.LEVEL_CRIT
        }
}

private data class MoonPhaseInfo(
    val phase: Double,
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
    val (zh, en) =
        when (idx) {
            0 -> "新月" to "New Moon"
            1 -> "蛾眉月" to "Waxing Crescent"
            2 -> "上弦月" to "First Quarter"
            3 -> "盈凸月" to "Waxing Gibbous"
            4 -> "满月" to "Full Moon"
            5 -> "亏凸月" to "Waning Gibbous"
            6 -> "下弦月" to "Last Quarter"
            else -> "残月" to "Waning Crescent"
        }
    return MoonPhaseInfo(phase, zh, en, illum)
}

private data class SolarCycleInfo(val u24: Float, val nextIsSunrise: Boolean)

private fun computeSolarCycle(sunrise: String, sunset: String): SolarCycleInfo {
    val sr = parseHHMM(sunrise) ?: 390
    val ss = parseHHMM(sunset) ?: 1080
    val cal = Calendar.getInstance()
    val nowMin = cal.get(Calendar.HOUR_OF_DAY) * 60 + cal.get(Calendar.MINUTE)
    if (ss <= sr) return SolarCycleInfo(0.5f, false)
    return when {
        nowMin in sr..ss -> {
            val dayFrac = (nowMin - sr).toFloat() / (ss - sr).toFloat()
            SolarCycleInfo(0.25f + dayFrac * 0.5f, nextIsSunrise = false)
        }
        nowMin < sr -> {
            val preFrac = nowMin.toFloat() / sr.coerceAtLeast(1).toFloat()
            SolarCycleInfo(preFrac * 0.25f, nextIsSunrise = true)
        }
        else -> {
            val postFrac = (nowMin - ss).toFloat() / (1440 - ss).coerceAtLeast(1).toFloat()
            SolarCycleInfo(0.75f + postFrac * 0.25f, nextIsSunrise = true)
        }
    }
}

private fun parseHHMM(raw: String): Int? {
    val parts = raw.split(":")
    if (parts.size < 2) return null
    val h = parts[0].trim().toIntOrNull() ?: return null
    val m = parts[1].trim().toIntOrNull() ?: return null
    return h * 60 + m
}
