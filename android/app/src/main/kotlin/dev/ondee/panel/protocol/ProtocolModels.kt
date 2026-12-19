package dev.ondee.panel.protocol

object ProtocolConstants {
    const val VERSION = 1
    const val DEFAULT_TLS_PORT = 9091
    const val DEFAULT_DISCOVERY_PORT = 9092
    const val PAIR_SESSION_TTL_SEC = 120
}

enum class PageState(val wireValue: String) {
    METRICS("metrics"),
    LAUNCHER("launcher"),
    CLOCK("clock"),
    ASLEEP("asleep"),
}

enum class WidgetKind(val wireValue: String) {
    METRIC("metric"),
    STAT_PAIR("stat_pair"),
    ACTION_GRID("action_grid"),
    TEXT("text"),
    ;

    companion object {
        fun fromWire(value: String): WidgetKind? = entries.firstOrNull { it.wireValue == value }
    }
}

enum class MetricLevel(val wireValue: String) {
    OK("ok"),
    WARN("warn"),
    CRIT("crit"),
    ;

    companion object {
        fun fromWire(value: String?): MetricLevel =
            entries.firstOrNull { it.wireValue == value } ?: OK
    }
}

enum class PairStatus(val wireValue: String) {
    PENDING("pending"),
    APPROVED("approved"),
    REJECTED("rejected"),
    EXPIRED("expired"),
    ;

    companion object {
        fun fromWire(value: String): PairStatus? = entries.firstOrNull { it.wireValue == value }
    }
}

data class AnnounceMessage(
    val version: Int,
    val hostId: String,
    val name: String,
    val os: String,
    val port: Int,
    val fingerprint: String,
)

data class PairRequest(
    val deviceId: String,
    val deviceName: String,
    val clientNonce: String,
)

data class PairResponse(
    val requestId: String,
    val serverNonce: String,
)

data class PairStatusResponse(
    val status: PairStatus,
    val hostId: String = "",
    val hostName: String = "",
    val os: String = "",
    val token: String = "",
)

data class ActionExecResponse(
    val ok: Boolean,
    val mode: String = "",
    val error: String = "",
)

data class HostInfo(
    val id: String,
    val name: String,
    val os: String,
)

data class LayoutAction(
    val id: String,
    val label: String,
    val icon: String = "",
    val color: String = "",
)

data class Widget(
    val id: String,
    val kind: WidgetKind,
    val label: String,
    val value: String = "",
    val unit: String = "",
    val sub: String = "",
    val progress: Float? = null,
    val level: MetricLevel = MetricLevel.OK,
    val aLabel: String = "",
    val aValue: String = "",
    val bLabel: String = "",
    val bValue: String = "",
    val body: String = "",
    val items: List<LayoutAction> = emptyList(),
)

sealed interface ServerMessage {
    data class Layout(
        val rev: Long,
        val host: HostInfo,
        val actions: List<LayoutAction>,
    ) : ServerMessage

    data class Frame(
        val rev: Long,
        val ts: Long,
        val widgets: List<Widget>,
    ) : ServerMessage

    data class Pong(
        val ts: Long,
    ) : ServerMessage

    data class Unknown(
        val type: String,
    ) : ServerMessage
}
