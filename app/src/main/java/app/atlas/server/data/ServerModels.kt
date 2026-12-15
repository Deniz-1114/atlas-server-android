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

fun isValidAdminToken(token: String): Boolean {
    val t = token.trim()
    return t.length in 12..128 && t.none { it.isISOControl() || it.isWhitespace() }
}

fun sanitizeMdnsServiceName(raw: String): String {
    val cleaned = raw.trim()
        .map { ch -> if (ch.code in 32..126 && ch != '.') ch else ' ' }
        .joinToString("")
        .replace(Regex("\\s+"), " ")
        .trim()
        .take(63)
    return cleaned.ifBlank { "Atlas Server" }
}

fun formatFileSize(bytes: Long): String {
    val safe = bytes.coerceAtLeast(0L)
    return when {
        safe < 1024L -> "$safe B"
        safe < 1024L * 1024L -> String.format(Locale.US, "%.1f KB", safe / 1024.0)
        safe < 1024L * 1024L * 1024L -> String.format(Locale.US, "%.1f MB", safe / (1024.0 * 1024.0))
        else -> String.format(Locale.US, "%.2f GB", safe / (1024.0 * 1024.0 * 1024.0))
    }
}

val SUPPORTED_MEDIA_EXTENSIONS: Set<String> = setOf(
    "mp3", "flac", "m4a", "aac", "ogg", "opus", "wav", "weba",
    "mp4", "m4v", "mkv", "webm", "mov", "avi", "ts"
)

fun isSupportedMediaFilename(filename: String): Boolean {
    val ext = filename.trim().substringAfterLast('.', "").lowercase(Locale.ROOT)
    return ext in SUPPORTED_MEDIA_EXTENSIONS
}

fun sanitizeLocalMediaFilename(raw: String): String {
    val base = raw.replace('\\', '/').substringAfterLast('/').trim()
    val safe = base.map { ch ->
        if (ch.code < 32 || ch.code == 127 || ch in "/\\:*?\"<>|") '_' else ch
    }.joinToString("").trim()
    return safe.replace("..", "_")
}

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
        id = "bgtv_seirsanduk",
        title = "BG Live TV · Seirsanduk",
        subtitle = "Seir Sanduk (.us) — ~65 BG channels, signed HLS links renewed on demand",
        defaultEnabled = true
    )
)

val DEFAULT_ENABLED_BUILTINS: List<String> =
    BUILTIN_PLAYLIST_PRESETS.filter { it.defaultEnabled }.map { it.id }

val VALID_BUILTIN_PLAYLIST_IDS: Set<String> =
    BUILTIN_PLAYLIST_PRESETS.mapTo(mutableSetOf()) { it.id }

// Presets that exist only in the embedded Go engine. Kept so an id that is not
// renderable by this app version is still forwarded to the server instead of being
// silently dropped from the config.
val SERVER_ONLY_BUILTIN_IDS: Set<String> = emptySet()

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
    @SerialName("regrouped_count") val regroupedCount: Int = 0,
    @SerialName("pinned_count") val pinnedCount: Int = 0
)

/**
 * Per-channel overrides, mirroring live.ChannelPref in the engine. Only the
 * fields the app edits are modelled; the rest round-trip untouched.
 */
@Serializable
data class ChannelPref(
    val hidden: Boolean = false,
    val favorite: Boolean = false,
    @SerialName("custom_name") val customName: String = "",
    @SerialName("custom_group") val customGroup: String = "",
    @SerialName("preferred_source") val preferredSource: String = ""
)

/** One of a channel's stream URLs, as offered in the per-channel source picker. */
@Serializable
data class ChannelSourceChoice(
    val label: String = "",
    val url: String = "",
    val pinned: Boolean = false
)

@Serializable
data class ChannelSources(
    val id: String = "",
    val name: String = "",
    val group: String = "",
    val preferred: String = "",
    val sources: List<ChannelSourceChoice> = emptyList(),
    @SerialName("alternatives") val alternatives: Boolean = false
)

/** One row of the channel search behind the source picker. */
@Serializable
data class ChannelPickerEntry(
    val id: String = "",
    val name: String = "",
    val group: String = "",
    val logo: String = "",
    val lang: String = "",
    val favorite: Boolean = false,
    val pinned: Boolean = false,
    val sources: Int = 0
)

