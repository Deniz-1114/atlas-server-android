package app.atlas.server.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.net.URI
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

fun isValidHttpUrl(raw: String): Boolean {
    val trimmed = raw.trim()
    if (trimmed.isEmpty() || trimmed.any { it.isWhitespace() }) return false
    return runCatching {
        val uri = URI(trimmed)
        val scheme = uri.scheme?.lowercase(Locale.US)
        (scheme == "http" || scheme == "https") && !uri.host.isNullOrBlank()
    }.getOrDefault(false)
}

fun deriveSourceNameFromUrl(raw: String): String = runCatching {
    val uri = URI(raw.trim())
    val segment = uri.path.orEmpty().trimEnd('/').substringAfterLast('/')
    when {
        segment.isNotBlank() -> segment.removeSuffix(".m3u8").removeSuffix(".m3u").ifBlank { segment }
        !uri.host.isNullOrBlank() -> uri.host
        else -> "Custom M3U"
    }
}.getOrDefault("Custom M3U")

data class BuiltinPlaylistPreset(
    val id: String,
    val title: String,
    val subtitle: String,
    val defaultEnabled: Boolean
)

val BUILTIN_PLAYLIST_PRESETS = listOf(
    BuiltinPlaylistPreset(
        id = "iptv_org_tr",
        title = "iptv-org · Turkey",
        subtitle = "streams/tr.m3u — public Turkish FTA streams & mirrors",
        defaultEnabled = true
    ),
    BuiltinPlaylistPreset(
        id = "freetv_tr",
        title = "Free-TV · Turkey",
        subtitle = "playlist_turkey.m3u8 — official TRT broadcaster feeds",
        defaultEnabled = true
    ),
    BuiltinPlaylistPreset(
        id = "freetv_az",
        title = "Free-TV · Azerbaijan",
        subtitle = "playlist_azerbaijan.m3u8 — CBC Sport, AZTV, İctimai TV",
        defaultEnabled = true
    ),
    BuiltinPlaylistPreset(
        id = "iptv_org_az",
        title = "iptv-org · Azerbaijan",
        subtitle = "streams/az.m3u — extra Azerbaijani FTA streams",
        defaultEnabled = false
    ),
    BuiltinPlaylistPreset(
        id = "iptv_org_cy",
        title = "iptv-org · Cyprus",
        subtitle = "streams/cy.m3u — BRT & Cypriot FTA streams",
        defaultEnabled = false
    ),
    BuiltinPlaylistPreset(
        id = "freetv_bg",
        title = "Free-TV · Bulgaria",
        subtitle = "playlist_bulgaria.m3u8 — BNT 1–4, City TV, Euronews BG, TV1",
        defaultEnabled = false
    )
)

val DEFAULT_ENABLED_BUILTINS: List<String> =
    BUILTIN_PLAYLIST_PRESETS.filter { it.defaultEnabled }.map { it.id }

val AtlasJson = Json {
    ignoreUnknownKeys = true
    isLenient = true
    coerceInputValues = true
    encodeDefaults = true
}

private val AtlasPrettyJson = Json {
    ignoreUnknownKeys = true
    isLenient = true
    coerceInputValues = true
    encodeDefaults = true
    prettyPrint = true
}

fun attachAndroidSettingsToBackup(goBundleJson: String, androidSettings: AndroidBackupSettings): String {
    val root = AtlasJson.parseToJsonElement(goBundleJson).jsonObject
    val settingsElem = AtlasJson.encodeToJsonElement(AndroidBackupSettings.serializer(), androidSettings)
    val merged = JsonObject(root + ("android_settings" to settingsElem))
    return AtlasPrettyJson.encodeToString(JsonObject.serializer(), merged)
}

fun extractAndroidSettingsFromBackup(bundleJson: String): AndroidBackupSettings? = runCatching {
    val root = AtlasJson.parseToJsonElement(bundleJson).jsonObject
    val elem = root["android_settings"] ?: return@runCatching null
    if (elem !is JsonObject) return@runCatching null
    AtlasJson.decodeFromJsonElement(AndroidBackupSettings.serializer(), elem)
}.getOrNull()

