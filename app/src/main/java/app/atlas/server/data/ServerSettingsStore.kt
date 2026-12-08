package app.atlas.server.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer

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

        private val VALID_THEMES = setOf("dark", "light")
        private val VALID_PALETTES = setOf("coral", "ocean", "forest", "violet")
        private val VALID_BUILTIN_IDS = BUILTIN_PLAYLIST_PRESETS.map { it.id }.toSet()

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
            customM3USources = customSources
        )
    }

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
        context.serverDataStore.edit { prefs ->
            prefs[KEY_INCLUDE_NEW_EXTRA_CHANNELS] = config.includeNewChannels
            prefs[KEY_ENABLED_BUILTINS] = AtlasJson.encodeToString(stringListSerializer, validBuiltins)
            prefs[KEY_CUSTOM_SOURCES] = AtlasJson.encodeToString(customListSerializer, config.customSources)
        }
    }

    private fun decodeCustomSources(raw: String?): List<CustomM3USource> {
        if (raw.isNullOrBlank()) return emptyList()
        return runCatching { AtlasJson.decodeFromString(customListSerializer, raw) }
            .getOrDefault(emptyList())
    }
}
