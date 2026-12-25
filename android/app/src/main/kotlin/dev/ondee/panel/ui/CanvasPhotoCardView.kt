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
    private val counterPill: TextView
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
        background = OndeeTheme.glassCardDrawable(context, radiusDp = if (compact) 13f else 14f)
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
        counterPill =
            TextView(context).apply {
                setTextColor(0xFFF4F8FF.toInt())
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 9.5f else 10.5f)
                typeface =
                    android.graphics.Typeface.create(
                        "sans-serif-medium",
                        android.graphics.Typeface.BOLD,
                    )
                fontFeatureSettings = "tnum"
                background =
                    GlassPillDrawable(
                        context = context,
                        topFill = 0x94080E1A.toInt(),
                        bottomFill = 0xA8080E1A.toInt(),
                        strokeColor = 0x48FFFFFF,
                        radiusDp = 999f,
                        strokeWidthDp = 0.8f,
                    )
                val ph = OndeeTheme.dp(context, 8f)
                val pv = OndeeTheme.dp(context, 2.5f)
                setPadding(ph, pv, ph, pv)
                visibility = GONE
            }
        addView(
            counterPill,
            LayoutParams(
                    LayoutParams.WRAP_CONTENT,
                    LayoutParams.WRAP_CONTENT,
                    Gravity.BOTTOM or Gravity.END,
                )
                .apply {
                    val m = OndeeTheme.dp(context, 8f)
                    setMargins(m, m, m, m)
                },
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
            counterPill.visibility = GONE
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
            if (hashes.size > 1) {
                val cur = (orderIdx + 1).coerceIn(1, hashes.size)
                counterPill.text =
                    String.format(java.util.Locale.US, "%02d / %02d", cur, hashes.size)
                counterPill.visibility = VISIBLE
            } else {
                counterPill.visibility = GONE
            }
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
