package dev.ondee.panel.net

import dev.ondee.panel.data.HostRepository
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.state.DisplayMode
import dev.ondee.panel.state.HostStatus
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

/**
 * Background UDP/TCP reachability prober active only while the primary host is disconnected and the
 * panel is not asleep, supporting 15s multi-host failover and DHCP endpoint refresh.
 */
class FailoverProbeController(
    private val hostRepo: HostRepository,
    private val apiClient: OndeApiClient,
    private val discoveryClient: UdpDiscoveryClient,
    private val onEndpointUpdated: (PairedHost) -> Unit,
    private val onHostReachable: (PairedHost) -> Unit,
    private val onSecondaryOffline: (String) -> Unit,
) {
    private val scheduler = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "ondee-failover-probe").apply { isDaemon = true }
    }
    private var probeFuture: ScheduledFuture<*>? = null

    @Volatile private var activeHostId: String? = null
    @Volatile private var displayMode: DisplayMode = DisplayMode.PAIRING
    @Volatile private var hostStatuses: Map<String, HostStatus> = emptyMap()

    fun reconcile(
        hasHosts: Boolean,
        activeHostId: String?,
        activeHostStatus: HostStatus,
        displayMode: DisplayMode,
        statuses: Map<String, HostStatus>,
    ) {
        this.activeHostId = activeHostId
        this.displayMode = displayMode
        this.hostStatuses = statuses

        val needProbe =
            hasHosts && activeHostStatus != HostStatus.ONLINE && displayMode != DisplayMode.SLEEPING
        if (needProbe && probeFuture == null) {
            probeFuture =
                scheduler.scheduleWithFixedDelay(
                    ::runProbeOnce,
                    2_000L,
                    5_000L,
                    TimeUnit.MILLISECONDS,
                )
        } else if (!needProbe && probeFuture != null) {
            stop()
        }
    }

    fun stop() {
        probeFuture?.cancel(false)
        probeFuture = null
    }

    fun shutdown() {
        stop()
        scheduler.shutdownNow()
    }

    private fun runProbeOnce() {
        val snapshotHosts = hostRepo.getHosts()
        if (snapshotHosts.isEmpty()) return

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
                onEndpointUpdated(updated)
            }
        }

        val currentActive = activeHostId
        val inStandby = displayMode == DisplayMode.STANDBY_CLOCK
        val statuses = hostStatuses
        for (h in hostRepo.getHosts()) {
            val isSecondary = h.hostId != currentActive
            if (!isSecondary && !inStandby) continue

            val reachableByUdp =
                discoveredById[h.hostId]?.fingerprint.equals(h.fingerprint, ignoreCase = true)
            val reachable =
                reachableByUdp ||
                    h.addresses.any { addr ->
                        apiClient.probeTcpReachable(addr, h.port, timeoutMs = 1_200)
                    }
            if (reachable) {
                onHostReachable(h)
            } else if (isSecondary && statuses[h.hostId] == HostStatus.ONLINE) {
                onSecondaryOffline(h.hostId)
            }
        }
    }
}
