package dev.ondee.panel.protocol

object ProtocolConstants {
    const val VERSION = 1
    const val DEFAULT_TLS_PORT = 9091
    const val DEFAULT_DISCOVERY_PORT = 9092
    const val PAIR_SESSION_TTL_SEC = 120
}

enum class PageState(val wireValue: String) {
    CANVAS("canvas"),
    HOME("home"),
    METRICS("metrics"),
    LAUNCHER("launcher"),
    CLOCK("clock"),
    ASLEEP("asleep"),
}

enum class WidgetKind(val wireValue: String) {
    METRIC("metric"),
    RING("ring"),
    SPARKLINE("sparkline"),
    STAT_PAIR("stat_pair"),
    STATS_QUAD("stats_quad"),
    HOST("host"),
    VOLUME("volume"),
    CLOCK("clock"),
    STORAGE_RAM("storage_ram"),
    WEATHER("weather"),
    ACTION_GRID("action_grid"),
    ACTION_TILE("action_tile"),
    MEDIA("media"),
    POMODORO("pomodoro"),
    NOTE("note"),
    PHOTO("photo"),
    NOTIFICATION_CENTER("notification_center"),
    TEXT("text"),
    EMPTY("empty");

    companion object {
        fun fromWire(value: String): WidgetKind? = entries.firstOrNull { it.wireValue == value }
    }
}

enum class MonitorTemplate(val wireValue: String) {
    CANVAS("canvas"),
    BENTO_4X2("bento_4x2"),
    GRID_2X2("grid_2x2"),
    GRID_3X2("grid_3x2"),
    HERO_LEFT_2("hero_left_2"),
    HERO_LEFT_3("hero_left_3"),
    WIDE_2X1("wide_2x1");

    companion object {
        fun fromWire(value: String?): MonitorTemplate =
            entries.firstOrNull { it.wireValue == value } ?: GRID_2X2
    }
}

enum class MetricLevel(val wireValue: String) {
    OK("ok"),
    WARN("warn"),
    CRIT("crit");

    companion object {
        fun fromWire(value: String?): MetricLevel =
            entries.firstOrNull { it.wireValue == value } ?: OK
    }
}