@Serializable
data class ChannelPickerPage(
    val query: String = "",
    val total: Int = 0,
    val returned: Int = 0,
    val channels: List<ChannelPickerEntry> = emptyList()
)

/**
 * A player the server has seen recently. [client] is the friendly name derived
 * from the User-Agent ("TiviMate", "VLC", …), [active] means it asked for
 * something in the last 90 seconds.
 */
@Serializable
data class ClientSession(
    val id: String = "",
    val ip: String = "",
    @SerialName("user_agent") val userAgent: String = "",
    val client: String = "",
    val platform: String = "",
    val active: Boolean = false,
    @SerialName("first_seen") val firstSeen: Long = 0L,
    @SerialName("last_seen") val lastSeen: Long = 0L,
    @SerialName("request_count") val requestCount: Long = 0L,
    @SerialName("channel_id") val channelId: String = "",
    @SerialName("channel_name") val channelName: String = "",
    @SerialName("last_path") val lastPath: String = "",
    @SerialName("bytes_streamed") val bytesStreamed: Long = 0L
)

@Serializable
data class ClientsSnapshot(
    @SerialName("active_count") val activeCount: Int = 0,
    @SerialName("total_count") val totalCount: Int = 0,
    val clients: List<ClientSession> = emptyList(),
    @SerialName("updated_at") val updatedAt: Long = 0L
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
    @SerialName("auth_rate_limit_enabled") val authRateLimitEnabled: Boolean = true,
    @SerialName("admin_token_enabled") val adminTokenEnabled: Boolean = false,
    @SerialName("admin_token") val adminToken: String = "",
    @SerialName("mdns_enabled") val mdnsEnabled: Boolean = true,
    @SerialName("mdns_service_name") val mdnsServiceName: String = "Atlas Server",
    @SerialName("tls_enabled") val tlsEnabled: Boolean = false,
    @SerialName("thermal_guard_enabled") val thermalGuardEnabled: Boolean = false,
    @SerialName("max_battery_temp_c") val maxBatteryTempC: Int = 45,
    @SerialName("low_battery_guard_enabled") val lowBatteryGuardEnabled: Boolean = false,
    @SerialName("min_battery_percent") val minBatteryPercent: Int = 15,
    @SerialName("extra_media_dir") val extraMediaDir: String = "",
    @SerialName("radio_country") val radioCountry: String = "TR"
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
    @SerialName("radio_stations_restored") val radioStationsRestored: Boolean = false,
    @SerialName("has_android_settings") val hasAndroidSettings: Boolean = false,
    @SerialName("auto_refresh_hours") val autoRefreshHours: Int = 0
)

@Serializable
data class TlsCertInfo(
    val exists: Boolean = false,
    val custom: Boolean = false,
    val subject: String = "",
    @SerialName("fingerprint_sha256") val fingerprintSha256: String = "",
    @SerialName("not_before") val notBefore: Long = 0L,
    @SerialName("not_after") val notAfter: Long = 0L,
    val expired: Boolean = false,
    val sans: List<String> = emptyList(),
    @SerialName("cert_path") val certPath: String = ""
)

@Serializable
data class LocalMediaItem(
    val id: String = "",
    val name: String = "",
    val kind: String = "audio",
    @SerialName("size_bytes") val sizeBytes: Long = 0L,
    val mime: String = "",
    @SerialName("mod_time") val modTime: Long = 0L,
    val folder: String = "Local",
    val deletable: Boolean = true,
    val url: String = ""
)

@Serializable
data class RadioStationItem(
    val id: String = "",
    val name: String = "",
    val genre: String = "",
    val country: String = "",
    val url: String = "",
    val logo: String = "",
    val builtin: Boolean = false,
    val enabled: Boolean = true,
    @SerialName("stationuuid") val stationUuid: String = "",
    val homepage: String = "",
    val codec: String = "",
    val bitrate: Int = 0,
    val votes: Int = 0
) {
    /** Short secondary line: codec · bitrate · votes, blanks omitted. */
    val subtitle: String
        get() = listOfNotNull(
            codec.takeIf { it.isNotBlank() },
            if (bitrate > 0) "$bitrate kbps" else null,
            if (votes > 0) "$votes votes" else null
        ).joinToString(" · ")
}

