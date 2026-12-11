package app.atlas.server.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.longPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer
import java.util.Locale

private val Context.serverDataStore: DataStore<Preferences> by preferencesDataStore(
    name = "atlas_server_settings"
)

class ServerSettingsStore(private val context: Context) {

    companion object {
        private val KEY_BIND_LAN = booleanPreferencesKey("bind_lan")
        private val KEY_PORT = intPreferencesKey("port")
        private val KEY_AUTH_ENABLED = booleanPreferencesKey("auth_enabled")
        private val KEY_LAN_USERNAME = stringPreferencesKey("lan_username")
        private val KEY_LAN_PASSWORD = stringPreferencesKey("lan_password")
        private val KEY_AUTO_START = booleanPreferencesKey("auto_start_on_launch")
        private val KEY_START_ON_BOOT = booleanPreferencesKey("start_on_boot")
        private val KEY_KEEP_AWAKE = booleanPreferencesKey("keep_awake")
        private val KEY_THEME_MODE = stringPreferencesKey("theme_mode")
        private val KEY_COLOR_PALETTE = stringPreferencesKey("color_palette")
        private val KEY_INCLUDE_NEW_EXTRA_CHANNELS = booleanPreferencesKey("include_new_extra_channels")
        private val KEY_ENABLED_BUILTINS = stringPreferencesKey("enabled_builtin_playlists_json")
        private val KEY_CUSTOM_SOURCES = stringPreferencesKey("custom_m3u_sources_json")
        private val KEY_ENABLED_EPG_REGIONS = stringPreferencesKey("enabled_epg_regions_json")
        private val KEY_CUSTOM_EPG_URLS = stringPreferencesKey("custom_epg_urls_json")
        private val KEY_AUTO_REFRESH_HOURS = intPreferencesKey("auto_refresh_hours")
        private val KEY_AUTO_HEALTH_CHECK = booleanPreferencesKey("auto_health_check")
        private val KEY_LAN_IP_ALLOWLIST = stringPreferencesKey("lan_ip_allowlist")
        private val KEY_AUTH_RATE_LIMIT = booleanPreferencesKey("auth_rate_limit_enabled")
        private val KEY_ADMIN_TOKEN_ENABLED = booleanPreferencesKey("admin_token_enabled")
        private val KEY_ADMIN_TOKEN = stringPreferencesKey("admin_token")
        private val KEY_MDNS_ENABLED = booleanPreferencesKey("mdns_enabled")
        private val KEY_MDNS_SERVICE_NAME = stringPreferencesKey("mdns_service_name")
        private val KEY_TLS_ENABLED = booleanPreferencesKey("tls_enabled")
        private val KEY_THERMAL_GUARD_ENABLED = booleanPreferencesKey("thermal_guard_enabled")
        private val KEY_MAX_BATTERY_TEMP_C = intPreferencesKey("max_battery_temp_c")
        private val KEY_LOW_BATTERY_GUARD_ENABLED = booleanPreferencesKey("low_battery_guard_enabled")
        private val KEY_MIN_BATTERY_PERCENT = intPreferencesKey("min_battery_percent")
        private val KEY_EXTRA_MEDIA_DIR = stringPreferencesKey("extra_media_dir")
        private val KEY_RADIO_COUNTRY = stringPreferencesKey("radio_country")
        // Neterra account. The password is stored by the Go engine's session
        // file only after a successful sign-in; the username is kept here so the
        // field is pre-filled and the account survives a restart.
        private val KEY_NETERRA_USERNAME = stringPreferencesKey("neterra_username")

        // Crash recovery stats (persisted across OS kills & START_STICKY restarts)
        private val KEY_CLEAN_SHUTDOWN = booleanPreferencesKey("stat_clean_shutdown")
        private val KEY_TOTAL_STARTS = intPreferencesKey("stat_total_starts")
        private val KEY_CRASH_RECOVERY_COUNT = intPreferencesKey("stat_crash_recovery_count")
        private val KEY_LAST_START_AT = longPreferencesKey("stat_last_start_at")
        private val KEY_LAST_RECOVERY_AT = longPreferencesKey("stat_last_recovery_at")
        private val KEY_LAST_RECOVERY_REASON = stringPreferencesKey("stat_last_recovery_reason")
        private val KEY_LAST_GUARD_PAUSE_AT = longPreferencesKey("stat_last_guard_pause_at")

        private val VALID_THEMES = setOf("dark", "light")
        private val VALID_PALETTES = setOf("coral", "ocean", "forest", "violet")
        private val VALID_BUILTIN_IDS = VALID_BUILTIN_PLAYLIST_IDS

        private val stringListSerializer = ListSerializer(String.serializer())
        private val customListSerializer = ListSerializer(CustomM3USource.serializer())
    }

