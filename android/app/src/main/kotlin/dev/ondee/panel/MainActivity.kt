package dev.ondee.panel

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.res.Configuration
import android.graphics.Typeface
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams
import android.view.WindowManager
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.data.HostRepository
import dev.ondee.panel.data.IconCache
import dev.ondee.panel.layout.LayoutSpec
import dev.ondee.panel.layout.PanelPage
import dev.ondee.panel.layout.ResponsiveLayout
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.net.HostSessionManager
import dev.ondee.panel.net.OndeApiClient
import dev.ondee.panel.net.UdpDiscoveryClient
import dev.ondee.panel.protocol.LauncherGrid
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.MonitorPageData
import dev.ondee.panel.protocol.PageState
import dev.ondee.panel.protocol.ServerMessage
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.service.HostWakeService
import dev.ondee.panel.service.ScreenWakeHelper
import dev.ondee.panel.state.DisplayMode
import dev.ondee.panel.state.HostStatus
import dev.ondee.panel.state.PanelEffect
import dev.ondee.panel.state.PanelState
import dev.ondee.panel.state.PanelStateMachine
import dev.ondee.panel.state.TransitionResult
import dev.ondee.panel.ui.BentoPageView
import dev.ondee.panel.ui.HorizontalPagerView
import dev.ondee.panel.ui.HostSwitcherOverlay
import dev.ondee.panel.ui.LauncherPageView
import dev.ondee.panel.ui.MetricsPageView
import dev.ondee.panel.ui.OndeeTheme
import dev.ondee.panel.ui.PageIndicatorView
import dev.ondee.panel.ui.PairingOverlayView
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

