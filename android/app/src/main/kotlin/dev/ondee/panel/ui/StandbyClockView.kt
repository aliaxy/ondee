package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Typeface
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.WeatherInfo
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.roundToInt

/**
 * Pure-Canvas retro split-flap clock view drawing HH and MM cards with a crisp horizontal hinge
 * line. Redraws strictly when the rendered HH or MM string changes (zero continuous animation).
 */
class FlipClockCanvasView(context: Context) : View(context) {
    private val cardPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0xFF141A24.toInt()
            style = Paint.Style.FILL
        }
    private val borderPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0xFF283449.toInt()
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 1.2f)
        }
    private val hingePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.STANDBY_BG
            style = Paint.Style.STROKE
            strokeWidth = OndeeTheme.dpF(context, 2.2f)
        }
    private val digitPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.STANDBY_TIME
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            textAlign = Paint.Align.CENTER
            fontFeatureSettings = "tnum"
        }
    private val colonPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = OndeeTheme.STANDBY_SUB
            style = Paint.Style.FILL
        }

    private val topSheenPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0x0BFFFFFF
            style = Paint.Style.FILL
        }
    private val botShadePaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0x38000000
            style = Paint.Style.FILL
        }
    private val notchPaint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0x30FFFFFF
            style = Paint.Style.FILL
        }
    private val clipPath = Path()
    private val halfRect = RectF()
    private val rectLeft = RectF()
    private val rectRight = RectF()
    private val cornerPx = OndeeTheme.dpF(context, 12f)
    private var hours = "00"
    private var minutes = "00"

    fun applyThemeColors() {
        cardPaint.color = OndeeTheme.current.flipCardFill
        borderPaint.color = OndeeTheme.current.flipCardBorder
        digitPaint.color = OndeeTheme.STANDBY_TIME
        colonPaint.color = OndeeTheme.STANDBY_SUB
        invalidate()
    }

    fun setTimeParts(hh: String, mm: String) {
        if (hours == hh && minutes == mm) return
        hours = hh
        minutes = mm
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        if (w <= 4f || h <= 4f) return

        val gap = (w * 0.06f).coerceIn(OndeeTheme.dpF(context, 10f), OndeeTheme.dpF(context, 24f))
        val tileW = ((w - gap) / 2f).coerceAtMost(h * 1.15f)
        val tileH = (h * 0.92f).coerceAtMost(tileW * 0.98f)
        val totalW = tileW * 2f + gap
        val startX = (w - totalW) * 0.5f
        val startY = (h - tileH) * 0.5f

        rectLeft.set(startX, startY, startX + tileW, startY + tileH)
        rectRight.set(startX + tileW + gap, startY, startX + tileW * 2f + gap, startY + tileH)

        digitPaint.textSize = tileH * 0.64f
        val fm = digitPaint.fontMetrics
        val baseline = startY + tileH * 0.5f - (fm.ascent + fm.descent) * 0.5f

        drawTile(canvas, rectLeft, hours, baseline)
        drawTile(canvas, rectRight, minutes, baseline)

        val cx = startX + tileW + gap * 0.5f
        val dotR = (tileH * 0.032f).coerceAtLeast(2.2f)
        canvas.drawCircle(cx, startY + tileH * 0.36f, dotR, colonPaint)
        canvas.drawCircle(cx, startY + tileH * 0.64f, dotR, colonPaint)
    }

    private fun drawTile(canvas: Canvas, rect: RectF, text: String, baseline: Float) {
        canvas.drawRoundRect(rect, cornerPx, cornerPx, cardPaint)
        val midY = rect.centerY()
        clipPath.reset()
        clipPath.addRoundRect(rect, cornerPx, cornerPx, Path.Direction.CW)
        canvas.save()
        canvas.clipPath(clipPath)
        halfRect.set(rect.left, rect.top, rect.right, midY)
        canvas.drawRect(halfRect, topSheenPaint)
        halfRect.set(rect.left, midY, rect.right, rect.bottom)
        canvas.drawRect(halfRect, botShadePaint)
        canvas.restore()
        canvas.drawRoundRect(rect, cornerPx, cornerPx, borderPaint)
        canvas.drawText(text, rect.centerX(), baseline, digitPaint)
        canvas.drawLine(rect.left + 1f, midY, rect.right - 1f, midY, hingePaint)
        val notchW = OndeeTheme.dpF(context, 3f)
        val notchH = OndeeTheme.dpF(context, 6f)
        canvas.drawRect(
            rect.left + 1f,
            midY - notchH * 0.5f,
            rect.left + 1f + notchW,
            midY + notchH * 0.5f,
            notchPaint,
        )
        canvas.drawRect(
            rect.right - 1f - notchW,
            midY - notchH * 0.5f,
            rect.right - 1f,
            midY + notchH * 0.5f,
            notchPaint,
        )
    }
}

