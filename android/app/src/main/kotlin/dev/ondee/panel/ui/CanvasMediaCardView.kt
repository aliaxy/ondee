package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.LyricsPayload
import dev.ondee.panel.protocol.MediaInfo
import dev.ondee.panel.protocol.Widget
import java.util.Locale

data class MediaCardLayout(
    val compact: Boolean,
    val short: Boolean,
    val tall: Boolean = false,
    val wide: Boolean = false,
)

/**
 * Now Playing card with zero-blur dominant-color ambient gradient tint, player source pill,
 * formatted mm:ss progress timestamps, elevated circular play/pause button, optional synced LRC
 * lyrics pane (discrete line highlight updates, zero continuous scroll animation), and adaptive
 * layouts across wide split, tall, standard, and h==1 compact strip.
 */
class CanvasMediaCardView(
    context: Context,
    private val layout: MediaCardLayout,
    private val onMediaOp: (String) -> Unit,
    private val onRequestArt: (String, (Bitmap?) -> Unit) -> Unit,
    private val onRequestLyrics: (String, (LyricsPayload?) -> Unit) -> Unit = { _, cb -> cb(null) },
) : LinearLayout(context), WidgetBindable {
    private val compact: Boolean = layout.compact
    private val short: Boolean = layout.short
    private val tall: Boolean = layout.tall
    private val wide: Boolean = layout.wide

    private val artBox: FrameLayout
    private val artImage: ImageView
    private val artPlaceholder: ImageView
    private val sourceView: TextView
    private val titleView: TextView
    private val artistView: TextView
    private val progressBar: MetricProgressBar
    private val elapsedView: TextView
    private val durationView: TextView
    private val timeRow: LinearLayout
    private val lyricsView: MediaLyricsView
    private val playDrawable = MediaIconDrawable("play", 0xFF0B0E14.toInt())
    private var accentColor = OndeeTheme.ACCENT_SKY
    private var ambientTint: Int? = null
    private var isBorderless: Boolean = false
    private var lastArtHash: String? = null
    private var lastLyricsHash: String? = null
    private var lastMedia: MediaInfo? = null
    private var lastAvailable = false

    val isPlayingLive: Boolean
        get() = lastAvailable && lastMedia?.playing == true && (lastMedia?.durationMs ?: 0L) > 0L

    init {
        orientation = if (short || wide) HORIZONTAL else VERTICAL
        if (short || wide) gravity = Gravity.CENTER_VERTICAL
        applyAmbientBackground(null)
        val padH = OndeeTheme.dp(context, if (compact) 10f else 13f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 8f else 11f)
        setPadding(padH, padV, padH, padV)

        val artSize = OndeeTheme.dp(context, if (tall) 78f else if (compact) 48f else 56f)
        artBox =
            FrameLayout(context).apply {
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = OndeeTheme.SURFACE_ELEVATED,
                        strokeColor = OndeeTheme.BORDER_ACTIVE,
                        radiusDp = if (tall) 10f else 8f,
                    )
                clipToOutline = true
            }
        artPlaceholder =
            ImageView(context).apply {
                setImageDrawable(MediaIconDrawable("music", OndeeTheme.ACCENT_SKY))
            }
        artImage =
            ImageView(context).apply {
                scaleType = ImageView.ScaleType.CENTER_CROP
                visibility = GONE
            }
        val phIcon = OndeeTheme.dp(context, if (tall) 28f else 20f)
        artBox.addView(artPlaceholder, FrameLayout.LayoutParams(phIcon, phIcon, Gravity.CENTER))
        artBox.addView(
            artImage,
            FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT,
            ),
        )

        sourceView =
            TextView(context).apply {
                setTextColor(OndeeTheme.SEMANTIC_CPU)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 8.5f else 9.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                if (tall) gravity = Gravity.CENTER_HORIZONTAL
            }
        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (short) 11.5f else if (tall) 15.5f else if (compact) 14f else 15.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                if (tall) gravity = Gravity.CENTER_HORIZONTAL
            }
        artistView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
                if (tall) gravity = Gravity.CENTER_HORIZONTAL
            }
        progressBar = MetricProgressBar(context)
        elapsedView = makeTimeText(context, Gravity.START)
        durationView = makeTimeText(context, Gravity.END)
        timeRow =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                visibility = GONE
                addView(elapsedView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
                addView(durationView, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            }

        lyricsView =
            MediaLyricsView(
                    context = context,
                    lineSlots = if (wide && tall) 5 else 3,
                    compact = compact,
                )
                .apply { visibility = GONE }

        val btnRow = buildControlsRow(context)
        mountLayout(artSize, btnRow)
    }

    private fun mountLayout(artSize: Int, btnRow: LinearLayout) {
        if (short) {
            val infoCol =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            infoCol.addView(
                titleView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
            infoCol.addView(
                progressBar,
                LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 3.5f)).apply {
                    topMargin = OndeeTheme.dp(context, 4f)
                },
            )
            addView(infoCol, LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
            addView(
                btnRow,
                LayoutParams(OndeeTheme.dp(context, 108f), LayoutParams.MATCH_PARENT).apply {
                    leftMargin = OndeeTheme.dp(context, 7f)
                },
            )
            return
        }

        if (wide) {
            val leftCol =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            mountStandardVerticalInto(leftCol, artSize, btnRow)
            addView(leftCol, LayoutParams(0, LayoutParams.MATCH_PARENT, 1.05f))
            addView(
                lyricsView,
                LayoutParams(0, LayoutParams.MATCH_PARENT, 0.95f).apply {
                    leftMargin = OndeeTheme.dp(context, 10f)
                },
            )
            return
        }

        mountStandardVerticalInto(this, artSize, btnRow)
    }

    private fun mountStandardVerticalInto(
        container: LinearLayout,
        artSize: Int,
        btnRow: LinearLayout,
    ) {
        if (tall && !wide) {
            container.gravity = Gravity.CENTER_HORIZONTAL
            container.addView(
                artBox,
                LayoutParams(artSize, artSize).apply {
                    gravity = Gravity.CENTER_HORIZONTAL
                    topMargin = OndeeTheme.dp(context, 4f)
                },
            )
            container.addView(
                sourceView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 8f)
                },
            )
            container.addView(
                titleView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 2f)
                },
            )
            container.addView(
                artistView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 2f)
                },
            )
        } else {
            val topRow =
                LinearLayout(context).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            val metaCol =
                LinearLayout(context).apply {
                    orientation = VERTICAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            metaCol.addView(
                sourceView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
            metaCol.addView(
                titleView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 1f)
                },
            )
            metaCol.addView(
                artistView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 1f)
                },
            )
            topRow.addView(artBox, LayoutParams(artSize, artSize))
            topRow.addView(
                metaCol,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 9f)
                },
            )
            container.addView(
                topRow,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
        }

        container.addView(
            progressBar,
            LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 4f)).apply {
                topMargin = OndeeTheme.dp(context, if (tall && !wide) 10f else 6f)
            },
        )
        container.addView(
            timeRow,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 2f)
            },
        )
        if (!wide) {
            container.addView(
                lyricsView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 4f)
                },
            )
        }
        container.addView(
            btnRow,
            LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 4f)
            },
        )
    }

    private fun makeTimeText(context: Context, grav: Int): TextView =
        TextView(context).apply {
            setTextColor(OndeeTheme.TEXT_DIM)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 8.5f)
            fontFeatureSettings = "tnum"
            gravity = grav
            maxLines = 1
        }

    private fun buildControlsRow(context: Context): LinearLayout {
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER
            }
        val sideSize = OndeeTheme.dp(context, if (short) 28f else if (tall) 38f else 32f)
        val playSize = OndeeTheme.dp(context, if (short) 30f else if (tall) 46f else 38f)
        val gap = OndeeTheme.dp(context, if (short) 5f else if (tall) 18f else 14f)
        val sideIcon = OndeeTheme.dp(context, if (short) 13f else 15f)
        val playIcon = OndeeTheme.dp(context, if (short) 14f else 17f)

        val prevBtn =
            createCircleBtn(
                context,
                MediaIconDrawable("prev", OndeeTheme.TEXT_PRIMARY),
                sideIcon,
                hero = false,
            ) {
                onMediaOp("prev")
            }
        val playBtn =
            createCircleBtn(context, playDrawable, playIcon, hero = true) {
                onMediaOp("play_pause")
            }
        val nextBtn =
            createCircleBtn(
                context,
                MediaIconDrawable("next", OndeeTheme.TEXT_PRIMARY),
                sideIcon,
                hero = false,
            ) {
                onMediaOp("next")
            }

        row.addView(prevBtn, LayoutParams(sideSize, sideSize))
        row.addView(
            playBtn,
            LayoutParams(playSize, playSize).apply {
                leftMargin = gap
                rightMargin = gap
            },
        )
        row.addView(nextBtn, LayoutParams(sideSize, sideSize))
        return row
    }

    private fun createCircleBtn(
        context: Context,
        drawable: MediaIconDrawable,
        iconPx: Int,
        hero: Boolean,
        onClick: () -> Unit,
    ): FrameLayout {
        val normalBg =
            if (hero) {
                OndeeTheme.roundedCardDrawable(
                    context,
                    fillColor = OndeeTheme.TEXT_PRIMARY,
                    strokeColor = OndeeTheme.TEXT_PRIMARY,
                    radiusDp = 999f,
                    strokeWidthDp = 0f,
                )
            } else {
                OndeeTheme.roundedCardDrawable(
                    context,
                    fillColor = OndeeTheme.SURFACE_ELEVATED,
                    strokeColor = OndeeTheme.BORDER_ACTIVE,
                    radiusDp = 999f,
                    strokeWidthDp = 0.8f,
                )
            }
        val pressedBg =
            OndeeTheme.roundedCardDrawable(
                context,
                fillColor = if (hero) OndeeTheme.ACCENT_MOON else OndeeTheme.SURFACE_PRESSED,
                strokeColor = OndeeTheme.ACCENT_SKY,
                radiusDp = 999f,
                strokeWidthDp = 1f,
            )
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
                        v.scaleX = 0.93f
                        v.scaleY = 0.93f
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
        if (isBorderless != widget.borderless) {
            isBorderless = widget.borderless
            applyAmbientBackground(ambientTint)
        }
        accentColor = OndeeTheme.parseColorOrNull(widget.color) ?: OndeeTheme.ACCENT_SKY
        val media = widget.media
        lastMedia = media
        lastAvailable = widget.available && widget.value.isNotEmpty()

        if (lastAvailable && media != null) {
            val appName = widget.meta.ifEmpty { "MEDIA" }.uppercase(Locale.US)
            val stateStr = if (media.playing) "● $appName · PLAYING" else "$appName · PAUSED"
            sourceView.text = stateStr
            sourceView.setTextColor(
                if (media.playing) OndeeTheme.SEMANTIC_CPU else OndeeTheme.TEXT_SECONDARY
            )
            titleView.text = widget.value
            titleView.setTextColor(OndeeTheme.TEXT_PRIMARY)
            artistView.text = widget.sub
            artistView.visibility = if (widget.sub.isEmpty()) GONE else VISIBLE
            playDrawable.setIcon(if (media.playing) "pause" else "play", 0xFF0B0E14.toInt())
            updateArt(media.art)
            updateLyrics(if (media.showLyrics) media.lyricsHash else "")
        } else {
            sourceView.text = "MEDIA"
            sourceView.setTextColor(OndeeTheme.TEXT_DIM)
            titleView.text = widget.label.ifEmpty { context.getString(R.string.media_idle) }
            titleView.setTextColor(OndeeTheme.TEXT_SECONDARY)
            artistView.text = context.getString(R.string.media_controls_ready)
            artistView.visibility = VISIBLE
            playDrawable.setIcon("play", 0xFF0B0E14.toInt())
            updateArt("")
            updateLyrics("")
        }
        tickProgress(System.currentTimeMillis())
    }

    fun tickProgress(nowMs: Long) {
        val m = lastMedia
        val barCol = ambientTint ?: accentColor
        if (!lastAvailable || m == null || m.durationMs <= 0L) {
            progressBar.setProgress(0f, barCol)
            timeRow.visibility = GONE
            lyricsView.visibility = GONE
            return
        }
        val elapsed =
            if (m.playing && m.updatedAtMs > 0L) (nowMs - m.updatedAtMs).coerceAtLeast(0L) else 0L
        val pos = (m.positionMs + elapsed).coerceIn(0L, m.durationMs)
        progressBar.setProgress(pos.toFloat() / m.durationMs.toFloat(), barCol)
        if (!short) {
            timeRow.visibility = VISIBLE
            val elTxt = formatDurationMs(pos)
            val duTxt = formatDurationMs(m.durationMs)
            if (elapsedView.text.toString() != elTxt) elapsedView.text = elTxt
            if (durationView.text.toString() != duTxt) durationView.text = duTxt
            if (m.showLyrics && m.lyricsHash.isNotEmpty()) {
                lyricsView.updatePosition(pos, accentColor)
            } else {
                lyricsView.visibility = GONE
            }
        }
    }

    private fun updateLyrics(hash: String) {
        if (short) return
        if (hash == lastLyricsHash) return
        lastLyricsHash = hash
        if (hash.isEmpty()) {
            lyricsView.setLines(emptyList())
            return
        }
        lyricsView.setLines(emptyList())
        onRequestLyrics(hash) { payload ->
            if (lastLyricsHash == hash) {
                if (payload != null && payload.synced && payload.lines.isNotEmpty()) {
                    lyricsView.setLines(payload.lines)
                    tickProgress(System.currentTimeMillis())
                } else {
                    lyricsView.setLines(emptyList())
                }
            }
        }
    }

    private fun updateArt(hash: String) {
        if (short) return
        if (hash == lastArtHash) return
        lastArtHash = hash
        if (hash.isEmpty()) {
            artImage.setImageDrawable(null)
            artImage.visibility = GONE
            artPlaceholder.visibility = VISIBLE
            ambientTint = null
            applyAmbientBackground(null)
            return
        }
        artImage.visibility = GONE
        artPlaceholder.visibility = VISIBLE
        onRequestArt(hash) { bmp ->
            if (lastArtHash == hash && bmp != null) {
                artImage.setImageBitmap(bmp)
                artImage.visibility = VISIBLE
                artPlaceholder.visibility = GONE
                val tint = sampleDominantColor(bmp)
                ambientTint = tint
                applyAmbientBackground(tint)
                tickProgress(System.currentTimeMillis())
            }
        }
    }

    private fun applyAmbientBackground(tint: Int?) {
        val topColor =
            if (tint != null) {
                OndeeTheme.blendColor(OndeeTheme.SURFACE, tint, 0.28f)
            } else {
                0xFF192236.toInt()
            }
        val borderColor =
            if (tint != null) {
                OndeeTheme.blendColor(OndeeTheme.BORDER, tint, 0.35f)
            } else {
                OndeeTheme.BORDER
            }
        background =
            GradientDrawable(
                    GradientDrawable.Orientation.TL_BR,
                    intArrayOf(topColor, OndeeTheme.SURFACE),
                )
                .apply {
                    shape = GradientDrawable.RECTANGLE
                    cornerRadius = OndeeTheme.dpF(context, if (compact) 9f else 11f)
                    if (!isBorderless) {
                        setStroke(OndeeTheme.dp(context, 1f).coerceAtLeast(1), borderColor)
                    }
                }
    }

    private fun sampleDominantColor(bmp: Bitmap): Int {
        val w = bmp.width
        val h = bmp.height
        if (w <= 0 || h <= 0) return accentColor
        var rSum = 0L
        var gSum = 0L
        var bSum = 0L
        var count = 0L
        for (gy in 1..5) {
            val y = (h * gy / 6).coerceIn(0, h - 1)
            for (gx in 1..5) {
                val x = (w * gx / 6).coerceIn(0, w - 1)
                val px = bmp.getPixel(x, y)
                val r = Color.red(px)
                val g = Color.green(px)
                val b = Color.blue(px)
                val luma = (r * 3 + g * 6 + b) / 10
                if (luma in 30..225) {
                    rSum += r
                    gSum += g
                    bSum += b
                    count++
                }
            }
        }
        if (count == 0L) return accentColor
        return Color.rgb((rSum / count).toInt(), (gSum / count).toInt(), (bSum / count).toInt())
    }

    private fun formatDurationMs(ms: Long): String {
        val sec = (ms / 1000L).coerceAtLeast(0L)
        return String.format(Locale.US, "%02d:%02d", sec / 60L, sec % 60L)
    }
}