@Serializable
data class CustomM3USource(
    val id: String,
    val name: String,
    val kind: String = "url", // "url" or "file"
    val url: String = "",
    @SerialName("file_name") val fileName: String = "",
    val enabled: Boolean = true
)

val VALID_EPG_REGIONS: Set<String> = setOf("az", "bg", "cy")
val AUTO_REFRESH_OPTIONS: List<Int> = listOf(0, 6, 12, 24)

fun normalizeAutoRefreshHours(hours: Int): Int = when {
    hours <= 0 -> 0
    hours <= 6 -> 6
    hours <= 12 -> 12
    else -> 24
}

@Serializable
data class ExtraSourcesConfig(
    @SerialName("include_new_channels") val includeNewChannels: Boolean = true,
    @SerialName("enabled_builtins") val enabledBuiltins: List<String> = DEFAULT_ENABLED_BUILTINS,
    @SerialName("custom_sources") val customSources: List<CustomM3USource> = emptyList(),
    @SerialName("enabled_epg_regions") val enabledEpgRegions: List<String> = emptyList(),
    @SerialName("custom_epg_urls") val customEpgUrls: List<String> = emptyList(),
    @SerialName("auto_refresh_hours") val autoRefreshHours: Int = 12,
    @SerialName("auto_health_check") val autoHealthCheck: Boolean = false
)

@Serializable
data class EPGStatus(
    @SerialName("channels_matched") val channelsMatched: Int = 0,
    @SerialName("total_programmes") val totalProgrammes: Int = 0,
    @SerialName("active_regions") val activeRegions: List<String> = listOf("tr"),
    @SerialName("custom_urls") val customUrls: List<String> = emptyList(),
    @SerialName("last_updated") val lastUpdated: Long = 0L,
    val refreshing: Boolean = false
)

@Serializable
data class SchedulerStatus(
    val enabled: Boolean = false,
    @SerialName("interval_hours") val intervalHours: Int = 0,
    @SerialName("auto_health_check") val autoHealthCheck: Boolean = false,
    val running: Boolean = false,
    @SerialName("last_run_at") val lastRunAt: Long = 0L,
    @SerialName("next_run_at") val nextRunAt: Long = 0L,
    @SerialName("last_error") val lastError: String = ""
)

@Serializable
data class ChannelPrefsSummary(
    @SerialName("total_overrides") val totalOverrides: Int = 0,
    @SerialName("hidden_count") val hiddenCount: Int = 0,
    @SerialName("favorite_count") val favoriteCount: Int = 0,
    @SerialName("renamed_count") val renamedCount: Int = 0,
    @SerialName("regrouped_count") val regroupedCount: Int = 0
)

@Serializable
data class AndroidBackupSettings(
    @SerialName("bind_lan") val bindLan: Boolean = true,
    val port: Int = DEFAULT_PORT,
    @SerialName("auth_enabled") val authEnabled: Boolean = false,
    @SerialName("lan_username") val lanUsername: String = "",
    @SerialName("lan_password") val lanPassword: String = "",
    @SerialName("auto_start_on_launch") val autoStartOnLaunch: Boolean = true,
    @SerialName("start_on_boot") val startOnBoot: Boolean = false,
    @SerialName("keep_awake") val keepAwake: Boolean = true,
    @SerialName("theme_mode") val themeMode: String = "dark",
    @SerialName("color_palette") val colorPalette: String = "coral",
    @SerialName("credentials_included") val credentialsIncluded: Boolean = false,
    @SerialName("lan_ip_allowlist") val lanIpAllowlist: String = "",
    @SerialName("auth_rate_limit_enabled") val authRateLimitEnabled: Boolean = true
)

