package dev.ondee.panel.net

import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64

data class WsFrame(
    val fin: Boolean,
    val opcode: Int,
    val payload: ByteArray,
)

/** Minimal, standards-compliant RFC 6455 framing primitives with zero external dependencies. */
object WebSocketFraming {
    const val OPCODE_CONTINUATION = 0x0
    const val OPCODE_TEXT = 0x1
    const val OPCODE_BINARY = 0x2
    const val OPCODE_CLOSE = 0x8
    const val OPCODE_PING = 0x9
    const val OPCODE_PONG = 0xA

    const val DEFAULT_MAX_PAYLOAD_BYTES = 256 * 1024
    private const val WS_MAGIC_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

    private val secureRandom = SecureRandom()

    fun generateWebSocketKey(): String {
        val nonce = ByteArray(16)
        secureRandom.nextBytes(nonce)
        return Base64.getEncoder().encodeToString(nonce)
    }

    fun computeAcceptKey(secWebSocketKey: String): String {
        val sha1 =
            MessageDigest.getInstance("SHA-1")
                .digest((secWebSocketKey.trim() + WS_MAGIC_GUID).toByteArray(Charsets.US_ASCII))
        return Base64.getEncoder().encodeToString(sha1)
    }

    fun writeFrame(
        out: OutputStream,
        opcode: Int,
        payload: ByteArray,
        mask: Boolean = true,
        fin: Boolean = true,
    ) {
        val len = payload.size
        val b0 = (if (fin) 0x80 else 0x00) or (opcode and 0x0F)
        val maskBit = if (mask) 0x80 else 0x00

        out.write(b0)
        when {
            len <= 125 -> {
                out.write(maskBit or len)
            }
            len <= 65_535 -> {
                out.write(maskBit or 126)
                out.write((len ushr 8) and 0xFF)
                out.write(len and 0xFF)
            }
            else -> {
                out.write(maskBit or 127)
                val lenLong = len.toLong()
                for (shift in 56 downTo 0 step 8) {
                    out.write(((lenLong ushr shift) and 0xFFL).toInt())
                }
            }
        }

        if (mask) {
            val maskKey = ByteArray(4)
            secureRandom.nextBytes(maskKey)
            out.write(maskKey)
            val masked = ByteArray(len)
            for (i in 0 until len) {
                masked[i] = (payload[i].toInt() xor maskKey[i and 3].toInt()).toByte()
            }
            out.write(masked)
        } else if (len > 0) {
            out.write(payload)
        }
        out.flush()
    }

    fun readFrame(
        input: InputStream,
        maxPayloadBytes: Int = DEFAULT_MAX_PAYLOAD_BYTES,
    ): WsFrame {
        val b0 = input.read()
        if (b0 < 0) throw EOFException("WebSocket stream closed")
        val b1 = input.read()
        if (b1 < 0) throw EOFException("Unexpected EOF reading WebSocket frame header")

        val fin = (b0 and 0x80) != 0
        val opcode = b0 and 0x0F
        val masked = (b1 and 0x80) != 0
        var payloadLen = (b1 and 0x7F).toLong()

        when (payloadLen) {
            126L -> {
                val hi = readUnsignedByte(input)
                val lo = readUnsignedByte(input)
                payloadLen = ((hi shl 8) or lo).toLong()
            }
            127L -> {
                val ext = ByteArray(8)
                readFully(input, ext)
                if ((ext[0].toInt() and 0x80) != 0) {
                    throw IOException("Invalid negative 64-bit WebSocket payload length")
                }
                var v = 0L
                for (b in ext) {
                    v = (v shl 8) or (b.toLong() and 0xFFL)
                }
                payloadLen = v
            }
        }

        if (payloadLen > maxPayloadBytes) {
            throw IOException("WebSocket payload $payloadLen exceeds limit $maxPayloadBytes")
        }

        val maskKey =
            if (masked) {
                ByteArray(4).also { readFully(input, it) }
            } else {
                null
            }

        val payload = ByteArray(payloadLen.toInt())
        if (payload.isNotEmpty()) {
            readFully(input, payload)
            if (maskKey != null) {
                for (i in payload.indices) {
                    payload[i] = (payload[i].toInt() xor maskKey[i and 3].toInt()).toByte()
                }
            }
        }

        return WsFrame(fin = fin, opcode = opcode, payload = payload)
    }

    private fun readUnsignedByte(input: InputStream): Int {
        val b = input.read()
        if (b < 0) throw EOFException("Unexpected EOF in WebSocket frame")
        return b
    }

    private fun readFully(input: InputStream, dst: ByteArray) {
        var offset = 0
        while (offset < dst.size) {
            val n = input.read(dst, offset, dst.size - offset)
            if (n < 0) throw EOFException("Unexpected EOF reading WebSocket payload")
            offset += n
        }
    }
}
