package dev.ondee.panel.data

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import dev.ondee.panel.model.PairedHost
import dev.ondee.panel.net.OndeApiClient
import java.io.File
import java.util.concurrent.Executors

/**
 * Two-level 64x64 PNG icon cache (in-memory LRU + immutable on-disk hash cache). Icons are never
 * re-fetched once cached by content hash.
 */
class IconCache(
    context: Context,
    private val apiClient: OndeApiClient,
) {
    private val cacheDir = File(context.applicationContext.cacheDir, "icons").apply { mkdirs() }
    private val mainHandler = Handler(Looper.getMainLooper())
    private val executor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "ondee-icon-loader").apply { isDaemon = true }
    }

    private val memoryCache =
        object : LruCache<String, Bitmap>(MAX_MEMORY_ICONS) {
            override fun sizeOf(key: String, value: Bitmap): Int = 1
        }

    private val pendingLock = Any()
    private val pendingCallbacks = HashMap<String, MutableList<(Bitmap?) -> Unit>>()

    fun getMemoryCached(hash: String): Bitmap? {
        if (!isValidHash(hash)) return null
        return memoryCache.get(hash)
    }

    fun loadIcon(host: PairedHost, hash: String, onLoaded: (Bitmap?) -> Unit) {
        if (!isValidHash(hash)) {
            onLoaded(null)
            return
        }
        memoryCache.get(hash)?.let { cached ->
            onLoaded(cached)
            return
        }

        val shouldFetch: Boolean
        synchronized(pendingLock) {
            val list = pendingCallbacks[hash]
            if (list != null) {
                list.add(onLoaded)
                shouldFetch = false
            } else {
                pendingCallbacks[hash] = mutableListOf(onLoaded)
                shouldFetch = true
            }
        }
        if (!shouldFetch) return

        executor.execute {
            val bitmap = loadFromDiskOrNetwork(host, hash)
            if (bitmap != null) {
                memoryCache.put(hash, bitmap)
            }
            val callbacks: List<(Bitmap?) -> Unit>
            synchronized(pendingLock) {
                callbacks = pendingCallbacks.remove(hash).orEmpty()
            }
            mainHandler.post {
                for (cb in callbacks) {
                    cb(bitmap)
                }
            }
        }
    }

    fun shutdown() {
        executor.shutdownNow()
    }

    private fun loadFromDiskOrNetwork(host: PairedHost, hash: String): Bitmap? {
        val file = File(cacheDir, "$hash.png")
        if (file.isFile && file.length() > 0L) {
            val decoded = decodeBitmap(file.readBytes())
            if (decoded != null) return decoded
            file.delete()
        }

        val bytes = apiClient.fetchIconPng(host, hash) ?: return null
        val decoded = decodeBitmap(bytes) ?: return null
        try {
            val tmp = File(cacheDir, "$hash.png.tmp")
            tmp.writeBytes(bytes)
            if (!tmp.renameTo(file)) {
                file.writeBytes(bytes)
                tmp.delete()
            }
        } catch (_: Exception) {
            // Disk write failure is non-fatal; bitmap still cached in RAM.
        }
        return decoded
    }

    private fun decodeBitmap(bytes: ByteArray): Bitmap? =
        try {
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
        } catch (_: Exception) {
            null
        }

    private fun isValidHash(hash: String): Boolean =
        hash.length in 6..128 &&
            hash.all {
                it in '0'..'9' || it in 'a'..'f' || it in 'A'..'F' || it == '_' || it == '-'
            }

    companion object {
        private const val MAX_MEMORY_ICONS = 64
    }
}