class MainActivity : Activity() {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val actionExecutor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "ondee-action-exec").apply { isDaemon = true }
    }
    private val probeScheduler = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "ondee-failover-probe").apply { isDaemon = true }
    }

    private lateinit var hostRepo: HostRepository
    private lateinit var apiClient: OndeApiClient
    private lateinit var discoveryClient: UdpDiscoveryClient
    private lateinit var iconCache: IconCache
    private lateinit var sessionManager: HostSessionManager

    private val stateMachine = PanelStateMachine()
    private var panelState = PanelState()
    private var hosts: List<PairedHost> = emptyList()
    private var layoutSpec: LayoutSpec = ResponsiveLayout.computeSpec(533, 320)

    private var currentWidgets: List<Widget> = emptyList()
    private var currentMonitorPages: List<MonitorPageData> = emptyList()
    private var currentActions: List<LayoutAction> = emptyList()
    private var currentLauncherGrid: LauncherGrid? = null
    private var currentPages: List<PanelPage> = emptyList()
    private var lastPageTypes: List<String> = emptyList()

    // UI views
    private lateinit var panelContainer: LinearLayout
    private lateinit var topBar: LinearLayout
    private lateinit var topClockView: TextView
    private lateinit var hostPillNameView: TextView
    private lateinit var hostPillDotView: View
    private lateinit var pager: HorizontalPagerView
    private lateinit var pageIndicator: PageIndicatorView
    private lateinit var toastView: TextView

    private lateinit var standbyContainer: LinearLayout
    private lateinit var standbyTimeView: TextView
    private lateinit var standbyDateView: TextView

    private lateinit var pairingOverlay: PairingOverlayView
    private lateinit var hostSwitcherOverlay: HostSwitcherOverlay

    private val timeFormat = SimpleDateFormat("HH:mm", Locale.getDefault())
    private val dateFormat = SimpleDateFormat("EEE, MMM d", Locale.getDefault())

    private var stateTickRunnable: Runnable? = null
    private var toastHideRunnable: Runnable? = null
    private var probeFuture: ScheduledFuture<*>? = null
    private var wakeReceiverRegistered = false

    private val hostWokeReceiver =
        object : BroadcastReceiver() {
            override fun onReceive(context: Context?, intent: Intent?) {
                val hostId = intent?.getStringExtra(HostWakeService.EXTRA_HOST_ID) ?: return
                handleHostWokeFromSleep(hostId)
            }
        }

    private val clockTickRunnable =
        object : Runnable {
            override fun run() {
                updateClocks()
                val now = System.currentTimeMillis()
                val delay =
                    if (anyClockWantsSeconds()) {
                        1_000L - (now % 1_000L) + 25L
                    } else {
                        60_000L - (now % 60_000L) + 50L
                    }
                mainHandler.postDelayed(this, delay)
            }
        }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableShowWhenLockedAndTurnOn()
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        applyImmersiveMode()

        hostRepo = HostRepository(this)
        apiClient = OndeApiClient()
        discoveryClient = UdpDiscoveryClient()
        iconCache = IconCache(this, apiClient)
        layoutSpec = computeCurrentLayoutSpec()

        sessionManager =
            HostSessionManager(
                callback =
                    object : HostSessionManager.Callback {
                        override fun onConnecting(hostId: String) {
                            mainHandler.post {
                                applyTransition(
                                    stateMachine.onHostStatus(
                                        panelState,
                                        hostId,
                                        HostStatus.CONNECTING,
                                        nowMs(),
                                    )
                                )
                            }
                        }

                        override fun onConnected(hostId: String) {
                            mainHandler.post {
                                applyTransition(
                                    stateMachine.onHostStatus(
                                        panelState,
                                        hostId,
                                        HostStatus.ONLINE,
                                        nowMs(),
                                    )
                                )
                            }
                        }

                        override fun onDisconnected(
                            hostId: String,
                            unauthorized: Boolean,
                            reason: String,
                        ) {
                            mainHandler.post {
                                if (unauthorized) {
                                    showToast(getString(R.string.pair_rejected), isError = true)
                                }
                                applyTransition(
                                    stateMachine.onHostStatus(
                                        panelState,
                                        hostId,
                                        HostStatus.OFFLINE,
                                        nowMs(),
                                    )
                                )
                            }
                        }

                        override fun onMessage(hostId: String, message: ServerMessage) {
                            mainHandler.post {
                                if (hostId != panelState.activeHostId) return@post
                                handleServerMessage(hostId, message)
                            }
                        }
                    }
            )

        buildRootUi()
        registerHostWokeReceiver()
        loadInitialState()
        intent?.getStringExtra(HostWakeService.EXTRA_HOST_ID)?.let(::handleHostWokeFromSleep)
    }

    override fun onNewIntent(intent: Intent?) {
        super.onNewIntent(intent)
        setIntent(intent)
        intent?.getStringExtra(HostWakeService.EXTRA_HOST_ID)?.let(::handleHostWokeFromSleep)
    }

    override fun onResume() {
        super.onResume()
        applyImmersiveMode()
        mainHandler.removeCallbacks(clockTickRunnable)
        mainHandler.post(clockTickRunnable)
        if (panelState.displayMode == DisplayMode.SLEEPING) {
            // User manually woke the screen: stop sleep monitor and try active host immediately.
            HostWakeService.stop(this)
            hosts
                .firstOrNull { it.hostId == panelState.activeHostId }
                ?.let { active ->
                    sessionManager.connect(active, initialPage = panelState.desiredClientPage)
                }
        } else if (panelState.displayMode == DisplayMode.PANEL) {
            sessionManager.updatePage(panelState.desiredClientPage)
        }
        reconcileFailoverProbe()
    }

    override fun onPause() {
        super.onPause()
        mainHandler.removeCallbacks(clockTickRunnable)
        if (panelState.displayMode == DisplayMode.PANEL) {
            sessionManager.updatePage(PageState.ASLEEP)
        }
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            applyImmersiveMode()
        }
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        val newSpec = computeCurrentLayoutSpec()
        if (newSpec != layoutSpec) {
            layoutSpec = newSpec
            lastPageTypes = emptyList()
            renderPages()
        }
    }

    override fun onDestroy() {
        super.onDestroy()
        unregisterHostWokeReceiver()
        HostWakeService.stop(this)
        stopFailoverProbe()
        stateTickRunnable?.let(mainHandler::removeCallbacks)
        toastHideRunnable?.let(mainHandler::removeCallbacks)
        mainHandler.removeCallbacks(clockTickRunnable)
        pairingOverlay.shutdown()
        sessionManager.shutdown()
        iconCache.shutdown()
        actionExecutor.shutdownNow()
        probeScheduler.shutdownNow()
    }

    private fun buildRootUi() {
        val root =
            FrameLayout(this).apply {
                setBackgroundColor(OndeeTheme.BG)
            }

        // 1. Main active panel container
        panelContainer =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                setBackgroundColor(OndeeTheme.BG)
            }

        val compact = layoutSpec.isCompact
        topBar =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                val ph = OndeeTheme.dp(this@MainActivity, if (compact) 10f else 14f)
                setPadding(
                    ph,
                    OndeeTheme.dp(this@MainActivity, 4f),
                    ph,
                    OndeeTheme.dp(this@MainActivity, 2f),
                )
            }

        topClockView =
            TextView(this).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 15f else 17f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                fontFeatureSettings = "tnum"
            }

        val hostPill =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = this@MainActivity,
                        fillColor = OndeeTheme.SURFACE_ELEVATED,
                        strokeColor = OndeeTheme.BORDER,
                        radiusDp = 16f,
                    )
                val ph = OndeeTheme.dp(this@MainActivity, 10f)
                val pv = OndeeTheme.dp(this@MainActivity, 4f)
                setPadding(ph, pv, ph, pv)
                setOnClickListener { openHostSwitcherOrPairing() }
            }
        hostPillNameView =
            TextView(this).apply {
                text = getString(R.string.status_no_hosts)
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, if (compact) 12.5f else 13.5f)
                typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
                maxLines = 1
                ellipsize = TextUtils.TruncateAt.END
            }
        hostPillDotView =
            View(this).apply {
                background = OndeeTheme.circleDrawable(OndeeTheme.STATUS_OFFLINE)
            }
        val dotSize = OndeeTheme.dp(this, 8f)
        hostPill.addView(
            hostPillNameView,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )
        hostPill.addView(
            hostPillDotView,
            LinearLayout.LayoutParams(dotSize, dotSize).apply {
                leftMargin = OndeeTheme.dp(this@MainActivity, 7f)
            },
        )

        topBar.addView(topClockView, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        topBar.addView(
            hostPill,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT),
        )

        val topBarHeight = OndeeTheme.dp(this, if (compact) 34f else 42f)
        panelContainer.addView(
            topBar,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, topBarHeight),
        )

        pager =
            HorizontalPagerView(this).apply {
                onPageChanged = { idx ->
                    pageIndicator.setState(currentPages.size, idx)
                    val pageState =
                        ResponsiveLayout.reportablePage(
                            currentPages.getOrNull(idx),
                            DisplayMode.PANEL,
                        )
                    applyTransition(stateMachine.onPanelPageChanged(panelState, pageState, nowMs()))
                }
            }
        panelContainer.addView(pager, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        pageIndicator =
            PageIndicatorView(this).apply {
                onSelectPage = { idx -> pager.setCurrentPage(idx, smooth = true) }
            }
        panelContainer.addView(
            pageIndicator,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(this, 16f)),
        )

        root.addView(
            panelContainer,
            FrameLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )

        // 2. Pure-black low-glare standby clock container
        standbyContainer =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                setBackgroundColor(OndeeTheme.STANDBY_BG)
                visibility = View.GONE
                isClickable = true
                setOnClickListener { openHostSwitcherOrPairing() }
            }
        standbyTimeView =
            TextView(this).apply {
                setTextColor(OndeeTheme.STANDBY_TIME)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 68f)
                typeface = Typeface.create("sans-serif-light", Typeface.NORMAL)
                fontFeatureSettings = "tnum"
                includeFontPadding = false
                gravity = Gravity.CENTER
            }
        standbyDateView =
            TextView(this).apply {
                setTextColor(OndeeTheme.STANDBY_SUB)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
                gravity = Gravity.CENTER
            }
        val standbyOfflineRow =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER
            }
        val standbyDot =
            View(this).apply {
                background = OndeeTheme.circleDrawable(OndeeTheme.TEXT_DIM)
            }
        val standbyOfflineLabel =
            TextView(this).apply {
                text = getString(R.string.standby_offline)
                setTextColor(OndeeTheme.STANDBY_SUB)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            }
        val sDot = OndeeTheme.dp(this, 6f)
        standbyOfflineRow.addView(
            standbyDot,
            LinearLayout.LayoutParams(sDot, sDot).apply {
                rightMargin = OndeeTheme.dp(this@MainActivity, 6f)
            },
        )
        standbyOfflineRow.addView(standbyOfflineLabel)

        standbyContainer.addView(standbyTimeView)
        standbyContainer.addView(
            standbyDateView,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(this@MainActivity, 4f)
            },
        )
        standbyContainer.addView(
            standbyOfflineRow,
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply {
                topMargin = OndeeTheme.dp(this@MainActivity, 12f)
            },
        )
        root.addView(
            standbyContainer,
            FrameLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )

        // 3. Lightweight floating toast pill
        toastView =
            TextView(this).apply {
                setTextColor(OndeeTheme.TEXT_PRIMARY)
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
                background =
                    OndeeTheme.roundedCardDrawable(
                        context = this@MainActivity,
                        fillColor = OndeeTheme.SURFACE_ELEVATED,
                        strokeColor = OndeeTheme.BORDER_ACTIVE,
                        radiusDp = 18f,
                    )
                val ph = OndeeTheme.dp(this@MainActivity, 14f)
                val pv = OndeeTheme.dp(this@MainActivity, 7f)
                setPadding(ph, pv, ph, pv)
                visibility = View.GONE
            }
        root.addView(
            toastView,
            FrameLayout.LayoutParams(
                    LayoutParams.WRAP_CONTENT,
                    LayoutParams.WRAP_CONTENT,
                    Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL,
                )
                .apply {
                    bottomMargin = OndeeTheme.dp(this@MainActivity, 24f)
                },
        )

        // 4. Host switcher modal overlay
        hostSwitcherOverlay =
            HostSwitcherOverlay(
                context = this,
                onSelectHost = { selected ->
                    hostRepo.setActiveHostId(selected.hostId)
                    currentWidgets = emptyList()
                    currentMonitorPages = emptyList()
                    currentActions = emptyList()
                    currentLauncherGrid = null
                    renderPages()
                    applyTransition(stateMachine.selectHost(panelState, selected.hostId, nowMs()))
                },
                onRemoveHost = { removed ->
                    hosts = hostRepo.removeHost(removed.hostId)
                    if (panelState.activeHostId == removed.hostId) {
                        currentWidgets = emptyList()
                        currentMonitorPages = emptyList()
                        currentActions = emptyList()
                    }
                    applyTransition(
                        stateMachine.setHosts(panelState, hosts.map { it.hostId }, nowMs())
                    )
                    if (hosts.isEmpty()) {
                        hostSwitcherOverlay.hide()
                    } else {
                        hostSwitcherOverlay.updateIfVisible(
                            hosts,
                            panelState.activeHostId,
                            panelState.hostStatuses,
                            panelState.keepClockAlwaysOn,
                        )
                    }
                },
                onAddHost = {
                    pairingOverlay.start(allowDismiss = hosts.isNotEmpty())
                },
                onToggleKeepClock = { enabled ->
                    hostRepo.setKeepClockAlwaysOn(enabled)
                    applyTransition(stateMachine.setKeepClockAlwaysOn(panelState, enabled, nowMs()))
                },
            )
        root.addView(
            hostSwitcherOverlay,
            FrameLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )

        // 5. Pairing overlay
        pairingOverlay =
            PairingOverlayView(
                    context = this,
                    deviceId = hostRepo.getOrCreateDeviceId(),
                    apiClient = apiClient,
                    discoveryClient = discoveryClient,
                    onPaired = { newHost ->
                        hosts = hostRepo.upsertHost(newHost)
                        hostRepo.setActiveHostId(newHost.hostId)
                        currentWidgets = emptyList()
                        currentMonitorPages = emptyList()
                        currentActions = emptyList()
                        currentLauncherGrid = null
                        var step =
                            stateMachine.setHosts(panelState, hosts.map { it.hostId }, nowMs())
                        applyTransition(step)
                        step = stateMachine.selectHost(panelState, newHost.hostId, nowMs())
                        applyTransition(step)
                    },
                    onDismiss = {
                        // Return to active panel/standby view.
                    },
                )
                .apply {
                    visibility = View.GONE
                }
        root.addView(
            pairingOverlay,
            FrameLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )

        setContentView(root)
    }

    private fun loadInitialState() {
        hosts = hostRepo.getHosts()
        val keepClock = hostRepo.isKeepClockAlwaysOn()
        val savedActiveId = hostRepo.getActiveHostId()
        val initial =
            PanelState(
                activeHostId = savedActiveId,
                keepClockAlwaysOn = keepClock,
            )
        applyTransition(stateMachine.setHosts(initial, hosts.map { it.hostId }, nowMs()))
        if (hosts.isEmpty()) {
            pairingOverlay.start(allowDismiss = false)
        }
        renderPages()
    }

    private fun applyTransition(result: TransitionResult) {
        panelState = result.state
        for (effect in result.effects) {
            when (effect) {
                is PanelEffect.ConnectHost -> {
                    val target = hosts.firstOrNull { it.hostId == effect.hostId }
                    if (target != null) {
                        hostRepo.setActiveHostId(target.hostId)
                        sessionManager.connect(target, initialPage = panelState.desiredClientPage)
                    }
                }
                PanelEffect.WakeScreen -> {
                    ScreenWakeHelper.pulseScreenWake(this)
                    applyWindowKeepOn(true)
                    applyWindowBrightness(WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE)
                }
                is PanelEffect.KeepScreenOn -> {
                    applyWindowKeepOn(effect.enabled)
                }
                is PanelEffect.SleepProbe -> {
                    if (effect.active) {
                        sessionManager.disconnect()
                        HostWakeService.start(this)
                    } else {
                        HostWakeService.stop(this)
                    }
                }
                is PanelEffect.ReportClientState -> {
                    sessionManager.updatePage(effect.page)
                }
            }
        }

        if (panelState.hostIds.isEmpty()) {
            sessionManager.disconnect()
            pairingOverlay.start(allowDismiss = false)
        }

        scheduleStateTick(result.nextTickAtMs)
        updateUiChrome()
        reconcileFailoverProbe()
    }

    private fun handleServerMessage(hostId: String, message: ServerMessage) {
        when (message) {
            is ServerMessage.Layout -> {
                if (message.host.name.isNotEmpty()) {
                    val idx = hosts.indexOfFirst { it.hostId == hostId }
                    if (idx >= 0 && hosts[idx].name != message.host.name) {
                        val updated =
                            hosts[idx].copy(name = message.host.name, os = message.host.os)
                        hosts = hostRepo.upsertHost(updated)
                        updateUiChrome()
                    }
                }
                currentActions = message.actions
                currentLauncherGrid = message.launcherGrid
                renderPages()
            }
            is ServerMessage.Frame -> {
                currentWidgets = message.widgets
                currentMonitorPages = message.pages
                renderPages()
            }
            is ServerMessage.Weather -> {
                // Weather cache updates exclusively from WeatherMessage, keyed per host_id.
                message.weather?.let { hostRepo.saveWeather(hostId, it) }
            }
            is ServerMessage.Pong,
            is ServerMessage.Unknown -> Unit
        }
    }

    private fun renderPages() {
        val pages =
            ResponsiveLayout.buildPages(
                widgets = currentWidgets,
                actions = currentActions,
                spec = layoutSpec,
                monitorPages = currentMonitorPages,
                launcherGrid = currentLauncherGrid,
            )
        currentPages = pages

        val activeStatus = panelState.activeHostStatus
        val emptyText =
            when (activeStatus) {
                HostStatus.CONNECTING -> getString(R.string.status_connecting)
                HostStatus.OFFLINE -> getString(R.string.status_offline)
                HostStatus.ONLINE -> getString(R.string.status_connecting)
            }

        val activeHost = hosts.firstOrNull { it.hostId == panelState.activeHostId }
        val newTypes = pages.map {
            when (it) {
                is PanelPage.Bento -> "B"
                is PanelPage.Metrics -> "M"
                is PanelPage.Launcher -> "L"
            }
        }

        if (newTypes != lastPageTypes || pager.childCount != pages.size) {
            val prevIndex = pager.currentPage
            pager.removeAllViews()
            lastPageTypes = newTypes
            for (page in pages) {
                when (page) {
                    is PanelPage.Bento -> {
                        val view =
                            BentoPageView(
                                context = this,
                                onActionClick = ::executeAction,
                                onVolumeOp = ::executeVolumeOp,
                                onRequestIcon = { hash, cb ->
                                    if (activeHost != null) {
                                        iconCache.loadIcon(activeHost, hash, cb)
                                    } else {
                                        cb(null)
                                    }
                                },
                            )
                        view.update(
                            widgets = page.widgets,
                            cols = page.cols,
                            rows = page.rows,
                            compact = layoutSpec.isCompact,
                            isPortrait = layoutSpec.isPortrait,
                        )
                        pager.addView(view)
                    }
                    is PanelPage.Metrics -> {
                        val view = MetricsPageView(this, ::executeAction)
                        view.update(
                            widgets = page.widgets,
                            cols = layoutSpec.metricCols,
                            rows = layoutSpec.metricRows,
                            compact = layoutSpec.isCompact,
                            emptyText = emptyText,
                            template = page.template,
                            isPortrait = layoutSpec.isPortrait,
                        )
                        pager.addView(view)
                    }
                    is PanelPage.Launcher -> {
                        val view =
                            LauncherPageView(
                                context = this,
                                onTapAction = ::executeAction,
                                onRequestIcon = { hash, cb ->
                                    if (activeHost != null) {
                                        iconCache.loadIcon(activeHost, hash, cb)
                                    } else {
                                        cb(null)
                                    }
                                },
                            )
                        view.update(
                            page.actions,
                            page.cols,
                            page.rows,
                            layoutSpec.isCompact,
                        )
                        pager.addView(view)
                    }
                }
            }
            val clamped = prevIndex.coerceIn(0, (pages.size - 1).coerceAtLeast(0))
            pager.setCurrentPage(clamped, smooth = false)
            pageIndicator.setState(pages.size, clamped)
            val pageState =
                ResponsiveLayout.reportablePage(pages.getOrNull(clamped), DisplayMode.PANEL)
            applyTransition(stateMachine.onPanelPageChanged(panelState, pageState, nowMs()))
        } else {
            for ((idx, page) in pages.withIndex()) {
                when (page) {
                    is PanelPage.Bento -> {
                        (pager.getChildAt(idx) as? BentoPageView)?.update(
                            widgets = page.widgets,
                            cols = page.cols,
                            rows = page.rows,
                            compact = layoutSpec.isCompact,
                            isPortrait = layoutSpec.isPortrait,
                        )
                    }
                    is PanelPage.Metrics -> {
                        (pager.getChildAt(idx) as? MetricsPageView)?.update(
                            widgets = page.widgets,
                            cols = layoutSpec.metricCols,
                            rows = layoutSpec.metricRows,
                            compact = layoutSpec.isCompact,
                            emptyText = emptyText,
                            template = page.template,
                            isPortrait = layoutSpec.isPortrait,
                        )
                    }
                    is PanelPage.Launcher -> {
                        (pager.getChildAt(idx) as? LauncherPageView)?.update(
                            page.actions,
                            page.cols,
                            page.rows,
                            layoutSpec.isCompact,
                        )
                    }
                }
            }
            pageIndicator.setState(pages.size, pager.currentPage)
        }
        rescheduleClockTicks()
    }

    private fun executeAction(action: LayoutAction) {
        triggerHapticTick()
        val targetHost = hosts.firstOrNull { it.hostId == panelState.activeHostId } ?: return
        actionExecutor.execute {
            try {
                val resp = apiClient.execAction(targetHost, action.id)
                mainHandler.post {
                    if (resp.ok) {
                        val msg =
                            when (resp.mode) {
                                "focused" -> getString(R.string.action_focused, action.label)
                                "executed" -> getString(R.string.action_executed, action.label)
                                else -> getString(R.string.action_launched, action.label)
                            }
                        showToast(msg, isError = false)
                    } else {
                        showToast(
                            getString(R.string.action_failed, resp.error.ifEmpty { "error" }),
                            isError = true,
                        )
                    }
                }
            } catch (e: Exception) {
                mainHandler.post {
                    showToast(
                        getString(R.string.action_failed, e.message ?: "network"),
                        isError = true,
                    )
                }
            }
        }
    }

    private fun executeVolumeOp(op: String) {
        triggerHapticTick()
        val targetHost = hosts.firstOrNull { it.hostId == panelState.activeHostId } ?: return
        actionExecutor.execute {
            try {
                val resp = apiClient.controlVolume(targetHost, op)
                mainHandler.post {
                    if (resp.ok) {
                        for (i in 0 until pager.childCount) {
                            (pager.getChildAt(i) as? BentoPageView)?.applyVolumeState(
                                resp.volume,
                                resp.muted,
                                resp.available,
                            )
                        }
                    } else {
                        showToast(
                            getString(R.string.action_failed, resp.error.ifEmpty { "volume" }),
                            isError = true,
                        )
                    }
                }
            } catch (e: Exception) {
                mainHandler.post {
                    showToast(
                        getString(R.string.action_failed, e.message ?: "network"),
                        isError = true,
                    )
                }
            }
        }
    }

    private fun updateUiChrome() {
        val activeHost = hosts.firstOrNull { it.hostId == panelState.activeHostId }
        hostPillNameView.text = activeHost?.name ?: getString(R.string.status_no_hosts)
        hostPillDotView.background =
            OndeeTheme.circleDrawable(OndeeTheme.statusColor(panelState.activeHostStatus))

        val showStandby =
            panelState.displayMode == DisplayMode.STANDBY_CLOCK ||
                panelState.displayMode == DisplayMode.SLEEPING
        standbyContainer.visibility = if (showStandby) View.VISIBLE else View.GONE
        panelContainer.visibility = if (showStandby) View.GONE else View.VISIBLE

        applyWindowBrightness(
            if (panelState.displayMode == DisplayMode.STANDBY_CLOCK) {
                0.10f
            } else {
                WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE
            }
        )

        hostSwitcherOverlay.updateIfVisible(
            hosts = hosts,
            activeHostId = panelState.activeHostId,
            statuses = panelState.hostStatuses,
            keepClockAlwaysOn = panelState.keepClockAlwaysOn,
        )
    }

    private fun openHostSwitcherOrPairing() {
        if (hosts.isEmpty()) {
            pairingOverlay.start(allowDismiss = false)
        } else {
            hostSwitcherOverlay.show(
                hosts = hosts,
                activeHostId = panelState.activeHostId,
                statuses = panelState.hostStatuses,
                keepClockAlwaysOn = panelState.keepClockAlwaysOn,
            )
        }
    }

    private fun reconcileFailoverProbe() {
        val needProbe =
            hosts.isNotEmpty() &&
                panelState.activeHostStatus != HostStatus.ONLINE &&
                panelState.displayMode != DisplayMode.SLEEPING
        if (needProbe && probeFuture == null) {
            probeFuture =
                probeScheduler.scheduleWithFixedDelay(
                    { runSecondaryAndDiscoveryProbe() },
                    2_000L,
                    5_000L,
                    TimeUnit.MILLISECONDS,
                )
        } else if (!needProbe && probeFuture != null) {
            stopFailoverProbe()
        }
    }

    private fun stopFailoverProbe() {
        probeFuture?.cancel(false)
        probeFuture = null
    }

    private fun runSecondaryAndDiscoveryProbe() {
        val snapshotHosts = hostRepo.getHosts()
        if (snapshotHosts.isEmpty()) return

        // 1. Refresh DHCP IP changes via a quick UDP 9092 probe.
        val discovered =
            try {
                discoveryClient.probeOnce(timeoutMs = 700)
            } catch (_: Exception) {
                emptyList()
            }
        val discoveredById = discovered.associateBy { it.hostId }

        for (d in discovered) {
            val updated =
                hostRepo.mergeDiscoveredEndpoint(
                    hostId = d.hostId,
                    fingerprint = d.fingerprint,
                    address = d.address,
                    port = d.port,
                    name = d.name,
                    os = d.os,
                )
            if (updated != null) {
                mainHandler.post {
                    hosts = hostRepo.getHosts()
                    sessionManager.updateHostAddresses(updated)
                }
            }
        }

        // 2. Check reachability of non-active hosts (or all hosts during standby clock) for
        // failover/recovery.
        val activeId = panelState.activeHostId
        for (h in hostRepo.getHosts()) {
            val isSecondary = h.hostId != activeId
            val isStandby = panelState.displayMode == DisplayMode.STANDBY_CLOCK
            if (!isSecondary && !isStandby) continue

            val reachableByUdp =
                discoveredById[h.hostId]?.fingerprint.equals(h.fingerprint, ignoreCase = true)
            val reachable =
                reachableByUdp ||
                    h.addresses.any { addr ->
                        apiClient.probeTcpReachable(addr, h.port, timeoutMs = 1_200)
                    }
            if (reachable) {
                mainHandler.post {
                    if (h.hostId != panelState.activeHostId) {
                        applyTransition(
                            stateMachine.onHostStatus(
                                panelState,
                                h.hostId,
                                HostStatus.ONLINE,
                                nowMs(),
                            )
                        )
                    } else if (panelState.displayMode == DisplayMode.STANDBY_CLOCK) {
                        sessionManager.connect(h, initialPage = panelState.desiredClientPage)
                    }
                }
            } else if (isSecondary && panelState.hostStatuses[h.hostId] == HostStatus.ONLINE) {
                mainHandler.post {
                    applyTransition(
                        stateMachine.onHostStatus(panelState, h.hostId, HostStatus.OFFLINE, nowMs())
                    )
                }
            }
        }
    }

    private fun scheduleStateTick(nextTickAtMs: Long?) {
        stateTickRunnable?.let(mainHandler::removeCallbacks)
        stateTickRunnable = null
        if (nextTickAtMs == null) return
        val delay = (nextTickAtMs - nowMs()).coerceAtLeast(50L)
        val r = Runnable {
            applyTransition(stateMachine.tick(panelState, nowMs()))
        }
        stateTickRunnable = r
        mainHandler.postDelayed(r, delay)
    }

    private fun showToast(message: String, isError: Boolean) {
        toastHideRunnable?.let(mainHandler::removeCallbacks)
        toastView.text = message
        toastView.setTextColor(if (isError) OndeeTheme.LEVEL_CRIT else OndeeTheme.TEXT_PRIMARY)
        toastView.visibility = View.VISIBLE
        val r = Runnable { toastView.visibility = View.GONE }
        toastHideRunnable = r
        mainHandler.postDelayed(r, 1_800L)
    }

    private fun updateClocks() {
        val now = Date()
        val hhmm = timeFormat.format(now)
        topClockView.text = hhmm
        standbyTimeView.text = hhmm
        standbyDateView.text = dateFormat.format(now)
        for (i in 0 until pager.childCount) {
            (pager.getChildAt(i) as? BentoPageView)?.tickClocks(now)
        }
    }

    private fun anyClockWantsSeconds(): Boolean {
        for (i in 0 until pager.childCount) {
            if ((pager.getChildAt(i) as? BentoPageView)?.wantsSecondTicks() == true) return true
        }
        return false
    }

    private fun rescheduleClockTicks() {
        mainHandler.removeCallbacks(clockTickRunnable)
        clockTickRunnable.run()
    }

    private fun computeCurrentLayoutSpec(): LayoutSpec {
        val dm = resources.displayMetrics
        val widthDp = (dm.widthPixels / dm.density).toInt()
        val heightDp = (dm.heightPixels / dm.density).toInt()
        return ResponsiveLayout.computeSpec(widthDp, heightDp)
    }

    private fun triggerHapticTick() {
        try {
            val vibrator =
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    (getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager)
                        ?.defaultVibrator
                } else {
                    @Suppress("DEPRECATION")
                    getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
                }
            if (vibrator?.hasVibrator() == true) {
                vibrator.vibrate(
                    VibrationEffect.createOneShot(18L, VibrationEffect.DEFAULT_AMPLITUDE)
                )
            }
        } catch (_: Exception) {
            // Gracefully ignore on devices without vibration support.
        }
    }

    private fun applyWindowKeepOn(enabled: Boolean) {
        if (enabled) {
            window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        } else {
            window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
    }

    private fun applyWindowBrightness(brightness: Float) {
        val attrs = window.attributes
        if (attrs.screenBrightness != brightness) {
            attrs.screenBrightness = brightness
            window.attributes = attrs
        }
    }

    private fun enableShowWhenLockedAndTurnOn() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O_MR1) {
            setShowWhenLocked(true)
            setTurnScreenOn(true)
        } else {
            @Suppress("DEPRECATION")
            window.addFlags(
                WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED or
                    WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON
            )
        }
    }

    @Suppress("DEPRECATION")
    private fun applyImmersiveMode() {
        window.decorView.systemUiVisibility =
            (View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or
                View.SYSTEM_UI_FLAG_FULLSCREEN or
                View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or
                View.SYSTEM_UI_FLAG_LAYOUT_STABLE or
                View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or
                View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION)
    }

    private fun registerHostWokeReceiver() {
        if (wakeReceiverRegistered) return
        val filter = IntentFilter(HostWakeService.ACTION_HOST_WOKE)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            registerReceiver(hostWokeReceiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            @Suppress("UnspecifiedRegisterReceiverFlag") registerReceiver(hostWokeReceiver, filter)
        }
        wakeReceiverRegistered = true
    }

    private fun unregisterHostWokeReceiver() {
        if (!wakeReceiverRegistered) return
        try {
            unregisterReceiver(hostWokeReceiver)
        } catch (_: Exception) {}
        wakeReceiverRegistered = false
    }

    private fun handleHostWokeFromSleep(hostId: String) {
        hosts = hostRepo.getHosts()
        val wokeHost = hosts.firstOrNull { it.hostId == hostId } ?: return
        val wasSleeping = panelState.displayMode == DisplayMode.SLEEPING
        val prevActiveId = panelState.activeHostId
        applyTransition(stateMachine.onHostStatus(panelState, hostId, HostStatus.ONLINE, nowMs()))
        // If activeHostId stayed unchanged after sleep disconnect, explicitly reconnect WSS now.
        if (wasSleeping && panelState.activeHostId == prevActiveId) {
            sessionManager.connect(wokeHost, initialPage = panelState.desiredClientPage)
        }
    }

    private fun nowMs(): Long = System.currentTimeMillis()
}
