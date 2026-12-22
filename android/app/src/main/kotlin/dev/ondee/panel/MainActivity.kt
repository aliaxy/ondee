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
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup.LayoutParams
import android.view.WindowManager
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.data.HostRepository
import dev.ondee.panel.data.IconCache
import dev.ondee.panel.layout.LayoutSpec
import dev.ondee.panel.layout.PanelPage
import dev.ondee.panel.layout.ResponsiveLayout
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.net.FailoverProbeController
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
import dev.ondee.panel.state.NightAction
import dev.ondee.panel.state.NightScheduleController
import dev.ondee.panel.state.PanelEffect
import dev.ondee.panel.state.PanelState
import dev.ondee.panel.state.PanelStateMachine
import dev.ondee.panel.state.TransitionResult
import dev.ondee.panel.ui.CanvasPageView
import dev.ondee.panel.ui.HorizontalPagerView
import dev.ondee.panel.ui.HostSwitcherOverlay
import dev.ondee.panel.ui.LauncherPageView
import dev.ondee.panel.ui.MetricsPageView
import dev.ondee.panel.ui.OndeeTheme
import dev.ondee.panel.ui.PageIndicatorView
import dev.ondee.panel.ui.PairingOverlayView
import dev.ondee.panel.ui.StandbyClockView
import dev.ondee.panel.ui.SystemIconDrawable
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.Executors