@Serializable
data class BackupRestoreSummary(
    @SerialName("builtins_enabled") val builtinsEnabled: Int = 0,
    @SerialName("custom_sources") val customSources: Int = 0,
    @SerialName("m3u_files_restored") val m3uFilesRestored: Int = 0,
    @SerialName("channel_prefs_count") val channelPrefsCount: Int = 0,
    @SerialName("custom_epg_urls") val customEpgUrls: Int = 0,
    @SerialName("library_restored") val libraryRestored: Boolean = false,
    @SerialName("watchlist_restored") val watchlistRestored: Boolean = false,
    @SerialName("has_android_settings") val hasAndroidSettings: Boolean = false,
    @SerialName("auto_refresh_hours") val autoRefreshHours: Int = 0
)

@Serializable
data class SourceMergeResult(
    val id: String = "",
    val name: String = "",
    val kind: String = "",
    val enabled: Boolean = false,
    @SerialName("backups_added") val backupsAdded: Int = 0,
    @SerialName("channels_added") val channelsAdded: Int = 0,
    @SerialName("total_entries") val totalEntries: Int = 0,
    @SerialName("from_cache") val fromCache: Boolean = false,
    val error: String = "",
    @SerialName("updated_at") val updatedAt: Long = 0L
)

@Serializable
data class CatalogStats(
    @SerialName("base_channels") val baseChannels: Int = 0,
    @SerialName("extra_channels") val extraChannels: Int = 0,
    @SerialName("extra_backups") val extraBackups: Int = 0,
    @SerialName("total_channels") val totalChannels: Int = 0,
    @SerialName("active_sources") val activeSources: Int = 0,
    @SerialName("include_new_channels") val includeNewChannels: Boolean = true,
    val sources: List<SourceMergeResult> = emptyList()
)

@Serializable
data class StreamHealthSummary(
    val running: Boolean = false,
    val checked: Int = 0,
    val total: Int = 0,
    @SerialName("ok_count") val okCount: Int = 0,
    @SerialName("geo_count") val geoCount: Int = 0,
    @SerialName("dead_count") val deadCount: Int = 0,
    @SerialName("unknown_count") val unknownCount: Int = 0,
    @SerialName("started_at") val startedAt: Long = 0L,
    @SerialName("finished_at") val finishedAt: Long = 0L
) {
    val hasResults: Boolean
        get() = okCount > 0 || geoCount > 0 || deadCount > 0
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
    val colorPalette: String = "coral",
    val includeNewExtraChannels: Boolean = true,
    val enabledBuiltinPlaylists: List<String> = DEFAULT_ENABLED_BUILTINS,
    val customM3USources: List<CustomM3USource> = emptyList(),
    val enabledEpgRegions: List<String> = emptyList(),
    val customEpgUrls: List<String> = emptyList(),
    val autoRefreshHours: Int = 12,
    val autoHealthCheck: Boolean = false,
    val lanIpAllowlist: String = "",
    val authRateLimitEnabled: Boolean = true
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

    fun toExtraSourcesConfig(): ExtraSourcesConfig = ExtraSourcesConfig(
        includeNewChannels = includeNewExtraChannels,
        enabledBuiltins = enabledBuiltinPlaylists,
        customSources = customM3USources,
        enabledEpgRegions = enabledEpgRegions,
        customEpgUrls = customEpgUrls,
        autoRefreshHours = normalizeAutoRefreshHours(autoRefreshHours),
        autoHealthCheck = autoHealthCheck
    )

    fun toBackupSettings(includeCredentials: Boolean): AndroidBackupSettings = AndroidBackupSettings(
        bindLan = bindLan,
        port = port,
        authEnabled = if (includeCredentials) authEnabled else false,
        lanUsername = if (includeCredentials) lanUsername else "",
        lanPassword = if (includeCredentials) lanPassword else "",
        autoStartOnLaunch = autoStartOnLaunch,
        startOnBoot = startOnBoot,
        keepAwake = keepAwake,
        themeMode = themeMode,
        colorPalette = colorPalette,
        credentialsIncluded = includeCredentials,
        lanIpAllowlist = lanIpAllowlist,
        authRateLimitEnabled = authRateLimitEnabled
    )
}

enum class LogFilterCategory {
    ALL,
    ERROR,
    LIVE,
    AUTH,
    SCHED
}