enum class PairStatus(val wireValue: String) {
    PENDING("pending"),
    APPROVED("approved"),
    REJECTED("rejected"),
    EXPIRED("expired");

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

data class VolumeControlResponse(
    val ok: Boolean,
    val volume: Int = 0,
    val muted: Boolean = false,
    val available: Boolean = false,
    val error: String = "",
)

data class StatTile(
    val label: String,
    val value: String,
    val sub: String = "",
    val progress: Float? = null,
    val level: MetricLevel = MetricLevel.OK,
    val color: String = "",
)

data class KVItem(
    val key: String,
    val value: String,
    val color: String = "",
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

data class LauncherGrid(
    val cols: Int,
    val rows: Int,
)

data class CapacityBar(
    val label: String,
    val tag: String = "",
    val value: String,
    val progress: Float,
    val level: MetricLevel = MetricLevel.OK,
    val color: String = "",
    val group: String = "mem",
)

data class WeatherHour(
    val time: String,
    val temp: Double,
    val icon: String = "cloud",
    val pop: Int = 0,
)

data class WeatherDay(
    val date: String,
    val hi: Double,
    val lo: Double,
    val icon: String = "cloud",
    val pop: Int = 0,
)

data class WeatherInfo(
    val temp: Double,
    val unit: String = "c",
    val code: Int = 0,
    val icon: String = "cloud",
    val condition: String = "",
    val hi: Double = temp,
    val lo: Double = temp,
    val feelsLike: Double = temp,
    val city: String = "",
    val fetchedAt: Long = 0L,
    val humidity: Int = 0,
    val windSpeed: Double = 0.0,
    val uvIndex: Double = 0.0,
    val sunrise: String = "",
    val sunset: String = "",
    val aqi: Int = 0,
    val aqiLabel: String = "",
    val pm25: Double = 0.0,
    val pm10: Double = 0.0,
    val hourly: List<WeatherHour> = emptyList(),
    val daily: List<WeatherDay> = emptyList(),
)

data class LyricLine(
    val timeMs: Long,
    val text: String,
)

data class LyricsPayload(
    val hash: String,
    val title: String = "",
    val artist: String = "",
    val synced: Boolean = false,
    val lines: List<LyricLine> = emptyList(),
)

data class MediaInfo(
    val playing: Boolean = false,
    val positionMs: Long = 0L,
    val durationMs: Long = 0L,
    val updatedAtMs: Long = 0L,
    val art: String = "",
    val canControl: Boolean = true,
    val showLyrics: Boolean = false,
    val lyricsHash: String = "",
)

data class PomodoroInfo(
    val focusMin: Int = 25,
    val breakMin: Int = 5,
)

data class PhotoItem(
    val hash: String,
    val w: Int = 0,
    val h: Int = 0,
)

data class PhotoInfo(
    val items: List<PhotoItem> = emptyList(),
    val intervalSec: Int = 15,
    val fit: String = "cover",
    val shuffle: Boolean = false,
    val error: String = "",
)

data class NotificationItem(
    val id: String,
    val title: String,
    val body: String = "",
    val source: String = "",
    val level: String = "info",
    val ts: Long = 0L,
    val read: Boolean = false,
)

data class NightSchedule(
    val enabled: Boolean = false,
    val start: String = "23:00",
    val end: String = "07:00",
    val mode: String = "dim",
    val brightness: Int = 5,
    val theme: String = "",
)

data class StandbySettings(
    val style: String = "minimal",
    val night: NightSchedule = NightSchedule(),
)

data class Widget(
    val id: String,
    val kind: WidgetKind,
    val x: Int = 0,
    val y: Int = 0,
    val w: Int = 1,
    val h: Int = 1,
    val label: String = "",
    val meta: String = "",
    val badge: String = "",
    val value: String = "",
    val unit: String = "",
    val sub: String = "",
    val progress: Float? = null,
    val level: MetricLevel = MetricLevel.OK,
    val color: String = "",
    val colorB: String = "",
    val borderless: Boolean = false,
    val aLabel: String = "",
    val aValue: String = "",
    val bLabel: String = "",
    val bValue: String = "",
    val body: String = "",
    val align: String = "",
    val fontSize: String = "",
    val items: List<LayoutAction> = emptyList(),
    val density: String = "",
    val gridCols: Int = 0,
    val gridRows: Int = 0,
    val stats: List<StatTile> = emptyList(),
    val kvItems: List<KVItem> = emptyList(),
    val bars: List<CapacityBar> = emptyList(),
    val weather: WeatherInfo? = null,
    val weatherMode: String = "",
    val media: MediaInfo? = null,
    val pomodoro: PomodoroInfo? = null,
    val photo: PhotoInfo? = null,
    val notifications: List<NotificationItem> = emptyList(),
    val unreadCount: Int = 0,
    val series: List<Int> = emptyList(),
    val seriesB: List<Int> = emptyList(),
    val showSeconds: Boolean = false,
    val showHostBar: Boolean = false,
    val muted: Boolean = false,
    val available: Boolean = true,
)

data class MonitorPageData(
    val id: String,
    val title: String = "",
    val template: MonitorTemplate = MonitorTemplate.GRID_2X2,
    val cols: Int = 0,
    val rows: Int = 0,
    val widgets: List<Widget> = emptyList(),
)

data class BatteryInfo(
    val pct: Int,
    val charging: Boolean = false,
)

sealed interface ServerMessage {
    data class Layout(
        val rev: Long,
        val host: HostInfo,
        val actions: List<LayoutAction>,
        val theme: String = "",
        val launcherGrid: LauncherGrid? = null,
        val standby: StandbySettings? = null,
    ) : ServerMessage

    data class Frame(
        val rev: Long,
        val ts: Long,
        val widgets: List<Widget>,
        val pages: List<MonitorPageData> = emptyList(),
        val unreadNotifications: Int = 0,
        val hostBattery: BatteryInfo? = null,
    ) : ServerMessage

    data class Weather(val weather: WeatherInfo?) : ServerMessage

    data class Pong(val ts: Long) : ServerMessage

    data class Unknown(val type: String) : ServerMessage
}
