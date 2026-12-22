package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Typeface
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.MediaInfo
import dev.ondee.panel.protocol.Widget

/**
 * Pure-View Now Playing card supporting both compact 1-row strips (h == 1, min 4x1) and full
 * cover + progress + control layouts (h >= 2). Interpolates playback progress locally between
 * low-frequency host snapshots and keeps 3 working media buttons even when no track metadata is
 * reported.
 */
class CanvasMediaCardView(
    context: Context,
    private val compact: Boolean,
    private val short: Boolean,
    private val onMediaOp: (String) -> Unit,
    private val onRequestArt: (String, (Bitmap?) -> Unit) -> Unit,
) : LinearLayout(context), WidgetBindable {
    private val artBox: FrameLayout
    private val artImage: ImageView
    private val artPlaceholder: ImageView
    private val titleView: TextView
    private val artistView: TextView
    private val progressBar: MetricProgressBar
    private val playDrawable = MediaIconDrawable("play", OndeeTheme.TEXT_PRIMARY)
    private var accentColor = OndeeTheme.ACCENT_SKY
    private var lastArtHash: String? = null
    private var lastMedia: MediaInfo? = null
    private var lastAvailable = false

    val isPlayingLive: Boolean
        get() = lastAvailable && lastMedia?.playing == true && (lastMedia?.durationMs ?: 0L) > 0L

    init {
        orientation = if (short) HORIZONTAL else VERTICAL
        if (short) gravity = Gravity.CENTER_VERTICAL
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        val padH = OndeeTheme.dp(context, if (compact) 9f else 12f)
        val padV = OndeeTheme.dp(context, if (short) 5f else if (compact) 7f else 10f)
        setPadding(padH, padV, padH, padV)

        val artSize = OndeeTheme.dp(context, if (compact) 40f else 48f)
        artBox =
            FrameLayout(context).apply {
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = context,
                        fillColor = OndeeTheme.SURFACE_ELEVATED,
                        strokeColor = OndeeTheme.BORDER,
                        radiusDp = 7f,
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
        val phIcon = OndeeTheme.dp(context, 18f)
        artBox.addView(artPlaceholder, FrameLayout.LayoutParams(phIcon, phIcon, Gravity.CENTER))
        artBox.addView(
            artImage,
            FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT,
            ),
        )

        titleView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(
                    TypedValue.COMPLEX_UNIT_SP,
                    if (short) 11.5f else if (compact) 13f else 14.5f,
                )
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        artistView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        progressBar = MetricProgressBar(context)

        val btnRow = buildControlsRow(context)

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
                titleView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
            )
            metaCol.addView(
                artistView,
                LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                    topMargin = OndeeTheme.dp(context, 2f)
                },
            )
            topRow.addView(artBox, LayoutParams(artSize, artSize))
            topRow.addView(
                metaCol,
                LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 8f)
                },
            )
            addView(topRow, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            addView(
                progressBar,
                LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(context, 4.5f)).apply {
                    topMargin = OndeeTheme.dp(context, 7f)
                    bottomMargin = OndeeTheme.dp(context, 7f)
                },
            )
            addView(btnRow, LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        }
    }

    private fun buildControlsRow(context: Context): LinearLayout {
        val row =
            LinearLayout(context).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val gap = OndeeTheme.dp(context, if (short) 4f else 6f)
        val iconPx = OndeeTheme.dp(context, if (short) 14f else 17f)
        val prevBtn =
            createControlBtn(context, MediaIconDrawable("prev", OndeeTheme.TEXT_PRIMARY), iconPx) {
                onMediaOp("prev")
            }
        val playBtn =
            createControlBtn(context, playDrawable, iconPx) {
                onMediaOp("play_pause")
            }
        val nextBtn =
            createControlBtn(context, MediaIconDrawable("next", OndeeTheme.TEXT_PRIMARY), iconPx) {
                onMediaOp("next")
            }
        row.addView(prevBtn, LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
        row.addView(
            playBtn,
            LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply { leftMargin = gap },
        )
        row.addView(
            nextBtn,
            LayoutParams(0, LayoutParams.MATCH_PARENT, 1f).apply { leftMargin = gap },
        )
        return row
    }

    private fun createControlBtn(
        context: Context,
        drawable: MediaIconDrawable,
        iconPx: Int,
        onClick: () -> Unit,
    ): FrameLayout {
        val normalBg = OndeeTheme.glassTileDrawable(context, null, pressed = false, radiusDp = 7f)
        val pressedBg =
            OndeeTheme.glassTileDrawable(
                context,
                OndeeTheme.ACCENT_SKY,
                pressed = true,
                radiusDp = 7f,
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
                        v.scaleX = 0.95f
                        v.scaleY = 0.95f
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
        accentColor = OndeeTheme.parseColorOrNull(widget.color) ?: OndeeTheme.ACCENT_SKY
        val media = widget.media
        lastMedia = media
        lastAvailable = widget.available && widget.value.isNotEmpty()

        if (lastAvailable && media != null) {
            titleView.text = widget.value
            titleView.setTextColor(OndeeTheme.TEXT_PRIMARY)
            val subText =
                when {
                    widget.sub.isNotEmpty() && widget.meta.isNotEmpty() ->
                        "${widget.sub} · ${widget.meta}"
                    widget.sub.isNotEmpty() -> widget.sub
                    else -> widget.meta
                }
            artistView.text = subText
            artistView.visibility = if (subText.isEmpty()) GONE else VISIBLE
            playDrawable.setIcon(
                if (media.playing) "pause" else "play",
                if (media.playing) accentColor else OndeeTheme.TEXT_PRIMARY,
            )
            updateArt(media.art)
        } else {
            titleView.text = widget.label.ifEmpty { context.getString(R.string.media_idle) }
            titleView.setTextColor(OndeeTheme.TEXT_SECONDARY)
            artistView.text = context.getString(R.string.media_controls_ready)
            artistView.visibility = VISIBLE
            playDrawable.setIcon("play", OndeeTheme.TEXT_PRIMARY)
            updateArt("")
        }
        tickProgress(System.currentTimeMillis())
    }

    fun tickProgress(nowMs: Long) {
        val m = lastMedia
        if (!lastAvailable || m == null || m.durationMs <= 0L) {
            progressBar.setProgress(0f, accentColor)
            return
        }
        val elapsed =
            if (m.playing && m.updatedAtMs > 0L) (nowMs - m.updatedAtMs).coerceAtLeast(0L) else 0L
        val pos = (m.positionMs + elapsed).coerceIn(0L, m.durationMs)
        progressBar.setProgress(pos.toFloat() / m.durationMs.toFloat(), accentColor)
    }

    private fun updateArt(hash: String) {
        if (short) return
        if (hash == lastArtHash) return
        lastArtHash = hash
        if (hash.isEmpty()) {
            artImage.setImageDrawable(null)
            artImage.visibility = GONE
            artPlaceholder.visibility = VISIBLE
            return
        }
        artImage.visibility = GONE
        artPlaceholder.visibility = VISIBLE
        onRequestArt(hash) { bmp ->
            if (lastArtHash == hash && bmp != null) {
                artImage.setImageBitmap(bmp)
                artImage.visibility = VISIBLE
                artPlaceholder.visibility = GONE
            }
        }
    }
}
