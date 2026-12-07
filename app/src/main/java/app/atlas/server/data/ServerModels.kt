package app.atlas.server.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.security.SecureRandom
import java.util.Locale

const val DEFAULT_PORT = 8085
const val MIN_PORT = 1024
const val MAX_PORT = 65535

private val USERNAME_REGEX = Regex("[A-Za-z0-9._-]{1,64}")
private const val PASSWORD_ALPHABET = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789-_"

fun isValidPort(port: Int): Boolean = port in MIN_PORT..MAX_PORT

fun parsePort(raw: String): Int? = raw.trim().toIntOrNull()?.takeIf(::isValidPort)

fun isValidLanCredentials(username: String, password: String): Boolean =
    username.trim().matches(USERNAME_REGEX) &&
        password.length in 8..128 &&
        password.none { it.isISOControl() }

fun generateSecurePassword(length: Int = 16): String {
    val safeLen = length.coerceIn(12, 64)
    val rng = SecureRandom()
    val chars = CharArray(safeLen) {
        PASSWORD_ALPHABET[rng.nextInt(PASSWORD_ALPHABET.length)]
    }
    return String(chars)
}

fun formatUptime(totalSeconds: Long): String {
    val safe = totalSeconds.coerceAtLeast(0L)
    val days = safe / 86_400L
    val hours = (safe % 86_400L) / 3_600L
    val minutes = (safe % 3_600L) / 60L
    val seconds = safe % 60L
    return if (days > 0L) {
        String.format(Locale.US, "%dd %02d:%02d:%02d", days, hours, minutes, seconds)
    } else {
        String.format(Locale.US, "%02d:%02d:%02d", hours, minutes, seconds)
    }
}

data class ServerSettings(
    val bindLan: Boolean = true,
    val port: Int = DEFAULT_PORT,
    val authEnabled: Boolean = false,
    val lanUsername: String = "",
    val lanPassword: String = "",
    val autoStartOnLaunch: Boolean = true,
    val startOnBoot: Boolean = false,
    val keepAwake: Boolean = true,
    val themeMode: String = "dark",
    val colorPalette: String = "coral"
) {
    val bindHost: String
        get() = if (bindLan) "0.0.0.0" else "127.0.0.1"

    val hasValidCredentials: Boolean
        get() = isValidLanCredentials(lanUsername, lanPassword)

    val effectiveAuthActive: Boolean
        get() = bindLan && authEnabled && hasValidCredentials

    val effectiveUsername: String
        get() = if (effectiveAuthActive) lanUsername.trim() else ""

    val effectivePassword: String
        get() = if (effectiveAuthActive) lanPassword else ""
}

enum class ServerPhase {
    STOPPED,
    STARTING,
    RUNNING,
    STOPPING,
    ERROR
}

data class ServerStatus(
    val phase: ServerPhase = ServerPhase.STOPPED,
    val host: String = "0.0.0.0",
    val port: Int = DEFAULT_PORT,
    val baseUrl: String = "",
    val lanUrl: String = "",
    val authActive: Boolean = false,
    val keepAwakeActive: Boolean = false,
    val error: String? = null
) {
    val isRunning: Boolean
        get() = phase == ServerPhase.RUNNING

    val isBusy: Boolean
        get() = phase == ServerPhase.STARTING || phase == ServerPhase.STOPPING

    val isLanBound: Boolean
        get() = host == "0.0.0.0"
}

@Serializable
data class ServerHealth(
    val status: String = "",
    @SerialName("provider_count") val providerCount: Int = 0,
    @SerialName("library_count") val libraryCount: Int = 0,
    @SerialName("live_channels_count") val liveChannelsCount: Int = 0,
    @SerialName("webdav_url") val webdavUrl: String = "",
    @SerialName("playlist_url") val playlistUrl: String = "",
    @SerialName("live_playlist_url") val livePlaylistUrl: String = "",
    @SerialName("epg_url") val epgUrl: String = "",
    @SerialName("web_ui_url") val webUiUrl: String = "",
    val lan: LanInfo? = null,
    val providers: List<ProviderSummary> = emptyList()
)

@Serializable
data class LanInfo(
    @SerialName("primary_ip") val primaryIp: String = "",
    @SerialName("primary_url") val primaryUrl: String = "",
    @SerialName("all_ips") val allIps: List<String> = emptyList()
)

@Serializable
data class ProviderSummary(
    val id: String = "",
    val name: String = "",
    val dav: String = ""
)

enum class NetworkKind {
    WIFI,
    ETHERNET,
    TAILSCALE,
    VPN,
    OTHER,
    LOCALHOST
}

data class NetworkAddress(
    val ip: String,
    val port: Int,
    val kind: NetworkKind,
    val interfaceName: String = ""
) {
    val url: String
        get() = "http://$ip:$port"
}