enum class ThermalLevel(val severity: Int) {
    NORMAL(0),
    LIGHT(1),
    MODERATE(2),
    SEVERE(3),
    CRITICAL(4)
}

enum class GuardPauseReason {
    LOW_BATTERY,
    OVERHEAT
}

enum class GuardDecision {
    NONE,
    PAUSE_LOW_BATTERY,
    PAUSE_OVERHEAT,
    RESUME
}

data class CrashRecoveryStats(
    val totalStarts: Int = 0,
    val crashRecoveryCount: Int = 0,
    val lastStartAt: Long = 0L,
    val lastRecoveryAt: Long = 0L,
    val lastRecoveryReason: String = "",
    val lastGuardPauseAt: Long = 0L
)

data class DeviceHealthState(
    val hasBattery: Boolean = false,
    val batteryPercent: Int = -1,
    val isCharging: Boolean = false,
    val batteryTempC: Float = -1f,
    val thermalLevel: ThermalLevel = ThermalLevel.NORMAL,
    val guardPauseReason: GuardPauseReason? = null,
    val recovery: CrashRecoveryStats = CrashRecoveryStats()
)

val MIN_BATTERY_OPTIONS: List<Int> = listOf(10, 15, 20, 25, 30)
val MAX_TEMP_OPTIONS: List<Int> = listOf(40, 42, 45, 48, 50)

/**
 * Pure hysteresis evaluation for the optional thermal and low-battery guard.
 * Battery-less devices (e.g. Android TV boxes with hasBattery=false) never trigger low-battery pause.
 */
