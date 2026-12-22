package dev.ondee.panel.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import dev.ondee.panel.MainActivity
import dev.ondee.panel.R
import dev.ondee.panel.data.HostRepository
import dev.ondee.panel.net.OndeApiClient
import dev.ondee.panel.net.UdpDiscoveryClient
import dev.ondee.panel.state.NightScheduleEvaluator
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Ultra-lightweight silent foreground service active ONLY while the panel is in 10-minute
 * auto-sleep mode. Probes paired hosts every 15s via UDP 9092 + TCP connect and auto-wakes
 * MainActivity as soon as any paired host comes back online.
 */
class HostWakeService : Service() {
    private val scheduler = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "ondee-sleep-probe").apply { isDaemon = true }
    }
    private val apiClient = OndeApiClient(connectTimeoutMs = 1_500, readTimeoutMs = 2_000)
    private val discoveryClient = UdpDiscoveryClient()
    private val wokeTriggered = AtomicBoolean(false)
    private val wasInNightSleep = AtomicBoolean(false)

    private lateinit var hostRepo: HostRepository
    private var probeFuture: ScheduledFuture<*>? = null

    override fun onCreate() {
        super.onCreate()
        hostRepo = HostRepository(this)
        ensureChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopSelf()
            return START_NOT_STICKY
        }

        val notification = buildNotification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }

        if (probeFuture == null) {
            wokeTriggered.set(false)
            probeFuture =
                scheduler.scheduleWithFixedDelay(
                    ::probeOnce,
                    PROBE_INITIAL_DELAY_MS,
                    PROBE_INTERVAL_MS,
                    TimeUnit.MILLISECONDS,
                )
        }
        return START_STICKY
    }

    override fun onDestroy() {
        super.onDestroy()
        probeFuture?.cancel(true)
        probeFuture = null
        scheduler.shutdownNow()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun probeOnce() {
        if (wokeTriggered.get()) return
        val hosts = hostRepo.getHosts()
        if (hosts.isEmpty()) {
            stopSelf()
            return
        }

        // Respect active night sleep window for the active host; do not wake until window ends.
        val activeStandby = hostRepo.getStandbySettings(hostRepo.getActiveHostId())
        val inNightSleep = NightScheduleEvaluator.isNightSleepActive(activeStandby.night)
        if (inNightSleep) {
            wasInNightSleep.set(true)
            return
        }
        val nightJustEnded = wasInNightSleep.compareAndSet(true, false)
        if (nightJustEnded && hostRepo.isKeepClockAlwaysOn()) {
            if (wokeTriggered.compareAndSet(false, true)) {
                notifyWake(hostId = "", nightEnded = true)
                stopSelf()
                return
            }
        }

        // 1. Lightweight UDP 9092 broadcast (handles DHCP IP changes as well).
        val discovered =
            try {
                discoveryClient.probeOnce(timeoutMs = 800)
            } catch (_: Exception) {
                emptyList()
            }
        val discoveredById = discovered.associateBy { it.hostId }

        for (d in discovered) {
            hostRepo.mergeDiscoveredEndpoint(
                hostId = d.hostId,
                fingerprint = d.fingerprint,
                address = d.address,
                port = d.port,
                name = d.name,
                os = d.os,
            )
        }

        // 2. Check if any paired host responded via UDP or TCP connect (cross-subnet / Tailscale).
        for (host in hostRepo.getHosts()) {
            val udpHit =
                discoveredById[host.hostId]?.fingerprint.equals(host.fingerprint, ignoreCase = true)
            val tcpHit =
                udpHit ||
                    host.addresses.any { addr ->
                        apiClient.probeTcpReachable(addr, host.port, timeoutMs = 1_200)
                    }
            if (tcpHit && wokeTriggered.compareAndSet(false, true)) {
                notifyWake(hostId = host.hostId, nightEnded = nightJustEnded)
                stopSelf()
                return
            }
        }
    }

    private fun notifyWake(hostId: String, nightEnded: Boolean) {
        ScreenWakeHelper.pulseScreenWake(this)

        // Notify live MainActivity via app-scoped broadcast.
        val broadcast =
            Intent(ACTION_HOST_WOKE).apply {
                setPackage(packageName)
                putExtra(EXTRA_HOST_ID, hostId)
                putExtra(EXTRA_NIGHT_ENDED, nightEnded)
            }
        sendBroadcast(broadcast)

        // Also bring MainActivity forward in case it was paused/backgrounded (works directly on API
        // 26-28/LX04).
        try {
            val activityIntent =
                Intent(this, MainActivity::class.java).apply {
                    addFlags(
                        Intent.FLAG_ACTIVITY_NEW_TASK or
                            Intent.FLAG_ACTIVITY_SINGLE_TOP or
                            Intent.FLAG_ACTIVITY_CLEAR_TOP
                    )
                    putExtra(EXTRA_HOST_ID, hostId)
                    putExtra(EXTRA_NIGHT_ENDED, nightEnded)
                }
            startActivity(activityIntent)
        } catch (_: Exception) {
            // Broadcast already notifies top MainActivity on stricter Android 14+ devices.
        }
    }

    private fun ensureChannel() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
        val channel =
            NotificationChannel(
                    CHANNEL_ID,
                    getString(R.string.wake_service_channel),
                    NotificationManager.IMPORTANCE_MIN,
                )
                .apply {
                    setShowBadge(false)
                    enableLights(false)
                    enableVibration(false)
                    setSound(null, null)
                }
        nm.createNotificationChannel(channel)
    }

    private fun buildNotification(): Notification {
        val openIntent =
            Intent(this, MainActivity::class.java).apply {
                addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            }
        val piFlags = PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        val pendingIntent = PendingIntent.getActivity(this, 0, openIntent, piFlags)

        return Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(getString(R.string.wake_service_title))
            .setContentText(getString(R.string.wake_service_text))
            .setOngoing(true)
            .setContentIntent(pendingIntent)
            .build()
    }

    companion object {
        const val ACTION_HOST_WOKE = "dev.ondee.panel.ACTION_HOST_WOKE"
        const val EXTRA_HOST_ID = "host_id"
        const val EXTRA_NIGHT_ENDED = "night_ended"

        private const val ACTION_STOP = "dev.ondee.panel.ACTION_STOP_WAKE_SERVICE"
        private const val CHANNEL_ID = "ondee_standby_monitor"
        private const val NOTIFICATION_ID = 9091
        private const val PROBE_INITIAL_DELAY_MS = 5_000L
        private const val PROBE_INTERVAL_MS = 15_000L

        fun start(context: Context) {
            try {
                val intent = Intent(context.applicationContext, HostWakeService::class.java)
                context.applicationContext.startForegroundService(intent)
            } catch (_: Exception) {
                // Gracefully degrade if foreground service start is restricted.
            }
        }

        fun stop(context: Context) {
            try {
                val intent = Intent(context.applicationContext, HostWakeService::class.java)
                context.applicationContext.stopService(intent)
            } catch (_: Exception) {}
        }
    }
}
