package dev.ondee.panel.state

import dev.ondee.panel.protocol.PageState

enum class HostStatus {
    ONLINE,
    CONNECTING,
    OFFLINE,
}

enum class DisplayMode {
    PAIRING,
    PANEL,
    STANDBY_CLOCK,
    SLEEPING,
}

sealed interface PanelEffect {
    data class ConnectHost(val hostId: String) : PanelEffect

    data object WakeScreen : PanelEffect

    data class KeepScreenOn(val enabled: Boolean) : PanelEffect

    data class SleepProbe(val active: Boolean) : PanelEffect

    data class ReportClientState(
        val page: PageState,
        val pageId: String? = null,
    ) : PanelEffect
}

data class PanelState(
    val hostIds: List<String> = emptyList(),
    val activeHostId: String? = null,
    val hostStatuses: Map<String, HostStatus> = emptyMap(),
    val displayMode: DisplayMode = DisplayMode.PAIRING,
    val activePageIsLauncher: Boolean = false,
    val activePanelPage: PageState = PageState.METRICS,
    val activePanelPageId: String? = null,
    val keepClockAlwaysOn: Boolean = false,
    val manualStandby: Boolean = false,
    val nightSleepActive: Boolean = false,
    val activeHostOfflineSinceMs: Long? = null,
    val allOfflineSinceMs: Long? = null,
) {
    val activeHostStatus: HostStatus
        get() = activeHostId?.let { hostStatuses[it] } ?: HostStatus.OFFLINE

    val anyHostOnline: Boolean
        get() = hostIds.any { hostStatuses[it] == HostStatus.ONLINE }

    val desiredClientPage: PageState
        get() =
            when (displayMode) {
                DisplayMode.SLEEPING -> PageState.ASLEEP
                DisplayMode.STANDBY_CLOCK,
                DisplayMode.PAIRING -> PageState.CLOCK
                DisplayMode.PANEL ->
                    if (activePageIsLauncher) PageState.LAUNCHER else activePanelPage
            }

    val desiredClientPageId: String?
        get() =
            if (displayMode == DisplayMode.PANEL && desiredClientPage == PageState.CANVAS) {
                activePanelPageId
            } else {
                null
            }
}

data class TransitionResult(
    val state: PanelState,
    val effects: List<PanelEffect>,
    val nextTickAtMs: Long?,
)

/**
 * Deterministic state machine governing multi-host selection, 15s auto-failover, 5s standby clock
 * entry, 10m auto-sleep (with optional always-on clock override), and automatic wake when any
 * paired host returns online.
 */