    val settingsFlow: Flow<ServerSettings> = context.serverDataStore.data.map { prefs ->
        val rawBuiltins = prefs[KEY_ENABLED_BUILTINS]
        val builtins = if (rawBuiltins == null) {
            DEFAULT_ENABLED_BUILTINS
        } else {
            runCatching { AtlasJson.decodeFromString(stringListSerializer, rawBuiltins) }
                .getOrDefault(DEFAULT_ENABLED_BUILTINS)
                .filter { it in VALID_BUILTIN_IDS }
                .distinct()
        }

        val rawCustom = prefs[KEY_CUSTOM_SOURCES]
        val customSources = if (rawCustom.isNullOrBlank()) {
            emptyList()
        } else {
            runCatching { AtlasJson.decodeFromString(customListSerializer, rawCustom) }
                .getOrDefault(emptyList())
        }

        val rawEpgRegions = prefs[KEY_ENABLED_EPG_REGIONS]
        val epgRegions = if (rawEpgRegions.isNullOrBlank()) {
            emptyList()
        } else {
            runCatching { AtlasJson.decodeFromString(stringListSerializer, rawEpgRegions) }
                .getOrDefault(emptyList())
                .map { it.lowercase() }
                .filter { it in VALID_EPG_REGIONS }
                .distinct()
        }

        val rawEpgUrls = prefs[KEY_CUSTOM_EPG_URLS]
        val customEpgUrls = if (rawEpgUrls.isNullOrBlank()) {
            emptyList()
        } else {
            runCatching { AtlasJson.decodeFromString(stringListSerializer, rawEpgUrls) }
                .getOrDefault(emptyList())
                .filter { isValidHttpUrl(it) }
                .distinct()
        }

        ServerSettings(
            bindLan = prefs[KEY_BIND_LAN] ?: true,
            port = (prefs[KEY_PORT] ?: DEFAULT_PORT).coerceIn(MIN_PORT, MAX_PORT),
            authEnabled = prefs[KEY_AUTH_ENABLED] ?: false,
            lanUsername = prefs[KEY_LAN_USERNAME].orEmpty(),
            lanPassword = prefs[KEY_LAN_PASSWORD].orEmpty(),
            autoStartOnLaunch = prefs[KEY_AUTO_START] ?: true,
            startOnBoot = prefs[KEY_START_ON_BOOT] ?: false,
            keepAwake = prefs[KEY_KEEP_AWAKE] ?: true,
            themeMode = prefs[KEY_THEME_MODE]?.takeIf { it in VALID_THEMES } ?: "dark",
            colorPalette = prefs[KEY_COLOR_PALETTE]?.takeIf { it in VALID_PALETTES } ?: "coral",
            includeNewExtraChannels = prefs[KEY_INCLUDE_NEW_EXTRA_CHANNELS] ?: true,
            enabledBuiltinPlaylists = builtins,
            customM3USources = customSources,
            enabledEpgRegions = epgRegions,
            customEpgUrls = customEpgUrls,
            autoRefreshHours = normalizeAutoRefreshHours(prefs[KEY_AUTO_REFRESH_HOURS] ?: 12),
            autoHealthCheck = prefs[KEY_AUTO_HEALTH_CHECK] ?: false,
            lanIpAllowlist = prefs[KEY_LAN_IP_ALLOWLIST].orEmpty(),
            authRateLimitEnabled = prefs[KEY_AUTH_RATE_LIMIT] ?: true,
            adminTokenEnabled = prefs[KEY_ADMIN_TOKEN_ENABLED] ?: false,
            adminToken = prefs[KEY_ADMIN_TOKEN].orEmpty(),
            mdnsEnabled = prefs[KEY_MDNS_ENABLED] ?: true,
            mdnsServiceName = sanitizeMdnsServiceName(prefs[KEY_MDNS_SERVICE_NAME] ?: "Atlas Server"),
            tlsEnabled = prefs[KEY_TLS_ENABLED] ?: false,
            thermalGuardEnabled = prefs[KEY_THERMAL_GUARD_ENABLED] ?: false,
            maxBatteryTempC = (prefs[KEY_MAX_BATTERY_TEMP_C] ?: 45).coerceIn(38, 55),
            lowBatteryGuardEnabled = prefs[KEY_LOW_BATTERY_GUARD_ENABLED] ?: false,
            minBatteryPercent = (prefs[KEY_MIN_BATTERY_PERCENT] ?: 15).coerceIn(5, 50),
            extraMediaDir = prefs[KEY_EXTRA_MEDIA_DIR].orEmpty(),
            radioCountry = normalizeRadioCountry(prefs[KEY_RADIO_COUNTRY]),
            neterraUsername = prefs[KEY_NETERRA_USERNAME].orEmpty()
        )
    }

