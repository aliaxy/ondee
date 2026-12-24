package dev.ondee.panel

import android.content.Context
import android.graphics.Bitmap
import android.os.Handler
import dev.ondee.panel.data.IconCache
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.net.OndeApiClient
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.LyricsPayload
import dev.ondee.panel.service.ScreenWakeHelper
import dev.ondee.panel.ui.CanvasCallbacks
import java.util.concurrent.ExecutorService

/**
 * Host bridge for [CanvasActionDispatcher] so [MainActivity] stays focused on lifecycle/routing.
 */
internal interface CanvasDispatchHost {
    fun activeHost(): PairedHost?

    fun showToast(message: String, isError: Boolean)

    fun applyVolumeState(volume: Int, muted: Boolean, available: Boolean)

    fun onLocalTickNeedChanged()
}

/** Executes interactive canvas card requests (actions, volume, media, assets, notifications). */
internal class CanvasActionDispatcher(
    private val context: Context,
    private val apiClient: OndeApiClient,
    private val iconCache: IconCache,
    private val executor: ExecutorService,
    private val mainHandler: Handler,
    private val host: CanvasDispatchHost,
) : CanvasCallbacks {
    private val lyricsMemLock = Any()
    private val lyricsMemCache =
        object : LinkedHashMap<String, LyricsPayload>(8, 0.75f, true) {
            override fun removeEldestEntry(
                eldest: MutableMap.MutableEntry<String, LyricsPayload>?
            ): Boolean = size > 8
        }

    override fun onActionClick(action: LayoutAction) {
        ScreenWakeHelper.triggerHapticTick(context)
        val target = host.activeHost() ?: return
        executor.execute {
            try {
                val resp = apiClient.execAction(target, action.id)
                mainHandler.post {
                    if (resp.ok) {
                        val msg =
                            when (resp.mode) {
                                "focused" ->
                                    context.getString(R.string.action_focused, action.label)
                                "executed" ->
                                    context.getString(R.string.action_executed, action.label)
                                else -> context.getString(R.string.action_launched, action.label)
                            }
                        host.showToast(msg, isError = false)
                    } else {
                        host.showToast(
                            context.getString(
                                R.string.action_failed,
                                resp.error.ifEmpty { "error" },
                            ),
                            isError = true,
                        )
                    }
                }
            } catch (e: Exception) {
                mainHandler.post {
                    host.showToast(
                        context.getString(R.string.action_failed, e.message ?: "network"),
                        isError = true,
                    )
                }
            }
        }
    }

    override fun onVolumeOp(op: String) {
        ScreenWakeHelper.triggerHapticTick(context)
        val target = host.activeHost() ?: return
        val isSet = op.startsWith("set:")
        val setLevel = if (isSet) op.removePrefix("set:").toIntOrNull() else null
        executor.execute {
            try {
                val resp =
                    if (setLevel != null) {
                        apiClient.controlVolume(target, op = "set", level = setLevel)
                    } else {
                        apiClient.controlVolume(target, op)
                    }
                mainHandler.post {
                    if (resp.ok) {
                        host.applyVolumeState(resp.volume, resp.muted, resp.available)
                    } else {
                        host.showToast(
                            context.getString(
                                R.string.action_failed,
                                resp.error.ifEmpty { "volume" },
                            ),
                            isError = true,
                        )
                    }
                }
            } catch (e: Exception) {
                mainHandler.post {
                    host.showToast(
                        context.getString(R.string.action_failed, e.message ?: "network"),
                        isError = true,
                    )
                }
            }
        }
    }

    override fun onMediaOp(op: String) {
        ScreenWakeHelper.triggerHapticTick(context)
        val target = host.activeHost() ?: return
        executor.execute {
            try {
                if (!apiClient.controlMedia(target, op)) {
                    mainHandler.post {
                        host.showToast(
                            context.getString(R.string.action_failed, "media"),
                            isError = true,
                        )
                    }
                }
            } catch (e: Exception) {
                mainHandler.post {
                    host.showToast(
                        context.getString(R.string.action_failed, e.message ?: "network"),
                        isError = true,
                    )
                }
            }
        }
    }

    override fun onRequestIcon(hash: String, cb: (Bitmap?) -> Unit) {
        val target = host.activeHost()
        if (target != null) iconCache.loadIcon(target, hash, cb) else cb(null)
    }

    override fun onRequestMediaArt(hash: String, cb: (Bitmap?) -> Unit) {
        val target = host.activeHost()
        if (target != null) iconCache.loadMediaArt(target, hash, cb) else cb(null)
    }

    override val onRequestMediaLyrics: (String, (LyricsPayload?) -> Unit) -> Unit = { hash, cb ->
        loadMediaLyrics(hash, cb)
    }

    private fun loadMediaLyrics(hash: String, cb: (LyricsPayload?) -> Unit) {
        if (hash.isBlank()) {
            cb(null)
            return
        }
        synchronized(lyricsMemLock) { lyricsMemCache[hash] }
            ?.let { cached ->
                cb(cached)
                return
            }
        val target = host.activeHost()
        if (target == null) {
            cb(null)
            return
        }
        executor.execute {
            val payload =
                try {
                    apiClient.fetchMediaLyrics(target, hash)
                } catch (_: Exception) {
                    null
                }
            if (payload != null && payload.synced && payload.lines.isNotEmpty()) {
                synchronized(lyricsMemLock) { lyricsMemCache[hash] = payload }
            }
            mainHandler.post { cb(payload) }
        }
    }

    override fun onRequestPhoto(id: String, cb: (Bitmap?) -> Unit) {
        val target = host.activeHost()
        if (target != null) iconCache.loadPhotoRgb565(target, id, cb) else cb(null)
    }

    override fun onMarkNotificationRead(id: String) {
        ScreenWakeHelper.triggerHapticTick(context)
        val target = host.activeHost() ?: return
        executor.execute {
            try {
                apiClient.markNotificationRead(target, id = id, all = false)
            } catch (_: Exception) {
                // Silent retry on next tap; frame refresh reflects server state.
            }
        }
    }

    override fun onClearNotifications(id: String?) {
        ScreenWakeHelper.triggerHapticTick(context)
        val target = host.activeHost() ?: return
        executor.execute {
            try {
                apiClient.clearNotifications(target, id = id)
            } catch (_: Exception) {
                // Silent failure; server frame remains source of truth.
            }
        }
    }

    override fun onToggleNoteLine(cardId: String, lineIndex: Int) {
        ScreenWakeHelper.triggerHapticTick(context)
        val target = host.activeHost() ?: return
        executor.execute {
            try {
                apiClient.toggleNoteChecklist(target, cardId, lineIndex)
            } catch (_: Exception) {
                // Silent failure; next server frame restores authoritative state.
            }
        }
    }

    override fun onLocalTickNeedChanged() {
        host.onLocalTickNeedChanged()
    }
}