fun filterServerLogLines(
    logsText: String,
    query: String,
    category: LogFilterCategory
): List<String> {
    if (logsText.isBlank()) return emptyList()
    val needle = query.trim().lowercase(Locale.ROOT)
    return logsText.split('\n').filter { line ->
        if (line.isEmpty()) return@filter false
        val catMatch = when (category) {
            LogFilterCategory.ALL -> true
            LogFilterCategory.ERROR ->
                line.contains("[ERR]", ignoreCase = true) ||
                    line.contains("[FATAL]", ignoreCase = true) ||
                    line.contains("[WARN]", ignoreCase = true) ||
                    line.contains("error:", ignoreCase = true)
            LogFilterCategory.LIVE ->
                line.contains("[LIVE]", ignoreCase = true) ||
                    line.contains("[EPG]", ignoreCase = true) ||
                    line.contains("[EXTRA]", ignoreCase = true) ||
                    line.contains("[HEALTH]", ignoreCase = true)
            LogFilterCategory.AUTH ->
                line.contains("[AUTH]", ignoreCase = true)
            LogFilterCategory.SCHED ->
                line.contains("[SCHED]", ignoreCase = true) ||
                    line.contains("[SERVICE]", ignoreCase = true)
        }
        catMatch && (needle.isEmpty() || line.lowercase(Locale.ROOT).contains(needle))
    }
}

private val IPV4_LITERAL_REGEX = Regex("^(\\d{1,3})\\.(\\d{1,3})\\.(\\d{1,3})\\.(\\d{1,3})$")

/**
 * Validates comma/semicolon/whitespace-separated IPv4/IPv6 addresses or CIDR ranges.
 * Returns null if valid (or blank), otherwise returns the first invalid token.
 */
fun validateIpAllowlist(raw: String): String? {
    val tokens = raw.split(',', ';', '\n', '\r', '\t', ' ')
        .map { it.trim() }
        .filter { it.isNotEmpty() }
    for (tok in tokens) {
        val slash = tok.indexOf('/')
        val hostPart = (if (slash >= 0) tok.substring(0, slash) else tok).trim('[', ']')
        val prefixPart = if (slash >= 0) tok.substring(slash + 1) else null
        if (hostPart.isEmpty()) return tok

        val v4Match = IPV4_LITERAL_REGEX.matchEntire(hostPart)
        if (v4Match != null) {
            val validOctets = (1..4).all { idx ->
                val n = v4Match.groupValues[idx].toIntOrNull()
                n != null && n in 0..255
            }
            if (!validOctets) return tok
            if (prefixPart != null) {
                val p = prefixPart.toIntOrNull()
                if (p == null || p !in 0..32) return tok
            }
            continue
        }

        // Only accept numeric IPv6 literals (must contain ':') so hostnames never trigger DNS lookup.
        if (!hostPart.contains(':')) return tok
        val addr = runCatching { InetAddress.getByName(hostPart) }.getOrNull() ?: return tok
        val maxPrefix = when (addr) {
            is Inet4Address -> 32
            is Inet6Address -> 128
            else -> return tok
        }
        if (prefixPart != null) {
            val p = prefixPart.toIntOrNull()
            if (p == null || p !in 0..maxPrefix) return tok
        }
    }
    return null
}

fun toggleAllowlistPreset(currentRaw: String, cidr: String): String {
    val tokens = currentRaw.split(',', ';', '\n', '\r', '\t', ' ')
        .map { it.trim() }
        .filter { it.isNotEmpty() }
        .toMutableList()
    if (tokens.any { it.equals(cidr, ignoreCase = true) }) {
        tokens.removeAll { it.equals(cidr, ignoreCase = true) }
    } else {
        tokens.add(cidr)
    }
    return tokens.joinToString(", ")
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
    val networkRevision: Long = 0L,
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
    @SerialName("extra_backups_count") val extraBackupsCount: Int = 0,
    @SerialName("extra_channels_count") val extraChannelsCount: Int = 0,
    @SerialName("active_extra_sources_count") val activeExtraSourcesCount: Int = 0,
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