    val recoveryStatsFlow: Flow<CrashRecoveryStats> = context.serverDataStore.data.map { prefs ->
        CrashRecoveryStats(
            totalStarts = prefs[KEY_TOTAL_STARTS] ?: 0,
            crashRecoveryCount = prefs[KEY_CRASH_RECOVERY_COUNT] ?: 0,
            lastStartAt = prefs[KEY_LAST_START_AT] ?: 0L,
            lastRecoveryAt = prefs[KEY_LAST_RECOVERY_AT] ?: 0L,
            lastRecoveryReason = prefs[KEY_LAST_RECOVERY_REASON].orEmpty(),
            lastGuardPauseAt = prefs[KEY_LAST_GUARD_PAUSE_AT] ?: 0L
        )
    }

    suspend fun getRecoveryStats(): CrashRecoveryStats = recoveryStatsFlow.first()

    suspend fun getSettings(): ServerSettings = settingsFlow.first()

    suspend fun updateNetwork(bindLan: Boolean, port: Int) {
        val safePort = port.coerceIn(MIN_PORT, MAX_PORT)
        context.serverDataStore.edit { prefs ->
            prefs[KEY_BIND_LAN] = bindLan
            prefs[KEY_PORT] = safePort
        }
    }

    suspend fun updateAuthEnabled(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_AUTH_ENABLED] = enabled
        }
    }

    suspend fun updateCredentials(username: String, password: String, enableAuth: Boolean? = null) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_LAN_USERNAME] = username.trim()
            prefs[KEY_LAN_PASSWORD] = password
            if (enableAuth != null) {
                prefs[KEY_AUTH_ENABLED] = enableAuth
            }
        }
    }

    suspend fun updateAutoStartOnLaunch(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_AUTO_START] = enabled
        }
    }

    suspend fun updateStartOnBoot(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_START_ON_BOOT] = enabled
        }
    }

    suspend fun updateKeepAwake(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_KEEP_AWAKE] = enabled
        }
    }

    suspend fun updateThemeMode(mode: String) {
        if (mode !in VALID_THEMES) return
        context.serverDataStore.edit { prefs ->
            prefs[KEY_THEME_MODE] = mode
        }
    }

    suspend fun updateColorPalette(palette: String) {
        if (palette !in VALID_PALETTES) return
        context.serverDataStore.edit { prefs ->
            prefs[KEY_COLOR_PALETTE] = palette
        }
    }

    suspend fun updateIncludeNewExtraChannels(enabled: Boolean): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_INCLUDE_NEW_EXTRA_CHANNELS] = enabled
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun updateNeterraUsername(username: String) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_NETERRA_USERNAME] = username.trim()
        }
    }

    suspend fun toggleBuiltinPlaylist(presetId: String, enabled: Boolean): ExtraSourcesConfig {
        if (presetId !in VALID_BUILTIN_IDS) return getSettings().toExtraSourcesConfig()
        context.serverDataStore.edit { prefs ->
            val current = prefs[KEY_ENABLED_BUILTINS]?.let { raw ->
                runCatching { AtlasJson.decodeFromString(stringListSerializer, raw) }.getOrNull()
            } ?: DEFAULT_ENABLED_BUILTINS
            val updated = current.toMutableList()
            if (enabled) {
                if (presetId !in updated) updated.add(presetId)
            } else {
                updated.removeAll { it == presetId }
            }
            prefs[KEY_ENABLED_BUILTINS] = AtlasJson.encodeToString(stringListSerializer, updated)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun addCustomSource(source: CustomM3USource): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            val current = decodeCustomSources(prefs[KEY_CUSTOM_SOURCES]).toMutableList()
            current.removeAll { it.id == source.id }
            current.add(source)
            prefs[KEY_CUSTOM_SOURCES] = AtlasJson.encodeToString(customListSerializer, current)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun toggleCustomSource(sourceId: String, enabled: Boolean): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            val updated = decodeCustomSources(prefs[KEY_CUSTOM_SOURCES]).map { item ->
                if (item.id == sourceId) item.copy(enabled = enabled) else item
            }
            prefs[KEY_CUSTOM_SOURCES] = AtlasJson.encodeToString(customListSerializer, updated)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun removeCustomSource(sourceId: String): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            val updated = decodeCustomSources(prefs[KEY_CUSTOM_SOURCES]).filterNot { it.id == sourceId }
            prefs[KEY_CUSTOM_SOURCES] = AtlasJson.encodeToString(customListSerializer, updated)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun replaceExtraSourcesConfig(config: ExtraSourcesConfig) {
        val validBuiltins = config.enabledBuiltins.filter { it in VALID_BUILTIN_IDS }.distinct()
        val validRegions = config.enabledEpgRegions.map { it.lowercase() }.filter { it in VALID_EPG_REGIONS }.distinct()
        val validEpgUrls = config.customEpgUrls.map { it.trim() }.filter { isValidHttpUrl(it) }.distinct()
        context.serverDataStore.edit { prefs ->
            prefs[KEY_INCLUDE_NEW_EXTRA_CHANNELS] = config.includeNewChannels
            prefs[KEY_ENABLED_BUILTINS] = AtlasJson.encodeToString(stringListSerializer, validBuiltins)
            prefs[KEY_CUSTOM_SOURCES] = AtlasJson.encodeToString(customListSerializer, config.customSources)
            prefs[KEY_ENABLED_EPG_REGIONS] = AtlasJson.encodeToString(stringListSerializer, validRegions)
            prefs[KEY_CUSTOM_EPG_URLS] = AtlasJson.encodeToString(stringListSerializer, validEpgUrls)
            prefs[KEY_AUTO_REFRESH_HOURS] = normalizeAutoRefreshHours(config.autoRefreshHours)
            prefs[KEY_AUTO_HEALTH_CHECK] = config.autoHealthCheck
        }
    }

    suspend fun updateAutoRefreshHours(hours: Int): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_AUTO_REFRESH_HOURS] = normalizeAutoRefreshHours(hours)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun updateAutoHealthCheck(enabled: Boolean): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_AUTO_HEALTH_CHECK] = enabled
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun toggleEpgRegion(regionCode: String): ExtraSourcesConfig {
        val code = regionCode.lowercase().trim()
        if (code !in VALID_EPG_REGIONS) return getSettings().toExtraSourcesConfig()
        context.serverDataStore.edit { prefs ->
            val current = prefs[KEY_ENABLED_EPG_REGIONS]?.let { raw ->
                runCatching { AtlasJson.decodeFromString(stringListSerializer, raw) }.getOrNull()
            }.orEmpty().toMutableList()
            if (code in current) current.removeAll { it == code } else current.add(code)
            prefs[KEY_ENABLED_EPG_REGIONS] = AtlasJson.encodeToString(stringListSerializer, current.distinct())
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun addCustomEpgUrl(rawUrl: String): ExtraSourcesConfig {
        val clean = rawUrl.trim()
        if (!isValidHttpUrl(clean)) return getSettings().toExtraSourcesConfig()
        context.serverDataStore.edit { prefs ->
            val current = prefs[KEY_CUSTOM_EPG_URLS]?.let { raw ->
                runCatching { AtlasJson.decodeFromString(stringListSerializer, raw) }.getOrNull()
            }.orEmpty().toMutableList()
            if (current.none { it.equals(clean, ignoreCase = true) }) {
                current.add(clean)
            }
            prefs[KEY_CUSTOM_EPG_URLS] = AtlasJson.encodeToString(stringListSerializer, current)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun removeCustomEpgUrl(url: String): ExtraSourcesConfig {
        context.serverDataStore.edit { prefs ->
            val current = prefs[KEY_CUSTOM_EPG_URLS]?.let { raw ->
                runCatching { AtlasJson.decodeFromString(stringListSerializer, raw) }.getOrNull()
            }.orEmpty().filterNot { it.equals(url, ignoreCase = true) }
            prefs[KEY_CUSTOM_EPG_URLS] = AtlasJson.encodeToString(stringListSerializer, current)
        }
        return getSettings().toExtraSourcesConfig()
    }

    suspend fun updateLanIpAllowlist(allowlist: String) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_LAN_IP_ALLOWLIST] = allowlist.trim()
        }
    }

    suspend fun updateAuthRateLimit(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_AUTH_RATE_LIMIT] = enabled
        }
    }

    suspend fun updateAdminToken(enabled: Boolean, token: String) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_ADMIN_TOKEN_ENABLED] = enabled
            prefs[KEY_ADMIN_TOKEN] = token.trim()
        }
    }

    suspend fun updateAdminTokenEnabled(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_ADMIN_TOKEN_ENABLED] = enabled
        }
    }

    suspend fun updateMdns(enabled: Boolean, serviceName: String) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_MDNS_ENABLED] = enabled
            prefs[KEY_MDNS_SERVICE_NAME] = sanitizeMdnsServiceName(serviceName)
        }
    }

    suspend fun updateTlsEnabled(enabled: Boolean) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_TLS_ENABLED] = enabled
        }
    }

    suspend fun updateThermalGuard(enabled: Boolean, maxTempC: Int) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_THERMAL_GUARD_ENABLED] = enabled
            prefs[KEY_MAX_BATTERY_TEMP_C] = maxTempC.coerceIn(38, 55)
        }
    }

    suspend fun updateLowBatteryGuard(enabled: Boolean, minPercent: Int) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_LOW_BATTERY_GUARD_ENABLED] = enabled
            prefs[KEY_MIN_BATTERY_PERCENT] = minPercent.coerceIn(5, 50)
        }
    }

    suspend fun updateExtraMediaDir(dir: String) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_EXTRA_MEDIA_DIR] = dir.trim()
        }
    }

    /** Sets which country feeds the built-in internet radio catalog ("TR", "DE", "ALL" ...). */
    suspend fun updateRadioCountry(country: String) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_RADIO_COUNTRY] = normalizeRadioCountry(country)
        }
    }

    /**
     * Marks the engine as started. If the previous session did not shut down cleanly or this
     * start originated from an OS START_STICKY kill-restart, increments crashRecoveryCount.
     * Returns (wasRecovery, updatedStats).
     */
    suspend fun recordEngineStart(isStickyRestart: Boolean): Pair<Boolean, CrashRecoveryStats> {
        val nowSec = System.currentTimeMillis() / 1000L
        var recovered = false
        var snapshot = CrashRecoveryStats()
        context.serverDataStore.edit { prefs ->
            val prevClean = prefs[KEY_CLEAN_SHUTDOWN] ?: true
            val starts = (prefs[KEY_TOTAL_STARTS] ?: 0) + 1
            var recoveries = prefs[KEY_CRASH_RECOVERY_COUNT] ?: 0
            var lastRecAt = prefs[KEY_LAST_RECOVERY_AT] ?: 0L
            var lastRecReason = prefs[KEY_LAST_RECOVERY_REASON].orEmpty()

            if (isStickyRestart || (!prevClean && starts > 1)) {
                recovered = true
                recoveries += 1
                lastRecAt = nowSec
                lastRecReason = if (isStickyRestart) "os_restart" else "unexpected_exit"
                prefs[KEY_CRASH_RECOVERY_COUNT] = recoveries
                prefs[KEY_LAST_RECOVERY_AT] = lastRecAt
                prefs[KEY_LAST_RECOVERY_REASON] = lastRecReason
            }
            prefs[KEY_CLEAN_SHUTDOWN] = false
            prefs[KEY_TOTAL_STARTS] = starts
            prefs[KEY_LAST_START_AT] = nowSec
            snapshot = CrashRecoveryStats(
                totalStarts = starts,
                crashRecoveryCount = recoveries,
                lastStartAt = nowSec,
                lastRecoveryAt = lastRecAt,
                lastRecoveryReason = lastRecReason,
                lastGuardPauseAt = prefs[KEY_LAST_GUARD_PAUSE_AT] ?: 0L
            )
        }
        return recovered to snapshot
    }

    suspend fun recordCleanShutdown() {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_CLEAN_SHUTDOWN] = true
        }
    }

    suspend fun recordUnexpectedStop(reason: String) {
        val nowSec = System.currentTimeMillis() / 1000L
        context.serverDataStore.edit { prefs ->
            prefs[KEY_CLEAN_SHUTDOWN] = true
            prefs[KEY_CRASH_RECOVERY_COUNT] = (prefs[KEY_CRASH_RECOVERY_COUNT] ?: 0) + 1
            prefs[KEY_LAST_RECOVERY_AT] = nowSec
            prefs[KEY_LAST_RECOVERY_REASON] = reason
        }
    }

    suspend fun recordGuardPause() {
        val nowSec = System.currentTimeMillis() / 1000L
        context.serverDataStore.edit { prefs ->
            prefs[KEY_CLEAN_SHUTDOWN] = true
            prefs[KEY_LAST_GUARD_PAUSE_AT] = nowSec
        }
    }

    suspend fun resetRecoveryStats(): CrashRecoveryStats {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_TOTAL_STARTS] = 0
            prefs[KEY_CRASH_RECOVERY_COUNT] = 0
            prefs[KEY_LAST_RECOVERY_AT] = 0L
            prefs[KEY_LAST_RECOVERY_REASON] = ""
            prefs[KEY_LAST_GUARD_PAUSE_AT] = 0L
        }
        return getRecoveryStats()
    }

    suspend fun applyAndroidBackupSettings(backup: AndroidBackupSettings) {
        context.serverDataStore.edit { prefs ->
            prefs[KEY_BIND_LAN] = backup.bindLan
            prefs[KEY_PORT] = backup.port.coerceIn(MIN_PORT, MAX_PORT)
            prefs[KEY_AUTO_START] = backup.autoStartOnLaunch
            prefs[KEY_START_ON_BOOT] = backup.startOnBoot
            prefs[KEY_KEEP_AWAKE] = backup.keepAwake
            if (backup.themeMode in VALID_THEMES) {
                prefs[KEY_THEME_MODE] = backup.themeMode
            }
            if (backup.colorPalette in VALID_PALETTES) {
                prefs[KEY_COLOR_PALETTE] = backup.colorPalette
            }
            if (validateIpAllowlist(backup.lanIpAllowlist) == null) {
                prefs[KEY_LAN_IP_ALLOWLIST] = backup.lanIpAllowlist.trim()
            }
            prefs[KEY_AUTH_RATE_LIMIT] = backup.authRateLimitEnabled
            prefs[KEY_MDNS_ENABLED] = backup.mdnsEnabled
            prefs[KEY_MDNS_SERVICE_NAME] = sanitizeMdnsServiceName(backup.mdnsServiceName)
            prefs[KEY_TLS_ENABLED] = backup.tlsEnabled
            prefs[KEY_THERMAL_GUARD_ENABLED] = backup.thermalGuardEnabled
            prefs[KEY_MAX_BATTERY_TEMP_C] = backup.maxBatteryTempC.coerceIn(38, 55)
            prefs[KEY_LOW_BATTERY_GUARD_ENABLED] = backup.lowBatteryGuardEnabled
            prefs[KEY_MIN_BATTERY_PERCENT] = backup.minBatteryPercent.coerceIn(5, 50)
            prefs[KEY_EXTRA_MEDIA_DIR] = backup.extraMediaDir.trim()
            prefs[KEY_RADIO_COUNTRY] = normalizeRadioCountry(backup.radioCountry)
            if (backup.credentialsIncluded) {
                prefs[KEY_AUTH_ENABLED] = backup.authEnabled
                prefs[KEY_LAN_USERNAME] = backup.lanUsername.trim()
                prefs[KEY_LAN_PASSWORD] = backup.lanPassword
                prefs[KEY_ADMIN_TOKEN_ENABLED] = backup.adminTokenEnabled
                prefs[KEY_ADMIN_TOKEN] = backup.adminToken.trim()
            }
        }
    }

    private fun decodeCustomSources(raw: String?): List<CustomM3USource> {
        if (raw.isNullOrBlank()) return emptyList()
        return runCatching { AtlasJson.decodeFromString(customListSerializer, raw) }
            .getOrDefault(emptyList())
    }

    private fun normalizeRadioCountry(raw: String?): String {
        val clean = raw?.trim()?.uppercase(Locale.ROOT).orEmpty()
        if (clean == "ALL" || clean == "WORLD" || clean == "INT") return "ALL"
        if (clean.length == 2 && clean.all { it in 'A'..'Z' }) return clean
        return "TR"
    }

}