class MainActivity : Activity() {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val actionExecutor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "ondee-action-exec").apply { isDaemon = true }
    }

    private lateinit var hostRepo: HostRepository
    private lateinit var apiClient: OndeApiClient
    private lateinit var discoveryClient: UdpDiscoveryClient
    private lateinit var iconCache: IconCache
    private lateinit var sessionManager: HostSessionManager
    private lateinit var failoverProbe: FailoverProbeController
    private lateinit var nightController: NightScheduleController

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

    private lateinit var standbyClockView: StandbyClockView

    private lateinit var pairingOverlay: PairingOverlayView
    private lateinit var hostSwitcherOverlay: HostSwitcherOverlay

    private val timeFormat = SimpleDateFormat("HH:mm", Locale.getDefault())

    private var stateTickRunnable: Runnable? = null
    private var toastHideRunnable: Runnable? = null
    private var wakeReceiverRegistered = false

    private val hostWokeReceiver =
        object : BroadcastReceiver() {
            override fun onReceive(context: Context?, intent: Intent?) {
                val hostId = intent?.getStringExtra(HostWakeService.EXTRA_HOST_ID).orEmpty()
                val nightEnded =
                    intent?.getBooleanExtra(HostWakeService.EXTRA_NIGHT_ENDED, false) == true
                handleHostWokeFromSleep(hostId, nightEnded)
            }
        }

    private val clockTickRunnable =
        object : Runnable {
            override fun run() {
                updateClocks()
                nightController.evaluate()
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
        ScreenWakeHelper.enableShowWhenLockedAndTurnOn(this)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        ScreenWakeHelper.applyImmersiveMode(this)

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

        nightController =
            NightScheduleController(
                mainHandler = mainHandler,
                hostRepo = hostRepo,
                getActiveHostId = { panelState.activeHostId },
                nowMs = ::nowMs,
                onStateChanged = ::handleNightActionChanged,
            )
        failoverProbe =
            FailoverProbeController(
                hostRepo = hostRepo,
                apiClient = apiClient,
                discoveryClient = discoveryClient,
                onEndpointUpdated = { updated ->
                    mainHandler.post {
                        hosts = hostRepo.getHosts()
                        sessionManager.updateHostAddresses(updated)
                    }
                },
                onHostReachable = { host ->
                    mainHandler.post {
                        if (host.hostId != panelState.activeHostId) {
                            applyTransition(
                                stateMachine.onHostStatus(
                                    panelState,
                                    host.hostId,
                                    HostStatus.ONLINE,
                                    nowMs(),
                                )
                            )
                        } else if (panelState.displayMode == DisplayMode.STANDBY_CLOCK) {
                            sessionManager.connect(
                                host,
                                initialPage = panelState.desiredClientPage,
                            )
                        }
                    }
                },
                onSecondaryOffline = { hostId ->
                    mainHandler.post {
                        applyTransition(
                            stateMachine.onHostStatus(
                                panelState,
                                hostId,
                                HostStatus.OFFLINE,
                                nowMs(),
                            )
                        )
                    }
                },
            )

        buildRootUi()
        registerHostWokeReceiver()
        loadInitialState()
        handleWakeIntent(intent)
    }

    override fun onNewIntent(intent: Intent?) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleWakeIntent(intent)
    }

    override fun dispatchTouchEvent(ev: MotionEvent?): Boolean {
        if (ev?.action == MotionEvent.ACTION_DOWN) {
            nightController.onTouchDown()
        }
        return super.dispatchTouchEvent(ev)
    }

    override fun onResume() {
        super.onResume()
        ScreenWakeHelper.applyImmersiveMode(this)
        mainHandler.removeCallbacks(clockTickRunnable)
        mainHandler.post(clockTickRunnable)
        if (panelState.displayMode == DisplayMode.SLEEPING) {
            if (panelState.nightSleepActive) {
                nightController.grantTemporaryWake()
            } else {
                // User manually woke the screen: stop sleep monitor and try active host
                // immediately.
                HostWakeService.stop(this)
                hosts
                    .firstOrNull { it.hostId == panelState.activeHostId }
                    ?.let { active ->
                        sessionManager.connect(
                            active,
                            initialPage = panelState.desiredClientPage,
                            initialPageId = panelState.desiredClientPageId,
                        )
                    }
            }
        } else if (panelState.displayMode == DisplayMode.PANEL) {
            sessionManager.updatePage(panelState.desiredClientPage)
        }
        nightController.evaluate()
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
            ScreenWakeHelper.applyImmersiveMode(this)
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
        failoverProbe.shutdown()
        nightController.shutdown()
        stateTickRunnable?.let(mainHandler::removeCallbacks)
        toastHideRunnable?.let(mainHandler::removeCallbacks)
        mainHandler.removeCallbacks(clockTickRunnable)
        pairingOverlay.shutdown()
        sessionManager.shutdown()
        iconCache.shutdown()
        actionExecutor.shutdownNow()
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
                    val (pageState, pageId) =
                        ResponsiveLayout.reportablePageState(
                            currentPages.getOrNull(idx),
                            DisplayMode.PANEL,
                        )
                    applyTransition(
                        stateMachine.onPanelPageChanged(panelState, pageState, nowMs(), pageId)
                    )
                }
            }
        panelContainer.addView(pager, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))

        val bottomChrome = FrameLayout(this)
        pageIndicator =
            PageIndicatorView(this).apply {
                onSelectPage = { idx -> pager.setCurrentPage(idx, smooth = true) }
            }
        bottomChrome.addView(
            pageIndicator,
            FrameLayout.LayoutParams(
                LayoutParams.MATCH_PARENT,
                OndeeTheme.dp(this, 18f),
                Gravity.CENTER,
            ),
        )
        val standbyBtnSize = OndeeTheme.dp(this, 22f)
        val standbyBtn =
            ImageView(this).apply {
                setImageDrawable(SystemIconDrawable("display_off", OndeeTheme.TEXT_DIM))
                val pad = OndeeTheme.dp(this@MainActivity, 4f)
                setPadding(pad, pad, pad, pad)
                contentDescription = getString(R.string.standby_manual)
                setOnClickListener {
                    ScreenWakeHelper.triggerHapticTick(this@MainActivity)
                    applyTransition(stateMachine.enterManualStandby(panelState, nowMs()))
                }
            }
        bottomChrome.addView(
            standbyBtn,
            FrameLayout.LayoutParams(
                    standbyBtnSize,
                    standbyBtnSize,
                    Gravity.END or Gravity.CENTER_VERTICAL,
                )
                .apply {
                    rightMargin = OndeeTheme.dp(this@MainActivity, 10f)
                },
        )
        panelContainer.addView(
            bottomChrome,
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, OndeeTheme.dp(this, 22f)),
        )

        root.addView(
            panelContainer,
            FrameLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT),
        )

        // 2. Pure-black multi-style fullscreen standby clock
        standbyClockView =
            StandbyClockView(
                context = this,
                onTapExit = {
                    if (panelState.manualStandby) {
                        applyTransition(stateMachine.exitManualStandby(panelState, nowMs()))
                    } else {
                        openHostSwitcherOrPairing()
                    }
                },
                onCycleStyle = { nextStyle ->
                    panelState.activeHostId?.let { id ->
                        hostRepo.setLocalStandbyStyle(id, nextStyle)
                    }
                },
            )
        root.addView(
            standbyClockView,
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
                    nightController.evaluate()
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
                        sessionManager.connect(
                            target,
                            initialPage = panelState.desiredClientPage,
                            initialPageId = panelState.desiredClientPageId,
                        )
                    }
                }
                PanelEffect.WakeScreen -> {
                    ScreenWakeHelper.pulseScreenWake(this)
                    ScreenWakeHelper.applyKeepScreenOn(this, true)
                    ScreenWakeHelper.applyBrightness(
                        this,
                        WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE,
                    )
                }
                is PanelEffect.KeepScreenOn -> {
                    ScreenWakeHelper.applyKeepScreenOn(this, effect.enabled)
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
                    sessionManager.updatePage(effect.page, effect.pageId)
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
                message.standby?.let { hostRepo.saveStandbySettings(hostId, it) }
                nightController.evaluate()
                updateUiChrome()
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
                updateUiChrome()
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
                is PanelPage.Canvas -> "C"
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
                    is PanelPage.Canvas -> {
                        val view =
                            CanvasPageView(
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
        } else {
            for ((idx, page) in pages.withIndex()) {
                when (page) {
                    is PanelPage.Canvas -> {
                        (pager.getChildAt(idx) as? CanvasPageView)?.update(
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
        val (pageState, pageId) =
            ResponsiveLayout.reportablePageState(
                pages.getOrNull(pager.currentPage),
                DisplayMode.PANEL,
            )
        applyTransition(stateMachine.onPanelPageChanged(panelState, pageState, nowMs(), pageId))
        rescheduleClockTicks()
    }

    private fun executeAction(action: LayoutAction) {
        ScreenWakeHelper.triggerHapticTick(this)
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
        ScreenWakeHelper.triggerHapticTick(this)
        val targetHost = hosts.firstOrNull { it.hostId == panelState.activeHostId } ?: return
        actionExecutor.execute {
            try {
                val resp = apiClient.controlVolume(targetHost, op)
                mainHandler.post {
                    if (resp.ok) {
                        for (i in 0 until pager.childCount) {
                            (pager.getChildAt(i) as? CanvasPageView)?.applyVolumeState(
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
        standbyClockView.visibility = if (showStandby) View.VISIBLE else View.GONE
        panelContainer.visibility = if (showStandby) View.GONE else View.VISIBLE

        if (showStandby) {
            val style = hostRepo.getEffectiveStandbyStyle(panelState.activeHostId)
            val freshWx = hostRepo.getFreshWeather(panelState.activeHostId)
            standbyClockView.updateState(
                style = style,
                weather = freshWx,
                manualOnline = panelState.manualStandby && panelState.anyHostOnline,
                hostName = activeHost?.name,
            )
        }

        val targetBrightness =
            when (val nightAct = nightController.currentAction) {
                is NightAction.Dim -> nightAct.brightnessFraction
                else ->
                    if (panelState.displayMode == DisplayMode.STANDBY_CLOCK) {
                        0.10f
                    } else {
                        WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE
                    }
            }
        ScreenWakeHelper.applyBrightness(this, targetBrightness)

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
        failoverProbe.reconcile(
            hasHosts = hosts.isNotEmpty(),
            activeHostId = panelState.activeHostId,
            activeHostStatus = panelState.activeHostStatus,
            displayMode = panelState.displayMode,
            statuses = panelState.hostStatuses,
        )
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
        standbyClockView.tickClock(now)
        for (i in 0 until pager.childCount) {
            (pager.getChildAt(i) as? CanvasPageView)?.tickClocks(now)
        }
    }

    private fun handleNightActionChanged(action: NightAction) {
        val wantNightSleep = action is NightAction.Sleep
        if (panelState.nightSleepActive != wantNightSleep) {
            val wasSleeping = panelState.displayMode == DisplayMode.SLEEPING
            applyTransition(stateMachine.setNightSleepActive(panelState, wantNightSleep, nowMs()))
            if (!wantNightSleep && wasSleeping) {
                hosts
                    .firstOrNull { it.hostId == panelState.activeHostId }
                    ?.let { active ->
                        sessionManager.connect(
                            active,
                            initialPage = panelState.desiredClientPage,
                            initialPageId = panelState.desiredClientPageId,
                        )
                    }
            }
        } else {
            updateUiChrome()
        }
    }

    private fun anyClockWantsSeconds(): Boolean {
        for (i in 0 until pager.childCount) {
            if ((pager.getChildAt(i) as? CanvasPageView)?.wantsSecondTicks() == true) return true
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

    private fun handleWakeIntent(intent: Intent?) {
        if (intent == null) return
        val hostId = intent.getStringExtra(HostWakeService.EXTRA_HOST_ID).orEmpty()
        val nightEnded = intent.getBooleanExtra(HostWakeService.EXTRA_NIGHT_ENDED, false)
        if (hostId.isNotEmpty() || nightEnded) {
            handleHostWokeFromSleep(hostId, nightEnded)
        }
    }

    private fun handleHostWokeFromSleep(hostId: String, nightEnded: Boolean) {
        hosts = hostRepo.getHosts()
        if (nightEnded) {
            nightController.evaluate()
        }
        if (hostId.isEmpty()) return
        val wokeHost = hosts.firstOrNull { it.hostId == hostId } ?: return
        val wasSleeping = panelState.displayMode == DisplayMode.SLEEPING
        val prevActiveId = panelState.activeHostId
        applyTransition(stateMachine.onHostStatus(panelState, hostId, HostStatus.ONLINE, nowMs()))
        // If activeHostId stayed unchanged after sleep disconnect, explicitly reconnect WSS now.
        if (
            wasSleeping && panelState.activeHostId == prevActiveId && !panelState.nightSleepActive
        ) {
            sessionManager.connect(
                wokeHost,
                initialPage = panelState.desiredClientPage,
                initialPageId = panelState.desiredClientPageId,
            )
        }
    }

    private fun nowMs(): Long = System.currentTimeMillis()
}