/**
 * Fullscreen pure-black low-glare standby clock supporting 3 styles:
 * - "minimal": large light digits + date + subtle status
 * - "flip": pure-Canvas retro split-flap tiles (redraws only on digit change)
 * - "info": large digits + date + cached weather (auto-hidden when null/stale > 3h) + status
 */
class StandbyClockView(
    context: Context,
    private val onTapExit: () -> Unit,
    private val onCycleStyle: (String) -> Unit,
) : FrameLayout(context) {
    private val centerCol: LinearLayout
    private val digitalTimeView: TextView
    private val flipClockView: FlipClockCanvasView
    private val dateView: TextView
    private val weatherRow: LinearLayout
    private val weatherIconDrawable = WeatherIconDrawable()
    private val weatherIconView: ImageView
    private val weatherTextView: TextView
    private val statusRow: LinearLayout
    private val statusDot: View
    private val statusLabel: TextView
    private val stylePill: TextView

    private val hhFmt = SimpleDateFormat("HH", Locale.getDefault())
    private val mmFmt = SimpleDateFormat("mm", Locale.getDefault())
    private val dateFmt = OndeeTheme.localizedShortDateFormat()

    private var currentStyle = STYLE_MINIMAL
    private var currentWeather: WeatherInfo? = null

    init {
        setBackgroundColor(OndeeTheme.STANDBY_BG)
        visibility = GONE
        isClickable = true
        isLongClickable = true
        setOnClickListener { onTapExit() }
        setOnLongClickListener {
            cycleToNextStyle()
            true
        }

        centerCol =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
            }

        digitalTimeView =
            TextView(context).apply {
                setTextColor(OndeeTheme.STANDBY_TIME)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 72f)
                typeface = Typeface.create("sans-serif-light", Typeface.NORMAL)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                gravity = Gravity.CENTER
            }

        flipClockView = FlipClockCanvasView(context).apply { visibility = GONE }

        dateView =
            TextView(context).apply {
                setTextColor(OndeeTheme.STANDBY_SUB)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f)
                gravity = Gravity.CENTER
            }

        weatherRow =
            LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER
                background =
                    GlassPillDrawable(
                        context = context,
                        topFill = 0x0CFFFFFF,
                        bottomFill = 0x08FFFFFF,
                        strokeColor = 0x29B4C8E6,
                        radiusDp = 999f,
                        strokeWidthDp = 0.85f,
                    )
                val ph = OndeeTheme.dp(context, 12f)
                val pv = OndeeTheme.dp(context, 4f)
                setPadding(ph, pv, ph, pv)
                visibility = GONE
            }
        val iconPx = OndeeTheme.dp(context, 20f)
        weatherIconView =
            ImageView(context).apply {
                setImageDrawable(weatherIconDrawable)
            }
        weatherTextView =
            TextView(context).apply {
                setTextColor(OndeeTheme.STANDBY_TIME)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
                fontFeatureSettings = "tnum"
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        weatherRow.addView(weatherIconView, LinearLayout.LayoutParams(iconPx, iconPx))
        weatherRow.addView(
            weatherTextView,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 6f)
            },
        )

        statusRow =
            LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER
            }
        statusDot =
            View(context).apply {
                background = OndeeTheme.circleDrawable(OndeeTheme.TEXT_DIM)
            }
        statusLabel =
            TextView(context).apply {
                text = context.getString(R.string.standby_offline)
                setTextColor(OndeeTheme.STANDBY_SUB)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            }
        val sDot = OndeeTheme.dp(context, 6f)
        statusRow.addView(
            statusDot,
            LinearLayout.LayoutParams(sDot, sDot).apply {
                rightMargin = OndeeTheme.dp(context, 6f)
            },
        )
        statusRow.addView(statusLabel)

        centerCol.addView(digitalTimeView)
        centerCol.addView(
            flipClockView,
            LinearLayout.LayoutParams(OndeeTheme.dp(context, 310f), OndeeTheme.dp(context, 138f)),
        )
        centerCol.addView(
            dateView,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )
        centerCol.addView(
            weatherRow,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 10f)
            },
        )
        centerCol.addView(
            statusRow,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 12f)
            },
        )

        addView(
            centerCol,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.CENTER),
        )

        stylePill =
            TextView(context).apply {
                setTextColor(OndeeTheme.STANDBY_SUB)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f)
                val ph = OndeeTheme.dp(context, 10f)
                val pv = OndeeTheme.dp(context, 4f)
                setPadding(ph, pv, ph, pv)
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = 0xFF0C1018.toInt(),
                        strokeColor = 0xFF1F293B.toInt(),
                        radiusDp = 999f,
                        strokeWidthDp = 0.8f,
                    )
                setOnClickListener { cycleToNextStyle() }
            }
        addView(
            stylePill,
            LayoutParams(
                    LayoutParams.WRAP_CONTENT,
                    LayoutParams.WRAP_CONTENT,
                    Gravity.BOTTOM or Gravity.END,
                )
                .apply {
                    val m = OndeeTheme.dp(context, 12f)
                    setMargins(m, m, m, m)
                },
        )
        applyStyleLayout()
        tickClock(Date())
    }

    fun applyThemeColors() {
        setBackgroundColor(OndeeTheme.STANDBY_BG)
        digitalTimeView.setTextColor(OndeeTheme.STANDBY_TIME)
        dateView.setTextColor(OndeeTheme.STANDBY_SUB)
        weatherTextView.setTextColor(OndeeTheme.STANDBY_TIME)
        statusLabel.setTextColor(OndeeTheme.STANDBY_SUB)
        stylePill.setTextColor(OndeeTheme.STANDBY_SUB)
        flipClockView.applyThemeColors()
    }

    fun updateState(
        style: String,
        weather: WeatherInfo?,
        manualOnline: Boolean,
        hostName: String?,
    ) {
        val norm = normalizeStyle(style)
        currentWeather = weather
        if (currentStyle != norm) {
            currentStyle = norm
            applyStyleLayout()
        } else {
            refreshWeatherRow()
        }

        if (manualOnline) {
            statusDot.background = OndeeTheme.circleDrawable(OndeeTheme.STATUS_ONLINE)
            val txt =
                if (!hostName.isNullOrBlank()) {
                    context.getString(R.string.standby_manual_host, hostName)
                } else {
                    context.getString(R.string.standby_manual)
                }
            if (statusLabel.text.toString() != txt) statusLabel.text = txt
        } else {
            statusDot.background = OndeeTheme.circleDrawable(OndeeTheme.TEXT_DIM)
            val txt = context.getString(R.string.standby_offline)
            if (statusLabel.text.toString() != txt) statusLabel.text = txt
        }
    }

    fun tickClock(now: Date) {
        val hh = hhFmt.format(now)
        val mm = mmFmt.format(now)
        val hhmm = "$hh:$mm"
        if (digitalTimeView.text.toString() != hhmm) {
            val sb = SpannableStringBuilder(hhmm)
            sb.setSpan(
                ForegroundColorSpan(OndeeTheme.withAlpha(OndeeTheme.STANDBY_TIME, 0x73)),
                hh.length,
                hh.length + 1,
                Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
            )
            digitalTimeView.text = sb
        }
        flipClockView.setTimeParts(hh, mm)
        val dStr = dateFmt.format(now)
        if (dateView.text.toString() != dStr) dateView.text = dStr
    }

    private fun cycleToNextStyle() {
        val next =
            when (currentStyle) {
                STYLE_MINIMAL -> STYLE_FLIP
                STYLE_FLIP -> STYLE_INFO
                else -> STYLE_MINIMAL
            }
        currentStyle = next
        applyStyleLayout()
        onCycleStyle(next)
    }

    private fun applyStyleLayout() {
        val isFlip = currentStyle == STYLE_FLIP
        digitalTimeView.visibility = if (isFlip) GONE else VISIBLE
        flipClockView.visibility = if (isFlip) VISIBLE else GONE
        digitalTimeView.setTextSize(
            TypedValue.COMPLEX_UNIT_SP,
            if (currentStyle == STYLE_INFO) 60f else 72f,
        )
        stylePill.text =
            when (currentStyle) {
                STYLE_FLIP -> context.getString(R.string.standby_style_flip)
                STYLE_INFO -> context.getString(R.string.standby_style_info)
                else -> context.getString(R.string.standby_style_minimal)
            }
        refreshWeatherRow()
    }

    private fun refreshWeatherRow() {
        val wx = currentWeather
        if (currentStyle == STYLE_INFO && wx != null) {
            weatherRow.visibility = VISIBLE
            weatherIconDrawable.setIcon(wx.icon)
            val u = if (wx.unit == "f") "°F" else "°C"
            val cityPrefix = if (wx.city.isNotEmpty()) "${wx.city} · " else ""
            val condPart = if (wx.condition.isNotEmpty()) " ${wx.condition}" else ""
            val txt =
                "$cityPrefix${wx.temp.roundToInt()}$u$condPart · ${wx.lo.roundToInt()}°/${wx.hi.roundToInt()}°"
            if (weatherTextView.text.toString() != txt) weatherTextView.text = txt
        } else {
            weatherRow.visibility = GONE
        }
    }

    companion object {
        const val STYLE_MINIMAL = "minimal"
        const val STYLE_FLIP = "flip"
        const val STYLE_INFO = "info"

        fun normalizeStyle(raw: String?): String =
            when (raw?.trim()?.lowercase()) {
                STYLE_FLIP -> STYLE_FLIP
                STYLE_INFO -> STYLE_INFO
                else -> STYLE_MINIMAL
            }
    }
}
