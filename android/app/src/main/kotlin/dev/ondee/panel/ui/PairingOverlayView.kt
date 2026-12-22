package dev.ondee.panel.ui

import android.app.AlertDialog
import android.content.Context
import android.graphics.Typeface
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.text.InputType
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import dev.ondee.panel.R
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.net.DiscoveredHost
import dev.ondee.panel.net.OndeApiClient
import dev.ondee.panel.net.UdpDiscoveryClient
import dev.ondee.panel.protocol.PairRequest
import dev.ondee.panel.protocol.PairStatus
import dev.ondee.panel.protocol.PairingCode
import dev.ondee.panel.protocol.ProtocolConstants
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger

/**
 * Full-screen dark pairing overlay:
 * 1) Automatic UDP 9092 LAN discovery + Manual IP:Port entry
 * 2) 6-digit fingerprint-derived confirmation code + 120s countdown + single-use token handoff
 */
class PairingOverlayView(
    context: Context,
    private val deviceId: String,
    private val apiClient: OndeApiClient,
    private val discoveryClient: UdpDiscoveryClient,
    private val onPaired: (PairedHost) -> Unit,
    private val onDismiss: () -> Unit,
) : FrameLayout(context) {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val worker = Executors.newSingleThreadExecutor { r ->
        Thread(r, "ondee-pair-worker").apply { isDaemon = true }
    }
    private val sessionGen = AtomicInteger(0)

    private var discoveryHandle: AutoCloseable? = null
    private val discoveredMap = LinkedHashMap<String, DiscoveredHost>()
    private var excludedHostIds: Set<String> = emptySet()
    private var canDismiss = false

    // Discovery mode views
    private val discoveryContainer: LinearLayout
    private val cancelScanBtn: TextView
    private val scanStatusView: TextView
    private val hostListContainer: LinearLayout
    private val errorBanner: TextView

    // Confirmation code mode views
    private val codeContainer: LinearLayout
    private val codeHostView: TextView
    private val codeDigitsView: TextView
    private val codeCountdownView: TextView

    init {
        setBackgroundColor(OndeeTheme.BG)
        isClickable = true

        val pad = OndeeTheme.dp(context, 14f)

        // --- Discovery view ---
        discoveryContainer =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                setPadding(pad, pad, pad, pad)
            }

        val headerRow =
            LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        val titleView =
            TextView(context).apply {
                text = context.getString(R.string.pair_title)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 18f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            }
        val manualBtn =
            makePillButton(context, context.getString(R.string.pair_manual_button), accent = true) {
                showManualIpDialog()
            }
        cancelScanBtn =
            makePillButton(context, context.getString(R.string.pair_cancel), accent = false) {
                stop()
                onDismiss()
            }

        headerRow.addView(titleView, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        headerRow.addView(
            manualBtn,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        headerRow.addView(
            cancelScanBtn,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                leftMargin = OndeeTheme.dp(context, 8f)
            },
        )
        discoveryContainer.addView(
            headerRow,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
        )

        scanStatusView =
            TextView(context).apply {
                text = context.getString(R.string.pair_scanning)
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
            }
        discoveryContainer.addView(
            scanStatusView,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )

        errorBanner =
            TextView(context).apply {
                setTextColor(OndeeTheme.LEVEL_CRIT)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
                visibility = GONE
            }
        discoveryContainer.addView(
            errorBanner,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 4f)
            },
        )

        hostListContainer =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
            }
        val scroll =
            ScrollView(context).apply {
                isFillViewport = true
                addView(
                    hostListContainer,
                    LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT),
                )
            }
        discoveryContainer.addView(
            scroll,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f).apply {
                topMargin = OndeeTheme.dp(context, 10f)
            },
        )

        // --- 6-digit confirmation code view ---
        codeContainer =
            LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                setPadding(pad, pad, pad, pad)
                visibility = GONE
            }
        codeHostView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
                gravity = Gravity.CENTER
            }
        codeDigitsView =
            TextView(context).apply {
                setTextColor(OndeeTheme.ACCENT_MOON)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 44f)
                typeface = Typeface.MONOSPACE
                fontFeatureSettings = "tnum"
                gravity = Gravity.CENTER
            }
        val codeHintView =
            TextView(context).apply {
                text = context.getString(R.string.pair_code_hint)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
                gravity = Gravity.CENTER
            }
        codeCountdownView =
            TextView(context).apply {
                setTextColor(OndeeTheme.TEXT_SECONDARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
                gravity = Gravity.CENTER
            }
        val cancelPairBtn =
            makePillButton(context, context.getString(R.string.pair_cancel), accent = false) {
                cancelActivePairing()
            }

        codeContainer.addView(codeHostView)
        codeContainer.addView(
            codeDigitsView,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 8f)
                bottomMargin = OndeeTheme.dp(context, 8f)
            },
        )
        codeContainer.addView(codeHintView)
        codeContainer.addView(
            codeCountdownView,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 6f)
            },
        )
        codeContainer.addView(
            cancelPairBtn,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(context, 14f)
            },
        )

        addView(
            discoveryContainer,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )
        addView(codeContainer, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
    }

    fun start(allowDismiss: Boolean, pairedHostIds: Set<String> = emptySet()) {
        canDismiss = allowDismiss
        excludedHostIds = pairedHostIds
        cancelScanBtn.visibility = if (allowDismiss) VISIBLE else GONE
        errorBanner.visibility = GONE
        showDiscoveryMode()
        visibility = VISIBLE
        startDiscoveryScan()
    }

    fun stop() {
        sessionGen.incrementAndGet()
        stopDiscoveryScan()
        mainHandler.removeCallbacksAndMessages(null)
        visibility = GONE
    }

    fun shutdown() {
        stop()
        worker.shutdownNow()
    }

    private fun startDiscoveryScan() {
        stopDiscoveryScan()
        discoveredMap.clear()
        renderDiscoveredHosts()
        discoveryHandle =
            discoveryClient.startContinuousScan(intervalMs = 3_000L) { host ->
                mainHandler.post {
                    if (host.hostId in excludedHostIds) return@post
                    discoveredMap[host.hostId] = host
                    renderDiscoveredHosts()
                }
            }
    }

    private fun stopDiscoveryScan() {
        try {
            discoveryHandle?.close()
        } catch (_: Exception) {}
        discoveryHandle = null
    }

    private fun renderDiscoveredHosts() {
        hostListContainer.removeAllViews()
        val list = discoveredMap.values.toList()
        if (list.isEmpty()) {
            scanStatusView.text = context.getString(R.string.pair_scanning)
            return
        }
        scanStatusView.text = "${context.getString(R.string.pair_scanning)} (${list.size})"

        for (host in list) {
            val row =
                LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    background =
                        OndeeTheme.roundedCardDrawable(
                            context,
                            OndeeTheme.SURFACE,
                            OndeeTheme.BORDER,
                            9f,
                        )
                    val ph = OndeeTheme.dp(context, 12f)
                    val pv = OndeeTheme.dp(context, 10f)
                    setPadding(ph, pv, ph, pv)
                    setOnClickListener {
                        startPairingSession(
                            address = host.address,
                            port = host.port,
                            displayLabel = host.name,
                            expectedFingerprint = host.fingerprint,
                        )
                    }
                }
            val osBadge =
                TextView(context).apply {
                    text = formatOsBadge(host.os)
                    setTextColor(OndeeTheme.ACCENT_SKY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f)
                    typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                    background =
                        OndeeTheme.roundedCardDrawable(
                            context = context,
                            fillColor = OndeeTheme.SURFACE_ELEVATED,
                            strokeColor = OndeeTheme.BORDER_ACTIVE,
                            radiusDp = 6f,
                        )
                    val bh = OndeeTheme.dp(context, 7f)
                    val bv = OndeeTheme.dp(context, 3f)
                    setPadding(bh, bv, bh, bv)
                }
            val infoCol =
                LinearLayout(context).apply {
                    orientation = LinearLayout.VERTICAL
                }
            val nameTv =
                TextView(context).apply {
                    text = host.name
                    setTextColor(OndeeTheme.TEXT_PRIMARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
                    typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                    maxLines = 1
                    ellipsize = TextUtils.TruncateAt.END
                }
            val addrTv =
                TextView(context).apply {
                    text = "${host.address}:${host.port}"
                    setTextColor(OndeeTheme.TEXT_SECONDARY)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
                    fontFeatureSettings = "tnum"
                }
            infoCol.addView(nameTv)
            infoCol.addView(addrTv)

            val pairArrow =
                TextView(context).apply {
                    text = context.getString(R.string.pair_connect)
                    setTextColor(OndeeTheme.ACCENT_MOON)
                    setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
                    typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                }

            row.addView(
                osBadge,
                LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )
            row.addView(
                infoCol,
                LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
                    leftMargin = OndeeTheme.dp(context, 10f)
                },
            )
            row.addView(
                pairArrow,
                LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
            )

            hostListContainer.addView(
                row,
                LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT)
                    .apply {
                        bottomMargin = OndeeTheme.dp(context, 8f)
                    },
            )
        }
    }

    private fun showManualIpDialog() {
        val input =
            EditText(context).apply {
                hint = context.getString(R.string.pair_manual_hint)
                inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
                isSingleLine = true
            }
        val pad = OndeeTheme.dp(context, 16f)
        val container =
            FrameLayout(context).apply {
                setPadding(pad, OndeeTheme.dp(context, 8f), pad, 0)
                addView(input, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            }
        AlertDialog.Builder(context)
            .setTitle(R.string.pair_manual_button)
            .setView(container)
            .setPositiveButton(R.string.pair_connect) { _, _ ->
                val parsed = PairingCode.parseHostPort(input.text.toString())
                if (parsed == null) {
                    showError(context.getString(R.string.pair_failed, "Invalid IP:port"))
                } else {
                    startPairingSession(
                        address = parsed.host,
                        port = parsed.port,
                        displayLabel = "${parsed.host}:${parsed.port}",
                        expectedFingerprint = null,
                    )
                }
            }
            .setNegativeButton(R.string.pair_cancel, null)
            .show()
    }

    private fun startPairingSession(
        address: String,
        port: Int,
        displayLabel: String,
        expectedFingerprint: String?,
    ) {
        val gen = sessionGen.incrementAndGet()
        stopDiscoveryScan()
        errorBanner.visibility = GONE
        codeHostView.text = displayLabel
        codeDigitsView.text = "··· ···"
        codeCountdownView.text = context.getString(R.string.status_connecting)
        showCodeMode()

        val clientNonce = PairingCode.generateNonce()
        val deviceName = buildDeviceName()

        worker.execute {
            try {
                val started =
                    apiClient.requestPairing(
                        host = address,
                        port = port,
                        expectedFingerprint = expectedFingerprint,
                        request =
                            PairRequest(
                                deviceId = deviceId,
                                deviceName = deviceName,
                                clientNonce = clientNonce,
                            ),
                    )
                if (gen != sessionGen.get()) return@execute

                val code =
                    PairingCode.deriveCode(
                        fp = started.fingerprint,
                        clientNonce = clientNonce,
                        serverNonce = started.response.serverNonce,
                    )
                val expiresAtMs =
                    System.currentTimeMillis() + ProtocolConstants.PAIR_SESSION_TTL_SEC * 1_000L

                mainHandler.post {
                    if (gen != sessionGen.get()) return@post
                    codeDigitsView.text = PairingCode.formatCodeForDisplay(code)
                    startCountdown(gen, expiresAtMs)
                }

                // Poll /api/v1/pair/status pinned strictly to started.fingerprint until resolved.
                while (gen == sessionGen.get() && System.currentTimeMillis() < expiresAtMs) {
                    Thread.sleep(1_500L)
                    if (gen != sessionGen.get()) return@execute

                    val status =
                        apiClient.pollPairStatus(
                            host = address,
                            port = port,
                            fingerprint = started.fingerprint,
                            requestId = started.response.requestId,
                        )
                    when (status.status) {
                        PairStatus.PENDING -> continue
                        PairStatus.APPROVED -> {
                            val paired =
                                PairedHost(
                                    hostId = status.hostId,
                                    name = status.hostName.ifEmpty { displayLabel },
                                    os = status.os,
                                    addresses = listOf(address),
                                    port = port,
                                    fingerprint = started.fingerprint,
                                    token = status.token,
                                    lastSeenEpochMs = System.currentTimeMillis(),
                                )
                            mainHandler.post {
                                if (gen != sessionGen.get()) return@post
                                stop()
                                onPaired(paired)
                            }
                            return@execute
                        }
                        PairStatus.REJECTED -> {
                            mainHandler.post {
                                if (gen != sessionGen.get()) return@post
                                showDiscoveryWithError(context.getString(R.string.pair_rejected))
                            }
                            return@execute
                        }
                        PairStatus.EXPIRED -> {
                            mainHandler.post {
                                if (gen != sessionGen.get()) return@post
                                showDiscoveryWithError(context.getString(R.string.pair_expired))
                            }
                            return@execute
                        }
                    }
                }

                if (gen == sessionGen.get()) {
                    mainHandler.post {
                        showDiscoveryWithError(context.getString(R.string.pair_expired))
                    }
                }
            } catch (e: Exception) {
                if (gen != sessionGen.get()) return@execute
                val msg = e.message ?: e.javaClass.simpleName
                mainHandler.post {
                    if (gen != sessionGen.get()) return@post
                    showDiscoveryWithError(context.getString(R.string.pair_failed, msg))
                }
            }
        }
    }

    private fun startCountdown(gen: Int, expiresAtMs: Long) {
        val tick =
            object : Runnable {
                override fun run() {
                    if (gen != sessionGen.get()) return
                    val remSec =
                        ((expiresAtMs - System.currentTimeMillis()) / 1_000L)
                            .coerceAtLeast(0L)
                            .toInt()
                    codeCountdownView.text = context.getString(R.string.pair_countdown, remSec)
                    if (remSec > 0) {
                        mainHandler.postDelayed(this, 1_000L)
                    }
                }
            }
        mainHandler.post(tick)
    }

    private fun cancelActivePairing() {
        sessionGen.incrementAndGet()
        mainHandler.removeCallbacksAndMessages(null)
        showDiscoveryMode()
        startDiscoveryScan()
    }

    private fun showDiscoveryWithError(message: String) {
        showDiscoveryMode()
        showError(message)
        startDiscoveryScan()
    }

    private fun showError(message: String) {
        errorBanner.text = message
        errorBanner.visibility = VISIBLE
    }

    private fun showDiscoveryMode() {
        discoveryContainer.visibility = VISIBLE
        codeContainer.visibility = GONE
    }

    private fun showCodeMode() {
        discoveryContainer.visibility = GONE
        codeContainer.visibility = VISIBLE
    }

    private fun makePillButton(
        context: Context,
        label: String,
        accent: Boolean,
        onClick: () -> Unit,
    ): TextView =
        TextView(context).apply {
            text = label
            setTextColor(if (accent) OndeeTheme.ACCENT_MOON else OndeeTheme.TEXT_SECONDARY)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f)
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            background =
                OndeeTheme.roundedCardDrawable(
                    context = context,
                    fillColor = OndeeTheme.SURFACE_ELEVATED,
                    strokeColor = if (accent) OndeeTheme.BORDER_ACTIVE else OndeeTheme.BORDER,
                    radiusDp = 16f,
                )
            val ph = OndeeTheme.dp(context, 12f)
            val pv = OndeeTheme.dp(context, 6f)
            setPadding(ph, pv, ph, pv)
            setOnClickListener { onClick() }
        }

    private fun buildDeviceName(): String {
        val manufacturer = Build.MANUFACTURER.orEmpty().trim()
        val model = Build.MODEL.orEmpty().trim()
        return when {
            model.isEmpty() -> "Android Panel"
            manufacturer.isNotEmpty() && !model.startsWith(manufacturer, ignoreCase = true) ->
                "$manufacturer $model"
            else -> model
        }
    }

    private fun formatOsBadge(os: String): String =
        when (os.lowercase()) {
            "windows" -> "WIN"
            "darwin" -> "MAC"
            "linux" -> "LNX"
            else -> os.uppercase().take(3).ifEmpty { "PC" }
        }
}
