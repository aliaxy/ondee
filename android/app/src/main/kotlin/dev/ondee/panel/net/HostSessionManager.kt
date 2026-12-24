package dev.ondee.panel.net

import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.protocol.PageState
import dev.ondee.panel.protocol.ProtocolCodec
import dev.ondee.panel.protocol.ServerMessage
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

object BackoffCalculator {
    private val stepsMs = longArrayOf(1_000L, 2_000L, 4_000L, 8_000L, 15_000L)

    fun delayMs(attemptIndex: Int): Long {
        if (attemptIndex <= 0) return stepsMs[0]
        val idx = attemptIndex.coerceAtMost(stepsMs.lastIndex)
        return stepsMs[idx]
    }
}

/**
 * Manages the active host's persistent WSS connection with exponential backoff reconnect,
 * multi-address cycling, 15s application ping/pong heartbeat, and immediate client.state reporting.
 */
class HostSessionManager(
    private val callback: Callback,
    private val appVersion: String = "",
    private val heartbeatIntervalMs: Long = 15_000L,
    private val staleTimeoutMs: Long = 35_000L,
    private val nowMsProvider: () -> Long = System::currentTimeMillis,
) {
    interface Callback {
        fun onConnecting(hostId: String)

        fun onConnected(hostId: String)

        fun onDisconnected(hostId: String, unauthorized: Boolean, reason: String)

        fun onMessage(hostId: String, message: ServerMessage)
    }

    private val scheduler: ScheduledExecutorService =
        Executors.newSingleThreadScheduledExecutor { r ->
            Thread(r, "ondee-ws-sched").apply { isDaemon = true }
        }
    private val ioExecutor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "ondee-ws-io").apply { isDaemon = true }
    }

    private val generation = AtomicInteger(0)
    private val lastRxMs = AtomicLong(0L)

    @Volatile private var currentHost: PairedHost? = null

    @Volatile private var currentPage: PageState = PageState.METRICS

    @Volatile private var currentPageId: String? = null

    @Volatile private var activeClient: OndeWebSocketClient? = null

    @Volatile private var isConnected: Boolean = false

    private var reconnectFuture: ScheduledFuture<*>? = null
    private var heartbeatFuture: ScheduledFuture<*>? = null
    private var attemptCount = 0
    private var addressIndex = 0

    @Synchronized
    fun connect(
        host: PairedHost,
        initialPage: PageState = currentPage,
        initialPageId: String? = currentPageId,
    ) {
        currentHost = host
        currentPage = initialPage
        currentPageId = initialPageId
        attemptCount = 0
        addressIndex = 0
        val gen = generation.incrementAndGet()
        cancelTimersLocked()
        activeClient?.close()
        activeClient = null
        isConnected = false
        scheduleConnectLocked(gen, delayMs = 0L)
    }

    @Synchronized
    fun updateHostAddresses(host: PairedHost) {
        if (currentHost?.hostId == host.hostId) {
            currentHost = host
        }
    }

    @Synchronized
    fun updatePage(page: PageState, pageId: String? = null) {
        if (currentPage == page && currentPageId == pageId && isConnected) return
        currentPage = page
        currentPageId = pageId
        val client = activeClient
        if (isConnected && client != null) {
            scheduler.execute {
                client.sendText(ProtocolCodec.encodeClientState(page, pageId, appVersion))
            }
        }
    }

    @Synchronized
    fun disconnect() {
        generation.incrementAndGet()
        currentHost = null
        isConnected = false
        cancelTimersLocked()
        activeClient?.close()
        activeClient = null
    }

    fun shutdown() {
        disconnect()
        scheduler.shutdownNow()
        ioExecutor.shutdownNow()
    }

    @Synchronized
    private fun scheduleConnectLocked(gen: Int, delayMs: Long) {
        if (gen != generation.get()) return
        reconnectFuture?.cancel(false)
        reconnectFuture =
            scheduler.schedule(
                { launchConnection(gen) },
                delayMs,
                TimeUnit.MILLISECONDS,
            )
    }

    private fun launchConnection(gen: Int) {
        val host: PairedHost
        val address: String
        synchronized(this) {
            if (gen != generation.get()) return
            host = currentHost ?: return
            if (host.addresses.isEmpty()) return
            address = host.addresses[addressIndex % host.addresses.size]
            addressIndex++
        }

        callback.onConnecting(host.hostId)

        ioExecutor.execute {
            if (gen != generation.get()) return@execute
            val client =
                OndeWebSocketClient(
                    host = address,
                    port = host.port,
                    fingerprint = host.fingerprint,
                    token = host.token,
                    appVersion = appVersion,
                    readTimeoutMs = (staleTimeoutMs + 5_000L).toInt(),
                )
            synchronized(this) {
                if (gen != generation.get()) {
                    client.close()
                    return@execute
                }
                activeClient = client
            }

            client.connectAndRun(
                object : OndeWebSocketClient.Listener {
                    override fun onOpen() {
                        if (gen != generation.get()) {
                            client.close()
                            return
                        }
                        val pageToReport: PageState
                        val pageIdToReport: String?
                        synchronized(this@HostSessionManager) {
                            attemptCount = 0
                            isConnected = true
                            lastRxMs.set(nowMsProvider())
                            pageToReport = currentPage
                            pageIdToReport = currentPageId
                            startHeartbeatLocked(gen, client)
                        }
                        // Immediately sync active page/page_id so server applies per-page
                        // zero-poll.
                        client.sendText(
                            ProtocolCodec.encodeClientState(
                                pageToReport,
                                pageIdToReport,
                                appVersion,
                            )
                        )
                        callback.onConnected(host.hostId)
                    }

                    override fun onTextMessage(text: String) {
                        if (gen != generation.get()) return
                        lastRxMs.set(nowMsProvider())
                        val msg = ProtocolCodec.decodeServerMessage(text) ?: return
                        callback.onMessage(host.hostId, msg)
                    }

                    override fun onClosed(reason: String) {
                        handleDisconnect(gen, host.hostId, unauthorized = false, reason = reason)
                    }

                    override fun onFailure(error: Throwable) {
                        val unauth = error is UnauthorizedWebSocketException
                        handleDisconnect(
                            gen = gen,
                            hostId = host.hostId,
                            unauthorized = unauth,
                            reason = error.message ?: error.javaClass.simpleName,
                        )
                    }
                }
            )
        }
    }

    private fun handleDisconnect(gen: Int, hostId: String, unauthorized: Boolean, reason: String) {
        synchronized(this) {
            if (gen != generation.get()) return
            isConnected = false
            activeClient = null
            heartbeatFuture?.cancel(false)
            heartbeatFuture = null

            if (!unauthorized) {
                val delay = BackoffCalculator.delayMs(attemptCount)
                attemptCount++
                scheduleConnectLocked(gen, delay)
            }
        }
        callback.onDisconnected(hostId, unauthorized, reason)
    }

    @Synchronized
    private fun startHeartbeatLocked(gen: Int, client: OndeWebSocketClient) {
        heartbeatFuture?.cancel(false)
        heartbeatFuture =
            scheduler.scheduleAtFixedRate(
                {
                    if (gen != generation.get() || !isConnected) return@scheduleAtFixedRate
                    val idleMs = nowMsProvider() - lastRxMs.get()
                    if (idleMs >= staleTimeoutMs) {
                        client.close()
                        return@scheduleAtFixedRate
                    }
                    if (!client.sendText(ProtocolCodec.encodePing())) {
                        client.close()
                    }
                },
                heartbeatIntervalMs,
                heartbeatIntervalMs,
                TimeUnit.MILLISECONDS,
            )
    }

    @Synchronized
    private fun cancelTimersLocked() {
        reconnectFuture?.cancel(false)
        reconnectFuture = null
        heartbeatFuture?.cancel(false)
        heartbeatFuture = null
    }
}