class PanelStateMachine(
    private val standbyDelayMs: Long = DEFAULT_STANDBY_DELAY_MS,
    private val sleepDelayMs: Long = DEFAULT_SLEEP_DELAY_MS,
    private val failoverDelayMs: Long = DEFAULT_FAILOVER_DELAY_MS,
) {
    fun setHosts(current: PanelState, hostIds: List<String>, nowMs: Long): TransitionResult {
        val uniqueIds = hostIds.distinct()
        if (uniqueIds.isEmpty()) {
            val next =
                PanelState(
                    keepClockAlwaysOn = current.keepClockAlwaysOn,
                    nightSleepActive = current.nightSleepActive,
                    displayMode = DisplayMode.PAIRING,
                )
            return finalize(current, next, emptyList(), nowMs)
        }

        val activeId =
            if (current.activeHostId != null && current.activeHostId in uniqueIds) {
                current.activeHostId
            } else {
                uniqueIds.first()
            }
        val statuses = uniqueIds.associateWith { id ->
            current.hostStatuses[id] ?: HostStatus.OFFLINE
        }
        val activeChanged = activeId != current.activeHostId
        val next =
            current.copy(
                hostIds = uniqueIds,
                activeHostId = activeId,
                hostStatuses = statuses,
                displayMode =
                    if (current.displayMode == DisplayMode.PAIRING) DisplayMode.PANEL
                    else current.displayMode,
                activeHostOfflineSinceMs =
                    if (activeChanged) null else current.activeHostOfflineSinceMs,
            )
        val extra = if (activeChanged) listOf(PanelEffect.ConnectHost(activeId)) else emptyList()
        return evaluate(current, next, extra, nowMs)
    }

    fun selectHost(current: PanelState, hostId: String, nowMs: Long): TransitionResult {
        if (hostId !in current.hostIds) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        val next =
            current.copy(
                activeHostId = hostId,
                manualStandby = false,
                displayMode = DisplayMode.PANEL,
                activeHostOfflineSinceMs =
                    if (current.hostStatuses[hostId] == HostStatus.ONLINE) null else nowMs,
            )
        return evaluate(current, next, listOf(PanelEffect.ConnectHost(hostId)), nowMs)
    }

    fun onHostStatus(
        current: PanelState,
        hostId: String,
        status: HostStatus,
        nowMs: Long,
    ): TransitionResult {
        if (hostId !in current.hostIds) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        val updatedStatuses = current.hostStatuses.toMutableMap()
        updatedStatuses[hostId] = status

        var next = current.copy(hostStatuses = updatedStatuses)
        val extra = ArrayList<PanelEffect>()

        if (status == HostStatus.ONLINE && !current.nightSleepActive && !current.manualStandby) {
            // Wake immediately from offline standby clock or sleep when any paired host returns.
            if (current.displayMode == DisplayMode.SLEEPING) {
                extra.add(PanelEffect.WakeScreen)
            }
            if (
                current.displayMode == DisplayMode.STANDBY_CLOCK ||
                    current.displayMode == DisplayMode.SLEEPING
            ) {
                next = next.copy(displayMode = DisplayMode.PANEL, allOfflineSinceMs = null)
                if (next.activeHostId != hostId && next.activeHostStatus != HostStatus.ONLINE) {
                    next = next.copy(activeHostId = hostId, activeHostOfflineSinceMs = null)
                    extra.add(PanelEffect.ConnectHost(hostId))
                }
            }
        }

        if (hostId == next.activeHostId) {
            next =
                when (status) {
                    HostStatus.ONLINE -> next.copy(activeHostOfflineSinceMs = null)
                    HostStatus.CONNECTING,
                    HostStatus.OFFLINE ->
                        if (next.activeHostOfflineSinceMs == null)
                            next.copy(activeHostOfflineSinceMs = nowMs)
                        else next
                }
        }

        return evaluate(current, next, extra, nowMs)
    }

    fun onPageChanged(current: PanelState, isLauncher: Boolean, nowMs: Long): TransitionResult =
        onPanelPageChanged(
            current = current,
            page = if (isLauncher) PageState.LAUNCHER else PageState.METRICS,
            nowMs = nowMs,
        )

    fun onPanelPageChanged(
        current: PanelState,
        page: PageState,
        nowMs: Long,
        pageId: String? = null,
    ): TransitionResult {
        val isLauncher = page == PageState.LAUNCHER
        val normalizedPageId = if (page == PageState.CANVAS) pageId?.ifBlank { null } else null
        if (
            current.activePanelPage == page &&
                current.activePageIsLauncher == isLauncher &&
                current.activePanelPageId == normalizedPageId
        ) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        val next =
            current.copy(
                activePanelPage = page,
                activePageIsLauncher = isLauncher,
                activePanelPageId = normalizedPageId,
            )
        return finalize(current, next, emptyList(), nowMs)
    }

    fun setKeepClockAlwaysOn(current: PanelState, enabled: Boolean, nowMs: Long): TransitionResult {
        if (current.keepClockAlwaysOn == enabled) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        var next = current.copy(keepClockAlwaysOn = enabled)
        val extra = ArrayList<PanelEffect>()
        if (enabled && !current.nightSleepActive && current.displayMode == DisplayMode.SLEEPING) {
            next = next.copy(displayMode = DisplayMode.STANDBY_CLOCK)
            extra.add(PanelEffect.WakeScreen)
        }
        return evaluate(current, next, extra, nowMs)
    }

    fun enterManualStandby(current: PanelState, nowMs: Long): TransitionResult {
        if (current.hostIds.isEmpty() || current.manualStandby) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        val next = current.copy(manualStandby = true)
        return evaluate(current, next, emptyList(), nowMs)
    }

    fun exitManualStandby(current: PanelState, nowMs: Long): TransitionResult {
        if (!current.manualStandby) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        val next = current.copy(manualStandby = false)
        return evaluate(current, next, emptyList(), nowMs)
    }

    fun setNightSleepActive(current: PanelState, active: Boolean, nowMs: Long): TransitionResult {
        if (current.nightSleepActive == active) {
            return TransitionResult(current, emptyList(), nextTickAtMs(current))
        }
        val next = current.copy(nightSleepActive = active)
        val extra = ArrayList<PanelEffect>()
        if (!active && current.displayMode == DisplayMode.SLEEPING) {
            if (current.anyHostOnline || current.keepClockAlwaysOn) {
                extra.add(PanelEffect.WakeScreen)
            }
        }
        return evaluate(current, next, extra, nowMs)
    }

    fun tick(current: PanelState, nowMs: Long): TransitionResult =
        evaluate(current, current, emptyList(), nowMs)

    private fun evaluate(
        previous: PanelState,
        candidate: PanelState,
        initialEffects: List<PanelEffect>,
        nowMs: Long,
    ): TransitionResult {
        if (candidate.hostIds.isEmpty()) {
            return finalize(
                previous,
                candidate.copy(displayMode = DisplayMode.PAIRING),
                initialEffects,
                nowMs,
            )
        }

        var next = candidate
        val effects = ArrayList(initialEffects)

        // Track active host offline timer for 15s auto-failover.
        if (next.activeHostStatus == HostStatus.ONLINE) {
            next = next.copy(activeHostOfflineSinceMs = null)
        } else if (next.activeHostOfflineSinceMs == null) {
            next = next.copy(activeHostOfflineSinceMs = nowMs)
        }

        // Auto-failover if active host has been disconnected > 15s and another host is online.
        val activeOfflineSince = next.activeHostOfflineSinceMs
        if (activeOfflineSince != null && nowMs - activeOfflineSince >= failoverDelayMs) {
            val fallback =
                next.hostIds.firstOrNull { id ->
                    id != next.activeHostId && next.hostStatuses[id] == HostStatus.ONLINE
                }
            if (fallback != null) {
                next =
                    next.copy(
                        activeHostId = fallback,
                        activeHostOfflineSinceMs = null,
                        displayMode = DisplayMode.PANEL,
                        allOfflineSinceMs = null,
                    )
                effects.add(PanelEffect.ConnectHost(fallback))
            }
        }

        // Priority 1: Night sleep short-circuits everything (always-on yields during night window).
        if (next.nightSleepActive) {
            next = next.copy(displayMode = DisplayMode.SLEEPING)
            return finalize(previous, next, effects, nowMs)
        }

        // Priority 2: Manual online standby stays on STANDBY_CLOCK (reports clock -> 0.0% server
        // CPU).
        if (next.manualStandby) {
            if (next.anyHostOnline) {
                next = next.copy(allOfflineSinceMs = null, displayMode = DisplayMode.STANDBY_CLOCK)
                return finalize(previous, next, effects, nowMs)
            }
            val since = next.allOfflineSinceMs ?: nowMs
            next = next.copy(allOfflineSinceMs = since)
            val elapsed = nowMs - since
            val targetMode =
                if (!next.keepClockAlwaysOn && elapsed >= sleepDelayMs) {
                    DisplayMode.SLEEPING
                } else {
                    DisplayMode.STANDBY_CLOCK
                }
            next = next.copy(displayMode = targetMode)
            return finalize(previous, next, effects, nowMs)
        }

        // Priority 3: Standard online panel / 5s offline standby / 10m auto-sleep rules.
        if (next.anyHostOnline) {
            next = next.copy(allOfflineSinceMs = null)
            if (
                next.displayMode == DisplayMode.STANDBY_CLOCK ||
                    next.displayMode == DisplayMode.SLEEPING
            ) {
                next = next.copy(displayMode = DisplayMode.PANEL)
            }
        } else {
            val since = next.allOfflineSinceMs ?: nowMs
            next = next.copy(allOfflineSinceMs = since)
            val elapsed = nowMs - since
            val targetMode =
                when {
                    !next.keepClockAlwaysOn && elapsed >= sleepDelayMs -> DisplayMode.SLEEPING
                    elapsed >= standbyDelayMs -> DisplayMode.STANDBY_CLOCK
                    else -> DisplayMode.PANEL
                }
            next = next.copy(displayMode = targetMode)
        }

        return finalize(previous, next, effects, nowMs)
    }

    private fun finalize(
        previous: PanelState,
        next: PanelState,
        extraEffects: List<PanelEffect>,
        @Suppress("UNUSED_PARAMETER") nowMs: Long,
    ): TransitionResult {
        val effects = ArrayList(extraEffects)

        val prevKeepOn = previous.displayMode != DisplayMode.SLEEPING
        val nextKeepOn = next.displayMode != DisplayMode.SLEEPING
        if (prevKeepOn != nextKeepOn) {
            effects.add(PanelEffect.KeepScreenOn(nextKeepOn))
        }

        val prevSleepProbe = previous.displayMode == DisplayMode.SLEEPING
        val nextSleepProbe = next.displayMode == DisplayMode.SLEEPING
        if (prevSleepProbe != nextSleepProbe) {
            effects.add(PanelEffect.SleepProbe(nextSleepProbe))
        }

        if (
            previous.desiredClientPage != next.desiredClientPage ||
                previous.desiredClientPageId != next.desiredClientPageId
        ) {
            effects.add(
                PanelEffect.ReportClientState(next.desiredClientPage, next.desiredClientPageId)
            )
        }

        return TransitionResult(
            state = next,
            effects = effects,
            nextTickAtMs = nextTickAtMs(next),
        )
    }

    private fun nextTickAtMs(state: PanelState): Long? {
        if (state.hostIds.isEmpty()) return null
        val candidates = ArrayList<Long>(2)

        val activeOfflineSince = state.activeHostOfflineSinceMs
        if (activeOfflineSince != null && state.hostIds.size > 1) {
            val hasOnlineFallback =
                state.hostIds.any { id ->
                    id != state.activeHostId && state.hostStatuses[id] == HostStatus.ONLINE
                }
            if (hasOnlineFallback) {
                candidates.add(activeOfflineSince + failoverDelayMs)
            }
        }

        val allOfflineSince = state.allOfflineSinceMs
        if (allOfflineSince != null && !state.anyHostOnline) {
            when (state.displayMode) {
                DisplayMode.PANEL -> candidates.add(allOfflineSince + standbyDelayMs)
                DisplayMode.STANDBY_CLOCK ->
                    if (!state.keepClockAlwaysOn) {
                        candidates.add(allOfflineSince + sleepDelayMs)
                    }
                DisplayMode.SLEEPING,
                DisplayMode.PAIRING -> Unit
            }
        }

        return candidates.minOrNull()
    }

    companion object {
        const val DEFAULT_STANDBY_DELAY_MS = 5_000L
        const val DEFAULT_SLEEP_DELAY_MS = 10 * 60 * 1_000L
        const val DEFAULT_FAILOVER_DELAY_MS = 15_000L
    }
}
