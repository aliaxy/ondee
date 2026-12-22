package dev.ondee.panel.ui

import android.content.Context
import android.graphics.Bitmap
import android.os.SystemClock
import android.util.TypedValue
import android.view.Gravity
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.protocol.Widget
import kotlin.random.Random

/**
 * Low-memory photo carousel frame for WidgetKind.PHOTO. Strictly retains at most 1 decoded RGB_565
 * Bitmap in memory and releases/recycles it immediately when detached or dematerialized so LX04
 * stays well inside the < 30 MB PSS budget.
 */
class CanvasPhotoCardView(
    context: Context,
    private val compact: Boolean,
    private val onRequestPhoto: (String, (Bitmap?) -> Unit) -> Unit,
) : FrameLayout(context), WidgetBindable {
    private val imageView: ImageView
    private val emptyCol: LinearLayout
    private val emptyText: TextView

    private var hashes: List<String> = emptyList()
    private var order: List<Int> = emptyList()
    private var orderIdx = 0
    private var intervalMs = 15_000L
    private var shuffle = false
    private var lastAdvanceElapsedMs = 0L
    private var activeHash: String = ""
    private var currentBitmap: Bitmap? = null
    private var lastManifestKey: String = ""

    val hasSlideshow: Boolean
        get() = hashes.size > 1

    init {
        background = OndeeTheme.roundedCardDrawable(context, radiusDp = if (compact) 9f else 11f)
        clipToOutline = true
        isClickable = true

        imageView =
            ImageView(context).apply {
                scaleType = ImageView.ScaleType.CENTER_CROP
                visibility = GONE
            }
        addView(
            imageView,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )

        emptyCol =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                val pad = OndeeTheme.dp(context, 10f)
                setPadding(pad, pad, pad, pad)
            }
        val iconPx = OndeeTheme.dp(context, 24f)
        val iconView =
            ImageView(context).apply {
                setImageDrawable(MediaIconDrawable("photo", OndeeTheme.TEXT_DIM))
            }
        emptyText =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_DIM)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 10.5f else 12f)
                gravity = Gravity.CENTER
                maxLines = 2
            }
        emptyCol.addView(iconView, LinearLayout.LayoutParams(iconPx, iconPx))
        emptyCol.addView(
            emptyText,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 5f)
            },
        )
        addView(emptyCol, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))

        setOnClickListener {
            if (hashes.size > 1) {
                advanceNext()
            }
        }
    }

    override fun bind(widget: Widget) {
        val info = widget.photo
        val nextHashes = info?.items?.map { it.hash }.orEmpty()
        val nextFit = info?.fit ?: "cover"
        val nextInterval = ((info?.intervalSec ?: 15).coerceIn(5, 3600)) * 1000L
        val nextShuffle = info?.shuffle ?: false
        val errCode = info?.error.orEmpty()

        imageView.scaleType =
            if (nextFit == "contain") {
                ImageView.ScaleType.FIT_CENTER
            } else {
                ImageView.ScaleType.CENTER_CROP
            }
        intervalMs = nextInterval

        val manifestKey = "${nextHashes.joinToString(",")}|$nextShuffle|$errCode"
        if (manifestKey == lastManifestKey && (currentBitmap != null || nextHashes.isEmpty())) {
            return
        }
        lastManifestKey = manifestKey
        hashes = nextHashes
        shuffle = nextShuffle

        if (hashes.isEmpty()) {
            releaseCurrentBitmap()
            activeHash = ""
            imageView.visibility = GONE
            emptyCol.visibility = VISIBLE
            emptyText.text =
                when (errCode) {
                    "no_dir" -> context.getString(R.string.photo_no_dir)
                    "invalid_dir" -> context.getString(R.string.photo_invalid_dir)
                    else -> context.getString(R.string.photo_empty)
                }
            return
        }

        emptyCol.visibility = GONE
        rebuildOrder()
        orderIdx = 0
        loadAtCurrentOrder()
    }

    fun tickSlideshow(nowElapsedMs: Long = SystemClock.elapsedRealtime()) {
        if (hashes.size <= 1) return
        if (lastAdvanceElapsedMs == 0L) {
            lastAdvanceElapsedMs = nowElapsedMs
            return
        }
        if (nowElapsedMs - lastAdvanceElapsedMs >= intervalMs) {
            advanceNext()
        }
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        activeHash = ""
        releaseCurrentBitmap()
    }

    private fun advanceNext() {
        if (order.isEmpty()) return
        orderIdx++
        if (orderIdx >= order.size) {
            rebuildOrder()
            orderIdx = 0
        }
        loadAtCurrentOrder()
    }

    private fun rebuildOrder() {
        val list = hashes.indices.toMutableList()
        if (shuffle && list.size > 1) {
            list.shuffle(Random.Default)
        }
        order = list
    }

    private fun loadAtCurrentOrder() {
        val targetHash = hashes.getOrNull(order.getOrElse(orderIdx) { 0 }) ?: return
        lastAdvanceElapsedMs = SystemClock.elapsedRealtime()
        activeHash = targetHash
        onRequestPhoto(targetHash) { bmp ->
            if (!isAttachedToWindow || activeHash != targetHash) {
                bmp?.recycle()
                return@onRequestPhoto
            }
            if (bmp == null) return@onRequestPhoto
            val prev = currentBitmap
            currentBitmap = bmp
            imageView.setImageBitmap(bmp)
            imageView.visibility = VISIBLE
            emptyCol.visibility = GONE
            if (prev != null && prev !== bmp && !prev.isRecycled) {
                prev.recycle()
            }
        }
    }

    private fun releaseCurrentBitmap() {
        imageView.setImageDrawable(null)
        val prev = currentBitmap
        currentBitmap = null
        if (prev != null && !prev.isRecycled) {
            prev.recycle()
        }
    }
}