fun evaluateDeviceGuard(
    isRunning: Boolean,
    currentPauseReason: GuardPauseReason?,
    hasBattery: Boolean,
    batteryPercent: Int,
    isCharging: Boolean,
    batteryTempC: Float,
    thermalLevel: ThermalLevel,
    thermalGuardEnabled: Boolean,
    maxBatteryTempC: Int,
    lowBatteryGuardEnabled: Boolean,
    minBatteryPercent: Int
): GuardDecision {
    val safeMaxTemp = maxBatteryTempC.coerceIn(38, 55)
    val safeMinBatt = minBatteryPercent.coerceIn(5, 50)

    val overheatHit = thermalGuardEnabled && (
        thermalLevel.severity >= ThermalLevel.SEVERE.severity ||
            (batteryTempC > 0f && batteryTempC >= safeMaxTemp.toFloat())
        )
    val lowBatteryHit = lowBatteryGuardEnabled &&
        hasBattery &&
        !isCharging &&
        batteryPercent in 1..safeMinBatt

    if (currentPauseReason != null) {
        val thermalSafeToResume = !thermalGuardEnabled || (
            thermalLevel.severity <= ThermalLevel.MODERATE.severity &&
                (batteryTempC <= 0f || batteryTempC <= (safeMaxTemp - 4).toFloat())
            )
        val batterySafeToResume = !lowBatteryGuardEnabled ||
            !hasBattery ||
            isCharging ||
            batteryPercent >= (safeMinBatt + 5).coerceAtMost(95)

        return if (thermalSafeToResume && batterySafeToResume) {
            GuardDecision.RESUME
        } else {
            GuardDecision.NONE
        }
    }

    if (!isRunning) return GuardDecision.NONE
    if (overheatHit) return GuardDecision.PAUSE_OVERHEAT
    if (lowBatteryHit) return GuardDecision.PAUSE_LOW_BATTERY
    return GuardDecision.NONE
}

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
    val authRateLimitEnabled: Boolean = true,
    val adminTokenEnabled: Boolean = false,
    val adminToken: String = "",
    val mdnsEnabled: Boolean = true,
    val mdnsServiceName: String = "Atlas Server",
    val tlsEnabled: Boolean = false,
    val thermalGuardEnabled: Boolean = false,
    val maxBatteryTempC: Int = 45,
    val lowBatteryGuardEnabled: Boolean = false,
    val minBatteryPercent: Int = 15,
    val extraMediaDir: String = "",
    val radioCountry: String = "TR"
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

    val hasValidAdminToken: Boolean
        get() = isValidAdminToken(adminToken)

    val effectiveAdminTokenActive: Boolean
        get() = bindLan && adminTokenEnabled && hasValidAdminToken

    val effectiveAdminToken: String
        get() = if (effectiveAdminTokenActive) adminToken.trim() else ""

    fun toExtraSourcesConfig(): ExtraSourcesConfig = ExtraSourcesConfig(
        includeNewChannels = includeNewExtraChannels,
        // Only forward presets that exist somewhere: rendered by this app version or
        // known to the embedded engine. Unknown/stale ids are dropped so they cannot
        // leave an invisible, always-on source behind.
        enabledBuiltins = enabledBuiltinPlaylists
            .filter {
                it in VALID_BUILTIN_PLAYLIST_IDS ||
                    it in IPTV_COUNTRY_PRESET_IDS ||
                    it in SERVER_ONLY_BUILTIN_IDS
            }
            .distinct(),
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
        authRateLimitEnabled = authRateLimitEnabled,
        adminTokenEnabled = if (includeCredentials) adminTokenEnabled else false,
        adminToken = if (includeCredentials) adminToken else "",
        mdnsEnabled = mdnsEnabled,
        mdnsServiceName = sanitizeMdnsServiceName(mdnsServiceName),
        tlsEnabled = tlsEnabled,
        thermalGuardEnabled = thermalGuardEnabled,
        maxBatteryTempC = maxBatteryTempC,
        lowBatteryGuardEnabled = lowBatteryGuardEnabled,
        minBatteryPercent = minBatteryPercent,
        radioCountry = radioCountry,
        extraMediaDir = extraMediaDir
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
                line.contains("[AUTH]", ignoreCase = true) ||
                    line.contains("[TLS]", ignoreCase = true)
            LogFilterCategory.SCHED ->
                line.contains("[SCHED]", ignoreCase = true) ||
                    line.contains("[SERVICE]", ignoreCase = true) ||
                    line.contains("[GUARD]", ignoreCase = true) ||
                    line.contains("[MDNS]", ignoreCase = true)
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
    PAUSED,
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
    val adminTokenActive: Boolean = false,
    val tlsActive: Boolean = false,
    val mdnsRegisteredName: String = "",
    val guardPauseReason: GuardPauseReason? = null,
    val keepAwakeActive: Boolean = false,
    val networkRevision: Long = 0L,
    val error: String? = null
) {
    val isRunning: Boolean
        get() = phase == ServerPhase.RUNNING

    val isPaused: Boolean
        get() = phase == ServerPhase.PAUSED

    val isBusy: Boolean
        get() = phase == ServerPhase.STARTING || phase == ServerPhase.STOPPING

    val isLanBound: Boolean
        get() = host == "0.0.0.0"

    val scheme: String
        get() = if (tlsActive) "https" else "http"
}

@Serializable
data class ServerHealth(
    val status: String = "",
    val version: String = "",
    @SerialName("tls_enabled") val tlsEnabled: Boolean = false,
    @SerialName("admin_token_required") val adminTokenRequired: Boolean = false,
    @SerialName("provider_count") val providerCount: Int = 0,
    @SerialName("library_count") val libraryCount: Int = 0,
    @SerialName("live_channels_count") val liveChannelsCount: Int = 0,
    @SerialName("extra_backups_count") val extraBackupsCount: Int = 0,
    @SerialName("extra_channels_count") val extraChannelsCount: Int = 0,
    @SerialName("active_extra_sources_count") val activeExtraSourcesCount: Int = 0,
    @SerialName("local_media_count") val localMediaCount: Int = 0,
    @SerialName("radio_stations_count") val radioStationsCount: Int = 0,
    @SerialName("webdav_url") val webdavUrl: String = "",
    @SerialName("playlist_url") val playlistUrl: String = "",
    @SerialName("live_playlist_url") val livePlaylistUrl: String = "",
    @SerialName("media_playlist_url") val mediaPlaylistUrl: String = "",
    @SerialName("radio_playlist_url") val radioPlaylistUrl: String = "",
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

    fun urlFor(useHttps: Boolean): String = "${if (useHttps) "https" else "http"}://$ip:$port"
}
