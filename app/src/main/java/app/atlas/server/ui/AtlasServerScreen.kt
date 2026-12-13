package app.atlas.server.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.OpenableColumns
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.BatteryChargingFull
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Computer
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DarkMode
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Devices
import androidx.compose.material.icons.rounded.Dns
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.Lan
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.LightMode
import androidx.compose.material.icons.rounded.LiveTv
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material.icons.rounded.LockOpen
import androidx.compose.material.icons.rounded.OpenInBrowser
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Public
import androidx.compose.material.icons.rounded.QrCode2
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.RestartAlt
import androidx.compose.material.icons.rounded.Router
import androidx.compose.material.icons.rounded.Save
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Stop
import androidx.compose.material.icons.rounded.Terminal
import androidx.compose.material.icons.rounded.Thermostat
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material.icons.rounded.VerticalAlignBottom
import androidx.compose.material.icons.rounded.Visibility
import androidx.compose.material.icons.rounded.VisibilityOff
import androidx.compose.material.icons.rounded.VpnKey
import androidx.compose.material.icons.rounded.WarningAmber
import androidx.compose.material.icons.rounded.Wifi
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import app.atlas.server.AtlasServerApp
import app.atlas.server.BuildConfig
import app.atlas.server.R
import app.atlas.server.data.CatalogStats
import app.atlas.server.data.ChannelPickerEntry
import app.atlas.server.data.ChannelSourceChoice
import app.atlas.server.data.ClientsSnapshot
import app.atlas.server.data.ChannelPrefsSummary
import app.atlas.server.data.EPGStatus
import app.atlas.server.data.LogFilterCategory
import app.atlas.server.data.NetworkAddress
import app.atlas.server.data.NetworkKind
import app.atlas.server.data.NetworkUtils
import app.atlas.server.data.SchedulerStatus
import app.atlas.server.data.ServerHealth
import app.atlas.server.data.ServerPhase
import app.atlas.server.data.CrashRecoveryStats
import app.atlas.server.data.DeviceHealthState
import app.atlas.server.data.GuardPauseReason
import app.atlas.server.data.LocalMediaItem
import app.atlas.server.data.MAX_TEMP_OPTIONS
import app.atlas.server.data.MIN_BATTERY_OPTIONS
import app.atlas.server.data.RadioStationItem
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.ServerStatus
import app.atlas.server.data.StreamHealthSummary
import app.atlas.server.data.ThermalLevel
import app.atlas.server.data.TlsCertInfo
import app.atlas.server.data.attachAndroidSettingsToBackup
import app.atlas.server.data.extractAndroidSettingsFromBackup
import app.atlas.server.data.filterServerLogLines
import app.atlas.server.data.formatUptime
import app.atlas.server.data.generateSecurePassword
import app.atlas.server.data.isValidAdminToken
import app.atlas.server.data.isValidLanCredentials
import app.atlas.server.data.parsePort
import app.atlas.server.data.sanitizeMdnsServiceName
import app.atlas.server.data.toggleAllowlistPreset
import app.atlas.server.data.validateIpAllowlist
import app.atlas.server.service.AtlasServerService
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.CompactTabButton
import app.atlas.server.ui.components.QrCodeDialog
import app.atlas.server.ui.components.SelectableChip
import app.atlas.server.ui.components.ServerCard
import app.atlas.server.ui.components.SettingToggleRow
import app.atlas.server.ui.components.SmallIconButton
import app.atlas.server.ui.components.StatusBadge
import app.atlas.server.ui.theme.AtlasShapes
import app.atlas.server.ui.theme.AtlasThemeTokens
import app.atlas.server.ui.theme.isTvDevice
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private enum class ServerTab {
    STATUS,
    STREAMS,
    CLIENTS,
    SETTINGS,
    LOGS
}

private data class EndpointItem(
    val titleRes: Int,
    val descRes: Int,
    val path: String,
    val openable: Boolean = false,
    val shareable: Boolean = false
)

private enum class StreamsSubTab {
    LIVE_TV,
    MEDIA_RADIO
}

private val SERVER_ENDPOINTS = listOf(
    EndpointItem(R.string.ep_server_url, R.string.ep_server_desc, "", shareable = true),
    EndpointItem(R.string.ep_web_ui, R.string.ep_web_desc, "/", openable = true),
    EndpointItem(R.string.ep_webdav, R.string.ep_webdav_desc, "/dav/"),
    EndpointItem(R.string.ep_playlist, R.string.ep_playlist_desc, "/playlist.m3u"),
    EndpointItem(R.string.ep_live_playlist, R.string.ep_live_desc, "/live.m3u"),
    EndpointItem(R.string.ep_media_playlist, R.string.ep_media_desc, "/media.m3u"),
    EndpointItem(R.string.ep_radio_playlist, R.string.ep_radio_desc, "/radio.m3u"),
    EndpointItem(R.string.ep_epg, R.string.ep_epg_desc, "/guide.xml.gz"),
    EndpointItem(R.string.ep_health, R.string.ep_health_desc, "/health", openable = true)
)

@Composable
fun AtlasServerScreen() {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val app = AtlasServerApp.instance
    val colors = AtlasThemeTokens.colors
    val scope = rememberCoroutineScope()
    val snackbarHostState = remember { SnackbarHostState() }
    val isTv = remember { isTvDevice(context) }

    val settings by app.settings.settingsFlow.collectAsState(initial = ServerSettings())
    val recoveryStats by app.settings.recoveryStatsFlow.collectAsState(initial = CrashRecoveryStats())
    val status by AtlasServerService.state.collectAsState()
    val deviceHealth by AtlasServerService.deviceHealth.collectAsState()

    var activeTab by remember { mutableStateOf(ServerTab.STATUS) }
    var clientsSnapshot by remember { mutableStateOf<ClientsSnapshot?>(null) }
    var clientsRefreshing by remember { mutableStateOf(false) }
    // Per-channel source picker. Two steps: a searchable channel list, then the
    // sources of the channel that was picked. The id never has to be known by hand.
    var channelSearchOpen by remember { mutableStateOf(false) }
    var channelSearchQuery by remember { mutableStateOf("") }
    var channelSearchAll by remember { mutableStateOf(false) }
    var channelSearchEntries by remember { mutableStateOf<List<ChannelPickerEntry>>(emptyList()) }
    var channelSearchLoading by remember { mutableStateOf(false) }
    var catalogTotalChannels by remember { mutableIntStateOf(0) }

    // Which channel's sources are on screen, and what came back.
    var sourcePickerChannel by remember { mutableStateOf<Pair<String, String>?>(null) }
    var sourcePickerSources by remember { mutableStateOf<List<ChannelSourceChoice>>(emptyList()) }
    var sourcePickerLoading by remember { mutableStateOf(false) }
    // Canonical id the server resolved for the channel being edited (the pref is
    // stored under that id) and its real name.
    var sourcePickerId by remember { mutableStateOf("") }
    var sourcePickerName by remember { mutableStateOf("") }
    var streamsSubTab by remember { mutableStateOf(StreamsSubTab.LIVE_TV) }
    var health by remember { mutableStateOf<ServerHealth?>(null) }
    var refreshingHealth by remember { mutableStateOf(false) }
    var uptimeSeconds by remember { mutableLongStateOf(0L) }
    var addresses by remember { mutableStateOf<List<NetworkAddress>>(emptyList()) }
    var selectedIp by remember { mutableStateOf<String?>(null) }
    var logsText by remember { mutableStateOf("") }
    var batteryUnrestricted by remember { mutableStateOf(isIgnoringBatteryOptimizations(context)) }
    var catalogStats by remember { mutableStateOf<CatalogStats?>(null) }
    var streamHealth by remember { mutableStateOf<StreamHealthSummary?>(null) }
    var epgStatus by remember { mutableStateOf<EPGStatus?>(null) }
    var schedulerStatus by remember { mutableStateOf<SchedulerStatus?>(null) }
    var prefsSummary by remember { mutableStateOf<ChannelPrefsSummary?>(null) }
    var localMediaItems by remember { mutableStateOf<List<LocalMediaItem>>(emptyList()) }
    var radioStations by remember { mutableStateOf<List<RadioStationItem>>(emptyList()) }
    var importingMedia by remember { mutableStateOf(false) }
    var tlsCertInfo by remember { mutableStateOf(TlsCertInfo()) }
    var tlsBusy by remember { mutableStateOf(false) }
    var pendingTlsCertPem by remember { mutableStateOf<String?>(null) }
    var reloadingStreams by remember { mutableStateOf(false) }
    var refreshingEpg by remember { mutableStateOf(false) }
    var qrTarget by remember { mutableStateOf<Triple<String, String, String>?>(null) }
    var backupBusy by remember { mutableStateOf(false) }
    var includeCredsInBackup by remember { mutableStateOf(false) }
    var pendingExportLogs by remember { mutableStateOf("") }
    var radioDiscoverResults by remember { mutableStateOf<List<RadioStationItem>>(emptyList()) }
    var radioDiscoverBusy by remember { mutableStateOf(false) }
    var refreshRadioCatalogBusy by remember { mutableStateOf(false) }

    LaunchedEffect(settings.themeMode, settings.colorPalette) {
        AtlasServerService.syncUiPrefs(
            themeMode = settings.themeMode,
            colorPalette = settings.colorPalette,
            language = Locale.getDefault().language
        )
    }

    fun showMessage(message: String) {
        scope.launch {
            snackbarHostState.currentSnackbarData?.dismiss()
            snackbarHostState.showSnackbar(message)
        }
    }

    val exportLogsLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.CreateDocument("text/plain")
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        val payload = pendingExportLogs
        scope.launch {
            try {
                withContext(Dispatchers.IO) {
                    context.contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(payload.toByteArray(Charsets.UTF_8))
                    } ?: error("Unable to open output stream")
                }
                showMessage(context.getString(R.string.logs_exported))
            } catch (e: Exception) {
                showMessage(context.getString(R.string.logs_export_failed, e.message ?: "error"))
            }
        }
    }

    val importMediaLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments()
    ) { uris ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        scope.launch {
            importingMedia = true
            try {
                val imported = withContext(Dispatchers.IO) {
                    var count = 0
                    for (uri in uris) {
                        val name = resolveSafDisplayName(context, uri)
                        context.contentResolver.openInputStream(uri)?.use { input ->
                            AtlasServerService.importLocalMediaStream(context, name, input)
                            count++
                        }
                    }
                    count
                }
                localMediaItems = withContext(Dispatchers.IO) { AtlasServerService.listLocalMedia(context) }
                showMessage(context.getString(R.string.media_imported_count, imported))
            } catch (e: Exception) {
                showMessage(context.getString(R.string.media_import_failed, e.message ?: "error"))
            } finally {
                importingMedia = false
            }
        }
    }

    val exportTlsCertLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.CreateDocument("application/x-x509-ca-cert")
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            try {
                withContext(Dispatchers.IO) {
                    val pem = AtlasServerService.getTlsCertPem(context)
                    context.contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(pem.toByteArray(Charsets.UTF_8))
                    } ?: error("Unable to open output stream")
                }
                showMessage(context.getString(R.string.settings_tls_exported))
            } catch (e: Exception) {
                showMessage(context.getString(R.string.settings_tls_failed, e.message ?: "error"))
            }
        }
    }

    val importTlsKeyLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument()
    ) { keyUri ->
        val certPem = pendingTlsCertPem
        pendingTlsCertPem = null
        if (keyUri == null || certPem.isNullOrBlank()) return@rememberLauncherForActivityResult
        scope.launch {
            tlsBusy = true
            try {
                val keyPem = withContext(Dispatchers.IO) {
                    context.contentResolver.openInputStream(keyUri)?.bufferedReader()?.use { it.readText() }
                        ?: error("Unable to read key file")
                }
                val info = withContext(Dispatchers.IO) {
                    AtlasServerService.importTlsCert(context, certPem, keyPem)
                }
                tlsCertInfo = info
                if (status.isRunning && settings.tlsEnabled) {
                    AtlasServerService.restart(context)
                }
                showMessage(context.getString(R.string.settings_tls_imported))
            } catch (e: Exception) {
                showMessage(context.getString(R.string.settings_tls_failed, e.message ?: "error"))
            } finally {
                tlsBusy = false
            }
        }
    }

    val importTlsCertLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument()
    ) { certUri ->
        if (certUri == null) return@rememberLauncherForActivityResult
        scope.launch {
            try {
                val certPem = withContext(Dispatchers.IO) {
                    context.contentResolver.openInputStream(certUri)?.bufferedReader()?.use { it.readText() }
                        ?: error("Unable to read certificate file")
                }
                pendingTlsCertPem = certPem
                showMessage(context.getString(R.string.settings_tls_pick_key))
                importTlsKeyLauncher.launch(arrayOf("*/*"))
            } catch (e: Exception) {
                showMessage(context.getString(R.string.settings_tls_failed, e.message ?: "error"))
            }
        }
    }

    val exportBackupLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.CreateDocument("application/json")
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            backupBusy = true
            try {
                val currentSettings = app.settings.settingsFlow.first()
                withContext(Dispatchers.IO) {
                    AtlasServerService.syncExtraSources(context, currentSettings.toExtraSourcesConfig())
                    val goJson = AtlasServerService.exportBackupJson(context)
                    val merged = attachAndroidSettingsToBackup(
                        goBundleJson = goJson,
                        androidSettings = currentSettings.toBackupSettings(includeCredsInBackup)
                    )
                    context.contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(merged.toByteArray(Charsets.UTF_8))
                    } ?: error("Unable to open output stream")
                }
                showMessage(context.getString(R.string.settings_backup_exported))
            } catch (e: Exception) {
                showMessage(context.getString(R.string.settings_backup_failed, e.message ?: "error"))
            } finally {
                backupBusy = false
            }
        }
    }

    val restoreBackupLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            backupBusy = true
            try {
                val raw = withContext(Dispatchers.IO) {
                    context.contentResolver.openInputStream(uri)?.use { input ->
                        val out = java.io.ByteArrayOutputStream()
                        val buf = ByteArray(16 * 1024)
                        var total = 0
                        while (true) {
                            val n = input.read(buf)
                            if (n <= 0) break
                            total += n
                            if (total > 18 * 1024 * 1024) error("Backup file exceeds 18 MB limit")
                            out.write(buf, 0, n)
                        }
                        out.toString("UTF-8")
                    } ?: error("Unable to read backup file")
                }
                val summary = withContext(Dispatchers.IO) {
                    AtlasServerService.importBackupJson(context, raw)
                }
                val androidCfg = extractAndroidSettingsFromBackup(raw)
                if (androidCfg != null) {
                    app.settings.applyAndroidBackupSettings(androidCfg)
                }
                val restoredExtra = withContext(Dispatchers.IO) {
                    AtlasServerService.getExtraSourcesConfig(context)
                }
                if (restoredExtra != null) {
                    app.settings.replaceExtraSourcesConfig(restoredExtra)
                }
                val reloaded = withContext(Dispatchers.IO) {
                    AtlasServerService.reloadLiveCatalog(context)
                }
                if (reloaded != null) {
                    catalogStats = reloaded
                }
                prefsSummary = withContext(Dispatchers.IO) {
                    AtlasServerService.getChannelPrefsSummary(context)
                }
                schedulerStatus = withContext(Dispatchers.IO) {
                    AtlasServerService.getSchedulerStatus()
                }
                if (androidCfg != null && status.isRunning) {
                    AtlasServerService.restart(context)
                }
                showMessage(
                    context.getString(
                        R.string.settings_backup_restored,
                        summary.builtinsEnabled,
                        summary.customSources,
                        summary.m3uFilesRestored,
                        summary.channelPrefsCount
                    )
                )
            } catch (e: Exception) {
                showMessage(context.getString(R.string.settings_backup_failed, e.message ?: "error"))
            } finally {
                backupBusy = false
            }
        }
    }

    fun copyToClipboard(label: String, text: String, feedback: String? = null) {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        cm?.setPrimaryClip(ClipData.newPlainText(label, text))
        showMessage(feedback ?: context.getString(R.string.copied_label, text))
    }

    fun refreshAddresses(extraIps: List<String> = health?.lan?.allIps.orEmpty()) {
        val activePort = if (status.isRunning) status.port else settings.port
        val includeLan = if (status.isRunning) status.isLanBound else settings.bindLan
        val list = NetworkUtils.collectAddresses(
            port = activePort,
            includeLan = includeLan,
            extraIps = extraIps
        )
        addresses = list
        if (selectedIp == null || list.none { it.ip == selectedIp }) {
            selectedIp = list.firstOrNull()?.ip
        }
    }

    suspend fun refreshHealthNow() {
        AtlasServerService.publishDeviceHealth(context, recoveryStats)
        if (!status.isRunning) {
            health = null
            refreshAddresses(emptyList())
            return
        }
        refreshingHealth = true
        val fetched = runCatching {
            app.healthClient.fetchLocalHealth(
                port = status.port,
                useHttps = status.tlsActive,
                certFile = if (status.tlsActive) AtlasServerService.tlsCertFile(context) else null
            )
        }.getOrNull()
        if (fetched != null) {
            health = fetched
            refreshAddresses(fetched.lan?.allIps.orEmpty())
        } else {
            refreshAddresses()
        }
        refreshingHealth = false
    }

    suspend fun refreshMediaAndRadioNow() {
        withContext(Dispatchers.IO) {
            AtlasServerService.setExtraMediaDir(settings.extraMediaDir)
            localMediaItems = AtlasServerService.listLocalMedia(context)
            radioStations = AtlasServerService.listRadioStations(context)
        }
    }

    LaunchedEffect(activeTab, streamsSubTab, status.phase, settings.tlsEnabled, settings.extraMediaDir) {
        if (activeTab == ServerTab.SETTINGS || status.tlsActive) {
            tlsCertInfo = withContext(Dispatchers.IO) { AtlasServerService.getTlsCertInfo(context) }
        }
        if (activeTab == ServerTab.STREAMS && streamsSubTab == StreamsSubTab.MEDIA_RADIO) {
            refreshMediaAndRadioNow()
        }
    }

    LaunchedEffect(recoveryStats, status.phase, status.guardPauseReason) {
        AtlasServerService.publishDeviceHealth(context, recoveryStats)
    }

    // Re-check battery optimization status & network interfaces whenever returning to foreground.
    DisposableEffect(lifecycleOwner, status.phase, status.host, status.port, settings.port, settings.bindLan) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                batteryUnrestricted = isIgnoringBatteryOptimizations(context)
                AtlasServerService.publishDeviceHealth(context, recoveryStats)
                refreshAddresses()
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    // Update address preview whenever bind mode, port, or active network changes.
    LaunchedEffect(status.phase, status.host, status.port, status.lanUrl, status.networkRevision, settings.bindLan, settings.port) {
        refreshAddresses()
        if (status.isRunning && status.networkRevision > 1L) {
            refreshHealthNow()
        }
    }

    // Poll /health shortly after start and gently every 20 seconds while running.
    LaunchedEffect(status.phase, status.port) {
        if (!status.isRunning) {
            health = null
            uptimeSeconds = 0L
            return@LaunchedEffect
        }
        delay(250L)
        refreshHealthNow()
        while (true) {
            delay(20_000L)
            refreshHealthNow()
        }
    }

    // Tick uptime every second while server is running.
    LaunchedEffect(status.phase) {
        if (!status.isRunning) {
            uptimeSeconds = 0L
            return@LaunchedEffect
        }
        while (true) {
            uptimeSeconds = AtlasServerService.getUptimeSeconds()
            delay(1_000L)
        }
    }

    // Poll the connected-player log while its tab is visible: it is a live view.
    LaunchedEffect(activeTab, status.phase) {
        if (activeTab != ServerTab.CLIENTS) return@LaunchedEffect
        while (true) {
            val snap = withContext(Dispatchers.IO) { AtlasServerService.getClients() }
            if (snap != null) clientsSnapshot = snap
            delay(3_000L)
        }
    }

    // Fill the channel search while it is open, and whenever the query or the
    // "only channels with alternatives" switch changes.
    LaunchedEffect(channelSearchOpen, channelSearchQuery, channelSearchAll) {
        if (!channelSearchOpen) return@LaunchedEffect
        channelSearchLoading = true
        val page = withContext(Dispatchers.IO) {
            AtlasServerService.searchChannels(
                context,
                channelSearchQuery,
                onlyWithAlternatives = !channelSearchAll
            )
        }
        channelSearchEntries = page?.channels.orEmpty()
        if (page != null && page.total > 0) catalogTotalChannels = page.total
        channelSearchLoading = false
    }

    // Load the sources of the channel whose picker was just opened.
    LaunchedEffect(sourcePickerChannel?.first) {
        val target = sourcePickerChannel ?: return@LaunchedEffect
        sourcePickerLoading = true
        val info = withContext(Dispatchers.IO) {
            AtlasServerService.getChannelSources(context, target.first)
        }
        if (info != null) {
            sourcePickerId = info.id.ifBlank { target.first }
            sourcePickerName = info.name.ifBlank { target.second }
        } else {
            sourcePickerId = target.first
            sourcePickerName = target.second
        }
        sourcePickerSources = info?.sources.orEmpty()
        sourcePickerLoading = false
    }

    // Poll logs while the Logs tab is visible.
    LaunchedEffect(activeTab, status.phase) {
        if (activeTab != ServerTab.LOGS) return@LaunchedEffect
        logsText = AtlasServerService.getLogsSnapshot()
        while (true) {
            delay(1_500L)
            logsText = AtlasServerService.getLogsSnapshot()
        }
    }

    // Load latest extra-stream config (syncing any Web UI edits), catalog stats, and stream health.
    LaunchedEffect(activeTab, status.phase) {
        if (activeTab != ServerTab.STREAMS) return@LaunchedEffect
        val extraFileExists = withContext(Dispatchers.IO) {
            File(context.filesDir, "extra_sources.json").isFile
        }
        if (extraFileExists) {
            val diskCfg = withContext(Dispatchers.IO) {
                AtlasServerService.getExtraSourcesConfig(context)
            }
            val currentCfg = app.settings.settingsFlow.first().toExtraSourcesConfig()
            if (diskCfg != null && diskCfg != currentCfg) {
                app.settings.replaceExtraSourcesConfig(diskCfg)
            }
        }
        streamHealth = withContext(Dispatchers.IO) {
            AtlasServerService.getStreamHealthSummary()
        }
        epgStatus = withContext(Dispatchers.IO) {
            AtlasServerService.getEpgStatus()
        }
        schedulerStatus = withContext(Dispatchers.IO) {
            AtlasServerService.getSchedulerStatus()
        }
        prefsSummary = withContext(Dispatchers.IO) {
            AtlasServerService.getChannelPrefsSummary(context)
        }
        val latest = withContext(Dispatchers.IO) {
            AtlasServerService.getExtraSourcesStats()
        }
        if (latest != null && latest.totalChannels > 0) {
            catalogStats = latest
        } else if (!reloadingStreams) {
            reloadingStreams = true
            try {
                val current = app.settings.settingsFlow.first()
                val loaded = withContext(Dispatchers.IO) {
                    if (!extraFileExists) {
                        AtlasServerService.syncExtraSources(context, current.toExtraSourcesConfig())
                    }
                    AtlasServerService.reloadLiveCatalog(context)
                }
                if (loaded != null) {
                    catalogStats = loaded
                }
            } finally {
                reloadingStreams = false
            }
        }
        while (streamHealth?.running == true) {
            delay(2_000L)
            streamHealth = withContext(Dispatchers.IO) {
                AtlasServerService.getStreamHealthSummary()
            }
        }
    }

    fun syncAndReloadStreams(showRefreshedToast: Boolean = false, customToast: String? = null) {
        scope.launch {
            reloadingStreams = true
            try {
                val latestSettings = app.settings.settingsFlow.first()
                val updated = withContext(Dispatchers.IO) {
                    AtlasServerService.syncExtraSources(context, latestSettings.toExtraSourcesConfig())
                    AtlasServerService.reloadLiveCatalog(context)
                }
                if (updated != null) {
                    catalogStats = updated
                    if (showRefreshedToast) {
                        showMessage(
                            context.getString(
                                R.string.streams_refreshed,
                                updated.extraBackups,
                                updated.extraChannels
                            )
                        )
                    }
                }
                if (customToast != null) {
                    showMessage(customToast)
                }
                if (status.isRunning) {
                    refreshHealthNow()
                }
            } finally {
                reloadingStreams = false
            }
        }
    }

    Scaffold(
        containerColor = colors.background,
        snackbarHost = {
            SnackbarHost(hostState = snackbarHostState) { data ->
                Snackbar(
                    snackbarData = data,
                    containerColor = colors.surfaceVariant,
                    contentColor = colors.textPrimary,
                    shape = AtlasShapes.Control
                )
            }
        },
        modifier = Modifier.fillMaxSize()
    ) { innerPadding ->
        Box(
            contentAlignment = Alignment.TopCenter,
            modifier = Modifier
                .fillMaxSize()
                .background(colors.background)
                .padding(innerPadding)
                .safeDrawingPadding()
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .widthIn(max = 760.dp)
                    .padding(horizontal = 16.dp, vertical = 14.dp)
            ) {
                TopHeaderBar(
                    status = status,
                    isDark = settings.themeMode != "light",
                    onToggleTheme = {
                        val next = if (settings.themeMode == "light") "dark" else "light"
                        scope.launch { app.settings.updateThemeMode(next) }
                    }
                )

                Spacer(modifier = Modifier.height(14.dp))

                TabBar(
                    activeTab = activeTab,
                    onSelectTab = { activeTab = it }
                )

                Spacer(modifier = Modifier.height(14.dp))

                val activePreviewAddr = addresses.firstOrNull { it.ip == selectedIp } ?: addresses.firstOrNull()
                val effectiveHttps = if (status.isRunning || status.isBusy) status.tlsActive else settings.tlsEnabled
                val activePreviewBaseUrl = activePreviewAddr?.urlFor(effectiveHttps)
                    ?: "${if (effectiveHttps) "https" else "http"}://127.0.0.1:${settings.port}"

                when (activeTab) {
                    ServerTab.STATUS -> StatusTabContent(
                        status = status,
                        settings = settings,
                        health = health,
                        deviceHealth = deviceHealth,
                        refreshingHealth = refreshingHealth,
                        uptimeSeconds = uptimeSeconds,
                        addresses = addresses,
                        selectedIp = selectedIp,
                        isTv = isTv,
                        onSelectIp = { selectedIp = it },
                        onStart = { AtlasServerService.start(context) },
                        onStop = { AtlasServerService.stop(context) },
                        onRestart = { AtlasServerService.restart(context) },
                        onRefresh = { scope.launch { refreshHealthNow() } },
                        onCopy = { label, url -> copyToClipboard(label, url) },
                        onShowQr = { label, desc, url -> qrTarget = Triple(label, desc, url) },
                        onShare = { url -> shareServerUrl(context, url) },
                        onOpenBrowser = { url ->
                            val opened = openInBrowser(context, url)
                            if (!opened) {
                                showMessage(context.getString(R.string.browser_unavailable, url))
                            }
                        },
                        onGoToAuthSettings = { activeTab = ServerTab.SETTINGS },
                        onGoToStreams = {
                            streamsSubTab = StreamsSubTab.LIVE_TV
                            activeTab = ServerTab.STREAMS
                        },
                        onGoToMedia = {
                            streamsSubTab = StreamsSubTab.MEDIA_RADIO
                            activeTab = ServerTab.STREAMS
                        }
                    )

                    ServerTab.STREAMS -> Column(modifier = Modifier.fillMaxSize()) {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(bottom = 10.dp)
                        ) {
                            SelectableChip(
                                label = stringResource(R.string.streams_sub_live),
                                icon = Icons.Rounded.LiveTv,
                                selected = streamsSubTab == StreamsSubTab.LIVE_TV,
                                onClick = { streamsSubTab = StreamsSubTab.LIVE_TV }
                            )
                            SelectableChip(
                                label = stringResource(R.string.streams_sub_media),
                                icon = Icons.Rounded.LibraryMusic,
                                selected = streamsSubTab == StreamsSubTab.MEDIA_RADIO,
                                onClick = { streamsSubTab = StreamsSubTab.MEDIA_RADIO }
                            )
                        }
                        if (streamsSubTab == StreamsSubTab.LIVE_TV) {
                            StreamsTabContent(
                        settings = settings,
                        catalogStats = catalogStats,
                        healthSummary = streamHealth,
                        epgStatus = epgStatus,
                        schedulerStatus = schedulerStatus,
                        prefsSummary = prefsSummary,
                        reloading = reloadingStreams,
                        refreshingEpg = refreshingEpg,
                        onRefreshCatalog = { syncAndReloadStreams(showRefreshedToast = true) },
                        onStartHealthCheck = {
                            scope.launch {
                                val started = withContext(Dispatchers.IO) {
                                    AtlasServerService.startStreamHealthCheck(context, force = true)
                                }
                                if (started != null) {
                                    streamHealth = started
                                    showMessage(context.getString(R.string.streams_health_started))
                                    while (streamHealth?.running == true) {
                                        delay(2_000L)
                                        streamHealth = withContext(Dispatchers.IO) {
                                            AtlasServerService.getStreamHealthSummary()
                                        }
                                    }
                                }
                            }
                        },
                        onRefreshEpg = {
                            scope.launch {
                                refreshingEpg = true
                                try {
                                    val latestCfg = app.settings.settingsFlow.first().toExtraSourcesConfig()
                                    val updated = withContext(Dispatchers.IO) {
                                        AtlasServerService.syncExtraSources(context, latestCfg)
                                        AtlasServerService.refreshEpg(context)
                                    }
                                    if (updated != null) {
                                        epgStatus = updated
                                        showMessage(
                                            context.getString(
                                                R.string.streams_epg_refreshed,
                                                updated.channelsMatched,
                                                updated.totalProgrammes
                                            )
                                        )
                                    }
                                } finally {
                                    refreshingEpg = false
                                }
                            }
                        },
                        onToggleIncludeNew = { enabled ->
                            scope.launch {
                                app.settings.updateIncludeNewExtraChannels(enabled)
                                syncAndReloadStreams()
                            }
                        },
                        onToggleBuiltin = { id, enabled ->
                            scope.launch {
                                app.settings.toggleBuiltinPlaylist(id, enabled)
                                syncAndReloadStreams()
                            }
                        },
                        onAddCustomSource = { src ->
                            scope.launch {
                                app.settings.addCustomSource(src)
                                syncAndReloadStreams(
                                    customToast = context.getString(R.string.streams_added, src.name)
                                )
                            }
                        },
                        onToggleCustomSource = { id, enabled ->
                            scope.launch {
                                app.settings.toggleCustomSource(id, enabled)
                                syncAndReloadStreams()
                            }
                        },
                        onRemoveCustomSource = { src ->
                            scope.launch {
                                app.settings.removeCustomSource(src.id)
                                if (src.kind == "file" && src.fileName.isNotBlank()) {
                                    withContext(Dispatchers.IO) {
                                        runCatching {
                                            File(File(context.filesDir, "m3u"), File(src.fileName).name).delete()
                                        }
                                    }
                                }
                                syncAndReloadStreams(
                                    customToast = context.getString(R.string.streams_removed, src.name)
                                )
                            }
                        },
                        onSelectAutoRefreshHours = { hours ->
                            scope.launch {
                                val cfg = app.settings.updateAutoRefreshHours(hours)
                                withContext(Dispatchers.IO) {
                                    AtlasServerService.syncExtraSources(context, cfg)
                                }
                                schedulerStatus = withContext(Dispatchers.IO) {
                                    AtlasServerService.getSchedulerStatus()
                                }
                            }
                        },
                        onToggleAutoHealthCheck = { enabled ->
                            scope.launch {
                                val cfg = app.settings.updateAutoHealthCheck(enabled)
                                withContext(Dispatchers.IO) {
                                    AtlasServerService.syncExtraSources(context, cfg)
                                }
                                schedulerStatus = withContext(Dispatchers.IO) {
                                    AtlasServerService.getSchedulerStatus()
                                }
                            }
                        },
                        onOpenChannelSearch = { channelSearchOpen = true },
                        onToggleEpgRegion = { code ->
                            scope.launch {
                                val cfg = app.settings.toggleEpgRegion(code)
                                withContext(Dispatchers.IO) {
                                    AtlasServerService.syncExtraSources(context, cfg)
                                }
                                epgStatus = withContext(Dispatchers.IO) {
                                    AtlasServerService.getEpgStatus()
                                }
                            }
                        },
                        onAddCustomEpgUrl = { url ->
                            scope.launch {
                                val cfg = app.settings.addCustomEpgUrl(url)
                                withContext(Dispatchers.IO) {
                                    AtlasServerService.syncExtraSources(context, cfg)
                                }
                                epgStatus = withContext(Dispatchers.IO) {
                                    AtlasServerService.getEpgStatus()
                                }
                                showMessage(context.getString(R.string.streams_epg_added))
                            }
                        },
                        onRemoveCustomEpgUrl = { url ->
                            scope.launch {
                                val cfg = app.settings.removeCustomEpgUrl(url)
                                withContext(Dispatchers.IO) {
                                    AtlasServerService.syncExtraSources(context, cfg)
                                }
                                epgStatus = withContext(Dispatchers.IO) {
                                    AtlasServerService.getEpgStatus()
                                }
                                showMessage(context.getString(R.string.streams_epg_removed))
                            }
                        },
                        onNotify = ::showMessage
                            )
                        } else {
                            MediaRadioTabContent(
                                activeBaseUrl = activePreviewBaseUrl,
                                extraMediaDir = settings.extraMediaDir,
                                localMedia = localMediaItems,
                                radioStations = radioStations,
                                importingMedia = importingMedia,
                                onRefresh = { scope.launch { refreshMediaAndRadioNow() } },
                                onImportMediaFiles = {
                                    importMediaLauncher.launch(arrayOf("audio/*", "video/*", "*/*"))
                                },
                                onDeleteLocalMedia = { item ->
                                    scope.launch {
                                        try {
                                            withContext(Dispatchers.IO) {
                                                AtlasServerService.deleteLocalMedia(context, item.id)
                                            }
                                            localMediaItems = withContext(Dispatchers.IO) {
                                                AtlasServerService.listLocalMedia(context)
                                            }
                                            showMessage(context.getString(R.string.media_deleted, item.name))
                                        } catch (e: Exception) {
                                            showMessage(context.getString(R.string.media_import_failed, e.message ?: "error"))
                                        }
                                    }
                                },
                                onSaveExtraMediaDir = { dir ->
                                    scope.launch {
                                        app.settings.updateExtraMediaDir(dir)
                                        withContext(Dispatchers.IO) {
                                            AtlasServerService.setExtraMediaDir(dir)
                                            localMediaItems = AtlasServerService.listLocalMedia(context)
                                        }
                                        showMessage(context.getString(R.string.media_extra_dir_saved))
                                    }
                                },
                                onAddRadioStation = { name, url, genre, country ->
                                    scope.launch {
                                        try {
                                            withContext(Dispatchers.IO) {
                                                AtlasServerService.addRadioStation(context, name, url, genre, country)
                                            }
                                            radioStations = withContext(Dispatchers.IO) {
                                                AtlasServerService.listRadioStations(context)
                                            }
                                            showMessage(context.getString(R.string.radio_added, name))
                                        } catch (e: Exception) {
                                            showMessage(context.getString(R.string.radio_action_failed, e.message ?: "error"))
                                        }
                                    }
                                },
                                onToggleRadioStation = { id, enabled ->
                                    scope.launch {
                                        try {
                                            withContext(Dispatchers.IO) {
                                                AtlasServerService.setRadioStationEnabled(context, id, enabled)
                                            }
                                            radioStations = withContext(Dispatchers.IO) {
                                                AtlasServerService.listRadioStations(context)
                                            }
                                        } catch (e: Exception) {
                                            showMessage(context.getString(R.string.radio_action_failed, e.message ?: "error"))
                                        }
                                    }
                                },
                                onDeleteRadioStation = { st ->
                                    scope.launch {
                                        try {
                                            withContext(Dispatchers.IO) {
                                                AtlasServerService.deleteRadioStation(context, st.id)
                                            }
                                            radioStations = withContext(Dispatchers.IO) {
                                                AtlasServerService.listRadioStations(context)
                                            }
                                            showMessage(context.getString(R.string.radio_deleted, st.name))
                                        } catch (e: Exception) {
                                            showMessage(context.getString(R.string.radio_action_failed, e.message ?: "error"))
                                        }
                                    }
                                },
                                radioCountry = settings.radioCountry,
                                onRadioCountryChange = { country ->
                                    scope.launch {
                                        app.settings.updateRadioCountry(country)
                                        withContext(Dispatchers.IO) {
                                            AtlasServerService.setRadioCountry(country)
                                        }
                                        refreshRadioCatalogBusy = true
                                        try {
                                            val statusJson = withContext(Dispatchers.IO) {
                                                AtlasServerService.refreshRadioCatalog(context)
                                            }
                                            radioStations = withContext(Dispatchers.IO) {
                                                AtlasServerService.listRadioStations(context)
                                            }
                                            showMessage(
                                                context.getString(
                                                    R.string.radio_catalog_refreshed,
                                                    radioStations.size
                                                )
                                            )
                                            if (statusJson == null) {
                                                showMessage(
                                                    context.getString(
                                                        R.string.radio_catalog_refresh_failed,
                                                        "unavailable"
                                                    )
                                                )
                                            }
                                        } finally {
                                            refreshRadioCatalogBusy = false
                                        }
                                    }
                                },
                                onRefreshRadioCatalog = {
                                    scope.launch {
                                        refreshRadioCatalogBusy = true
                                        try {
                                            withContext(Dispatchers.IO) {
                                                AtlasServerService.refreshRadioCatalog(context)
                                            }
                                            radioStations = withContext(Dispatchers.IO) {
                                                AtlasServerService.listRadioStations(context)
                                            }
                                            showMessage(
                                                context.getString(
                                                    R.string.radio_catalog_refreshed,
                                                    radioStations.size
                                                )
                                            )
                                        } catch (e: Exception) {
                                            showMessage(
                                                context.getString(
                                                    R.string.radio_catalog_refresh_failed,
                                                    e.message ?: "error"
                                                )
                                            )
                                        } finally {
                                            refreshRadioCatalogBusy = false
                                        }
                                    }
                                },
                                refreshRadioCatalogBusy = refreshRadioCatalogBusy,
                                radioDiscoverResults = radioDiscoverResults,
                                radioDiscoverBusy = radioDiscoverBusy,
                                onSearchRadioDiscover = { query ->
                                    scope.launch {
                                        radioDiscoverBusy = true
                                        try {
                                            val results = withContext(Dispatchers.IO) {
                                                AtlasServerService.browseRadioStations(
                                                    context,
                                                    country = "ALL",
                                                    tag = "",
                                                    query = query
                                                )
                                            }
                                            radioDiscoverResults = results
                                            if (results.isEmpty()) {
                                                showMessage(context.getString(R.string.radio_discover_empty))
                                            }
                                        } catch (e: Exception) {
                                            showMessage(
                                                context.getString(
                                                    R.string.radio_catalog_refresh_failed,
                                                    e.message ?: "error"
                                                )
                                            )
                                        } finally {
                                            radioDiscoverBusy = false
                                        }
                                    }
                                },
                                onImportRadioStation = { st ->
                                    scope.launch {
                                        try {
                                            withContext(Dispatchers.IO) {
                                                AtlasServerService.importRadioStation(context, st.stationUuid)
                                            }
                                            radioStations = withContext(Dispatchers.IO) {
                                                AtlasServerService.listRadioStations(context)
                                            }
                                            radioDiscoverResults = radioDiscoverResults.filterNot {
                                                it.stationUuid == st.stationUuid
                                            }
                                            showMessage(
                                                context.getString(R.string.radio_discover_imported, st.name)
                                            )
                                        } catch (e: Exception) {
                                            showMessage(
                                                context.getString(
                                                    R.string.radio_action_failed,
                                                    e.message ?: "error"
                                                )
                                            )
                                        }
                                    }
                                },
                                onCopy = { label, value -> copyToClipboard(label, value) },
                                onShowQr = { title, desc, url -> qrTarget = Triple(title, desc, url) }
                            )
                        }
                    }

                    ServerTab.CLIENTS -> Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .verticalScroll(rememberScrollState())
                    ) {
                        ClientsTabContent(
                            snapshot = clientsSnapshot,
                            refreshing = clientsRefreshing,
                            onRefresh = {
                                scope.launch {
                                    clientsRefreshing = true
                                    val snap = withContext(Dispatchers.IO) { AtlasServerService.getClients() }
                                    if (snap != null) clientsSnapshot = snap
                                    clientsRefreshing = false
                                }
                            },
                            onClear = {
                                scope.launch {
                                    withContext(Dispatchers.IO) { AtlasServerService.resetClients() }
                                    val snap = withContext(Dispatchers.IO) { AtlasServerService.getClients() }
                                    clientsSnapshot = snap ?: ClientsSnapshot()
                                    showMessage(context.getString(R.string.clients_cleared))
                                }
                            }
                        )
                    }

                    ServerTab.SETTINGS -> SettingsTabContent(
                        settings = settings,
                        status = status,
                        deviceHealth = deviceHealth,
                        tlsCertInfo = tlsCertInfo,
                        tlsBusy = tlsBusy,
                        batteryUnrestricted = batteryUnrestricted,
                        dataDir = context.filesDir.absolutePath,
                        backupBusy = backupBusy,
                        includeCredsInBackup = includeCredsInBackup,
                        onToggleIncludeCredsInBackup = { includeCredsInBackup = it },
                        onExportBackup = {
                            val stamp = SimpleDateFormat("yyyyMMdd", Locale.US).format(Date())
                            exportBackupLauncher.launch("atlas-server-backup-$stamp.json")
                        },
                        onRestoreBackup = {
                            restoreBackupLauncher.launch(arrayOf("application/json", "text/plain", "*/*"))
                        },
                        onSaveNetwork = { bindLan, port ->
                            scope.launch {
                                app.settings.updateNetwork(bindLan, port)
                                if (status.isRunning) {
                                    AtlasServerService.restart(context)
                                }
                                showMessage(context.getString(R.string.settings_network_saved))
                            }
                        },
                        onToggleAuth = { enabled ->
                            if (enabled && !settings.hasValidCredentials) {
                                showMessage(context.getString(R.string.settings_auth_need_creds))
                            } else {
                                scope.launch {
                                    app.settings.updateAuthEnabled(enabled)
                                    if (status.isRunning && settings.bindLan) {
                                        AtlasServerService.restart(context)
                                    }
                                }
                            }
                        },
                        onSaveCredentials = { user, pass, autoEnable ->
                            scope.launch {
                                app.settings.updateCredentials(
                                    username = user,
                                    password = pass,
                                    enableAuth = if (autoEnable) true else null
                                )
                                if (status.isRunning && settings.bindLan) {
                                    AtlasServerService.restart(context)
                                }
                                showMessage(context.getString(R.string.settings_auth_saved))
                            }
                        },
                        onToggleAuthRateLimit = { enabled ->
                            scope.launch {
                                app.settings.updateAuthRateLimit(enabled)
                                if (status.isRunning && settings.bindLan && settings.effectiveAuthActive) {
                                    AtlasServerService.restart(context)
                                }
                            }
                        },
                        onSaveAllowlist = { allowlist ->
                            scope.launch {
                                app.settings.updateLanIpAllowlist(allowlist)
                                if (status.isRunning && settings.bindLan) {
                                    AtlasServerService.restart(context)
                                }
                                showMessage(context.getString(R.string.settings_allowlist_saved))
                            }
                        },
                        onToggleAdminToken = { enabled ->
                            if (enabled && !settings.hasValidAdminToken) {
                                showMessage(context.getString(R.string.settings_admin_token_need_value))
                            } else {
                                scope.launch {
                                    app.settings.updateAdminTokenEnabled(enabled)
                                    if (status.isRunning && settings.bindLan) {
                                        AtlasServerService.restart(context)
                                    }
                                }
                            }
                        },
                        onSaveAdminToken = { token, autoEnable ->
                            scope.launch {
                                val nextEnabled = if (autoEnable) true else settings.adminTokenEnabled
                                app.settings.updateAdminToken(nextEnabled, token)
                                if (status.isRunning && settings.bindLan) {
                                    AtlasServerService.restart(context)
                                }
                                showMessage(context.getString(R.string.settings_admin_token_saved))
                            }
                        },
                        onSaveMdns = { enabled, name ->
                            scope.launch {
                                app.settings.updateMdns(enabled, name)
                                if (status.isRunning && settings.bindLan) {
                                    AtlasServerService.start(context)
                                }
                                showMessage(context.getString(R.string.settings_mdns_saved))
                            }
                        },
                        onToggleTls = { enabled ->
                            scope.launch {
                                app.settings.updateTlsEnabled(enabled)
                                if (status.isRunning) {
                                    AtlasServerService.restart(context)
                                }
                                delay(400L)
                                tlsCertInfo = withContext(Dispatchers.IO) {
                                    AtlasServerService.getTlsCertInfo(context)
                                }
                            }
                        },
                        onRegenerateTlsCert = {
                            scope.launch {
                                tlsBusy = true
                                try {
                                    val extraIps = addresses
                                        .map { it.ip }
                                        .filter { it != "127.0.0.1" }
                                        .joinToString(",")
                                    tlsCertInfo = withContext(Dispatchers.IO) {
                                        AtlasServerService.regenerateTlsCert(context, extraIps)
                                    }
                                    if (status.isRunning && settings.tlsEnabled) {
                                        AtlasServerService.restart(context)
                                    }
                                    showMessage(context.getString(R.string.settings_tls_regenerated))
                                } catch (e: Exception) {
                                    showMessage(context.getString(R.string.settings_tls_failed, e.message ?: "error"))
                                } finally {
                                    tlsBusy = false
                                }
                            }
                        },
                        onExportTlsCert = {
                            exportTlsCertLauncher.launch("atlas-server.crt")
                        },
                        onImportTlsCert = {
                            importTlsCertLauncher.launch(arrayOf("*/*"))
                        },
                        onUpdateThermalGuard = { enabled, maxTemp ->
                            scope.launch { app.settings.updateThermalGuard(enabled, maxTemp) }
                        },
                        onUpdateLowBatteryGuard = { enabled, minBatt ->
                            scope.launch { app.settings.updateLowBatteryGuard(enabled, minBatt) }
                        },
                        onResetRecoveryStats = {
                            scope.launch {
                                val cleared = app.settings.resetRecoveryStats()
                                AtlasServerService.publishDeviceHealth(context, cleared)
                                showMessage(context.getString(R.string.settings_recovery_reset_done))
                            }
                        },
                        onToggleAutoStart = { enabled ->
                            scope.launch { app.settings.updateAutoStartOnLaunch(enabled) }
                        },
                        onToggleBoot = { enabled ->
                            scope.launch { app.settings.updateStartOnBoot(enabled) }
                        },
                        onToggleKeepAwake = { enabled ->
                            scope.launch {
                                app.settings.updateKeepAwake(enabled)
                                if (status.isRunning) {
                                    AtlasServerService.start(context)
                                }
                            }
                        },
                        onOpenBatterySettings = {
                            val opened = openBatterySettings(context)
                            if (!opened) {
                                showMessage(context.getString(R.string.settings_unavailable))
                            }
                        },
                        onSelectTheme = { mode ->
                            scope.launch { app.settings.updateThemeMode(mode) }
                        },
                        onSelectPalette = { palette ->
                            scope.launch { app.settings.updateColorPalette(palette) }
                        },
                        onCopyText = { label, value -> copyToClipboard(label, value) },
                        onNotify = ::showMessage
                    )

                    ServerTab.LOGS -> LogsTabContent(
                        logsText = logsText,
                        onCopyLogs = { textToCopy ->
                            if (textToCopy.isNotBlank()) {
                                copyToClipboard(
                                    label = "Atlas Server Logs",
                                    text = textToCopy,
                                    feedback = context.getString(R.string.logs_copied)
                                )
                            }
                        },
                        onExportLogs = { textToExport ->
                            if (textToExport.isNotBlank()) {
                                pendingExportLogs = textToExport
                                val stamp = SimpleDateFormat("yyyyMMdd-HHmm", Locale.US).format(Date())
                                exportLogsLauncher.launch("atlas-server-logs-$stamp.log")
                            }
                        },
                        onClearLogs = {
                            AtlasServerService.clearLogs()
                            logsText = ""
                            showMessage(context.getString(R.string.logs_cleared))
                        }
                    )
                }
            }
        }
    }

    if (channelSearchOpen) {
        ChannelPickerDialog(
            entries = channelSearchEntries,
            query = channelSearchQuery,
            loading = channelSearchLoading,
            showAll = channelSearchAll,
            catalogTotal = catalogTotalChannels,
            onQueryChange = { channelSearchQuery = it },
            onToggleShowAll = { channelSearchAll = !channelSearchAll },
            onPick = { id ->
                channelSearchOpen = false
                sourcePickerChannel = id to ""
            },
            onDismiss = { channelSearchOpen = false }
        )
    }

    sourcePickerChannel?.let {
        ChannelSourcesDialog(
            channelName = sourcePickerName,
            sources = sourcePickerSources,
            loading = sourcePickerLoading,
            onSelect = { url ->
                scope.launch {
                    withContext(Dispatchers.IO) {
                        AtlasServerService.setChannelPreferredSource(context, sourcePickerId, url)
                    }
                    sourcePickerSources = sourcePickerSources.map { it.copy(pinned = it.url == url) }
                    sourcePickerChannel = null
                    showMessage(context.getString(R.string.channel_source_pinned))
                }
            },
            onClear = {
                scope.launch {
                    withContext(Dispatchers.IO) {
                        AtlasServerService.setChannelPreferredSource(context, sourcePickerId, "")
                    }
                    sourcePickerSources = sourcePickerSources.map { it.copy(pinned = false) }
                    sourcePickerChannel = null
                    showMessage(context.getString(R.string.channel_source_auto))
                }
            },
            onDismiss = { sourcePickerChannel = null }
        )
    }

    qrTarget?.let { (label, desc, url) ->
        QrCodeDialog(
            title = label,
            subtitle = desc,
            url = url,
            onCopy = { copyToClipboard(label, url) },
            onDismiss = { qrTarget = null }
        )
    }
}

@Composable
private fun TopHeaderBar(
    status: ServerStatus,
    isDark: Boolean,
    onToggleTheme: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val (pillLabel, pillColor) = when (status.phase) {
        ServerPhase.RUNNING -> stringResource(R.string.status_online) to colors.success
        ServerPhase.PAUSED -> stringResource(R.string.status_paused) to colors.gold
        ServerPhase.STARTING -> stringResource(R.string.status_starting) to colors.gold
        ServerPhase.STOPPING -> stringResource(R.string.status_stopping) to colors.gold
        ServerPhase.ERROR -> stringResource(R.string.status_error) to colors.error
        ServerPhase.STOPPED -> stringResource(R.string.status_stopped) to colors.textSecondary
    }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier.fillMaxWidth()
    ) {
        Image(
            painter = painterResource(id = R.drawable.atlas_logo),
            contentDescription = stringResource(R.string.app_name),
            contentScale = ContentScale.Crop,
            modifier = Modifier
                .size(38.dp)
                .clip(CircleShape)
        )
        Spacer(modifier = Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp)
            ) {
                Text(
                    text = "Atlas",
                    color = colors.textPrimary,
                    fontSize = 19.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1
                )
                Surface(
                    shape = AtlasShapes.Pill,
                    color = colors.accent.copy(alpha = 0.16f),
                    border = BorderStroke(1.dp, colors.accent.copy(alpha = 0.4f))
                ) {
                    Text(
                        text = stringResource(R.string.server_badge),
                        color = colors.accent,
                        fontSize = 9.sp,
                        fontWeight = FontWeight.Bold,
                        letterSpacing = 0.8.sp,
                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
                    )
                }
            }
            Text(
                text = "v${BuildConfig.VERSION_NAME}",
                color = colors.textSecondary,
                fontSize = 11.sp
            )
        }
        StatusBadge(label = pillLabel, tint = pillColor, dot = true)
        Spacer(modifier = Modifier.width(8.dp))
        SmallIconButton(
            icon = if (isDark) Icons.Rounded.LightMode else Icons.Rounded.DarkMode,
            contentDescription = stringResource(R.string.toggle_theme_cd),
            onClick = onToggleTheme
        )
    }
}

@Composable
private fun TabBar(
    activeTab: ServerTab,
    onSelectTab: (ServerTab) -> Unit
) {
    val colors = AtlasThemeTokens.colors
    Surface(
        shape = AtlasShapes.Card,
        color = colors.surface,
        border = BorderStroke(1.dp, colors.cardBorder),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(4.dp),
            modifier = Modifier
                .fillMaxWidth()
                .padding(5.dp)
        ) {
            CompactTabButton(
                label = stringResource(R.string.tab_status),
                icon = Icons.Rounded.Dns,
                selected = activeTab == ServerTab.STATUS,
                onClick = { onSelectTab(ServerTab.STATUS) },
                modifier = Modifier.weight(1f)
            )
            CompactTabButton(
                label = stringResource(R.string.tab_streams),
                icon = Icons.Rounded.LiveTv,
                selected = activeTab == ServerTab.STREAMS,
                onClick = { onSelectTab(ServerTab.STREAMS) },
                modifier = Modifier.weight(1f)
            )
            CompactTabButton(
                label = stringResource(R.string.tab_clients),
                icon = Icons.Rounded.Devices,
                selected = activeTab == ServerTab.CLIENTS,
                onClick = { onSelectTab(ServerTab.CLIENTS) },
                modifier = Modifier.weight(1f)
            )
            CompactTabButton(
                label = stringResource(R.string.tab_settings),
                icon = Icons.Rounded.Tune,
                selected = activeTab == ServerTab.SETTINGS,
                onClick = { onSelectTab(ServerTab.SETTINGS) },
                modifier = Modifier.weight(1f)
            )
            CompactTabButton(
                label = stringResource(R.string.tab_logs),
                icon = Icons.Rounded.Terminal,
                selected = activeTab == ServerTab.LOGS,
                onClick = { onSelectTab(ServerTab.LOGS) },
                modifier = Modifier.weight(1f)
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun StatusTabContent(
    status: ServerStatus,
    settings: ServerSettings,
    health: ServerHealth?,
    deviceHealth: DeviceHealthState,
    refreshingHealth: Boolean,
    uptimeSeconds: Long,
    addresses: List<NetworkAddress>,
    selectedIp: String?,
    isTv: Boolean,
    onSelectIp: (String) -> Unit,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onRestart: () -> Unit,
    onRefresh: () -> Unit,
    onCopy: (String, String) -> Unit,
    onShowQr: (String, String, String) -> Unit,
    onShare: (String) -> Unit,
    onOpenBrowser: (String) -> Unit,
    onGoToAuthSettings: () -> Unit,
    onGoToStreams: () -> Unit,
    onGoToMedia: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val pulseTransition = rememberInfiniteTransition(label = "onlinePulse")
    val pulseAlpha by pulseTransition.animateFloat(
        initialValue = 0.25f,
        targetValue = 0.9f,
        animationSpec = infiniteRepeatable(
            animation = tween(1400),
            repeatMode = RepeatMode.Reverse
        ),
        label = "pulseAlpha"
    )

    val useHttps = if (status.isRunning || status.isBusy) status.tlsActive else settings.tlsEnabled
    val activeAddr = addresses.firstOrNull { it.ip == selectedIp } ?: addresses.firstOrNull()
    val activeBaseUrl = activeAddr?.urlFor(useHttps)
        ?: "${if (useHttps) "https" else "http"}://127.0.0.1:${settings.port}"
    val displayHost = if (status.isRunning || status.isBusy) status.host else settings.bindHost
    val displayPort = if (status.isRunning || status.isBusy) status.port else settings.port

    val indicatorColor = when (status.phase) {
        ServerPhase.RUNNING -> colors.success
        ServerPhase.PAUSED, ServerPhase.STARTING, ServerPhase.STOPPING -> colors.gold
        ServerPhase.ERROR -> colors.error
        ServerPhase.STOPPED -> colors.textSecondary
    }
    val heroTitle = when (status.phase) {
        ServerPhase.RUNNING -> stringResource(R.string.hero_running)
        ServerPhase.PAUSED -> stringResource(R.string.hero_paused)
        ServerPhase.STARTING -> stringResource(R.string.hero_starting)
        ServerPhase.STOPPING -> stringResource(R.string.hero_stopping)
        ServerPhase.ERROR -> stringResource(R.string.hero_error)
        ServerPhase.STOPPED -> stringResource(R.string.hero_stopped)
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(14.dp),
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(bottom = 20.dp)
    ) {
        // 1. Hero Server Control Card
        ServerCard(
            borderColor = when (status.phase) {
                ServerPhase.RUNNING -> colors.success.copy(alpha = 0.45f)
                ServerPhase.ERROR -> colors.error.copy(alpha = 0.55f)
                else -> colors.cardBorder
            },
            borderWidth = if (status.isRunning || status.phase == ServerPhase.ERROR) 1.5.dp else 1.dp
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier.size(44.dp)
                ) {
                    if (status.isRunning) {
                        Box(
                            modifier = Modifier
                                .size(44.dp)
                                .clip(CircleShape)
                                .background(colors.success.copy(alpha = 0.18f * pulseAlpha))
                        )
                    }
                    Box(
                        contentAlignment = Alignment.Center,
                        modifier = Modifier
                            .size(30.dp)
                            .clip(CircleShape)
                            .background(indicatorColor.copy(alpha = 0.18f))
                    ) {
                        if (status.isBusy) {
                            CircularProgressIndicator(
                                color = indicatorColor,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(16.dp)
                            )
                        } else {
                            Box(
                                modifier = Modifier
                                    .size(12.dp)
                                    .clip(CircleShape)
                                    .background(indicatorColor)
                            )
                        }
                    }
                }
                Spacer(modifier = Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = heroTitle,
                        color = colors.textPrimary,
                        fontSize = 19.sp,
                        fontWeight = FontWeight.Bold
                    )
                    Text(
                        text = "$displayHost:$displayPort",
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        fontFamily = FontFamily.Monospace
                    )
                }
            }

            Spacer(modifier = Modifier.height(12.dp))

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                val lanBound = if (status.isRunning) status.isLanBound else settings.bindLan
                val authActive = if (status.isRunning) status.authActive else settings.effectiveAuthActive
                when {
                    !lanBound -> StatusBadge(
                        label = stringResource(R.string.badge_local_only),
                        tint = colors.sky,
                        icon = Icons.Rounded.Computer
                    )
                    authActive -> StatusBadge(
                        label = stringResource(R.string.badge_auth_on),
                        tint = colors.success,
                        icon = Icons.Rounded.Lock
                    )
                    else -> StatusBadge(
                        label = stringResource(R.string.badge_open_lan),
                        tint = colors.gold,
                        icon = Icons.Rounded.LockOpen
                    )
                }
                if (status.isRunning) {
                    StatusBadge(
                        label = stringResource(R.string.badge_uptime, formatUptime(uptimeSeconds)),
                        tint = colors.sky
                    )
                    if (status.keepAwakeActive) {
                        StatusBadge(
                            label = stringResource(R.string.badge_awake),
                            tint = colors.accent,
                            icon = Icons.Rounded.Shield
                        )
                    }
                    if (status.tlsActive) {
                        StatusBadge(
                            label = stringResource(R.string.badge_https),
                            tint = colors.success,
                            icon = Icons.Rounded.Lock
                        )
                    }
                    if (status.adminTokenActive) {
                        StatusBadge(
                            label = stringResource(R.string.badge_admin_token),
                            tint = colors.sky,
                            icon = Icons.Rounded.VpnKey
                        )
                    }
                    if (status.mdnsRegisteredName.isNotBlank()) {
                        StatusBadge(
                            label = stringResource(R.string.badge_mdns, status.mdnsRegisteredName),
                            tint = colors.textSecondary,
                            icon = Icons.Rounded.Router
                        )
                    }
                }
            }

            if (status.isPaused && status.guardPauseReason != null) {
                Spacer(modifier = Modifier.height(12.dp))
                Surface(
                    shape = AtlasShapes.Control,
                    color = colors.gold.copy(alpha = 0.14f),
                    border = BorderStroke(1.dp, colors.gold.copy(alpha = 0.45f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.padding(12.dp)
                    ) {
                        Icon(
                            imageVector = if (status.guardPauseReason == GuardPauseReason.OVERHEAT) {
                                Icons.Rounded.Thermostat
                            } else {
                                Icons.Rounded.BatteryChargingFull
                            },
                            contentDescription = null,
                            tint = colors.gold,
                            modifier = Modifier.size(18.dp)
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = stringResource(
                                if (status.guardPauseReason == GuardPauseReason.OVERHEAT) {
                                    R.string.guard_banner_thermal
                                } else {
                                    R.string.guard_banner_battery
                                }
                            ),
                            color = colors.textPrimary,
                            fontSize = 12.sp,
                            lineHeight = 16.sp
                        )
                    }
                }
            }

            if (status.error != null) {
                Spacer(modifier = Modifier.height(12.dp))
                Surface(
                    shape = AtlasShapes.Control,
                    color = colors.error.copy(alpha = 0.12f),
                    border = BorderStroke(1.dp, colors.error.copy(alpha = 0.35f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.padding(12.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.ErrorOutline,
                            contentDescription = null,
                            tint = colors.error,
                            modifier = Modifier.size(18.dp)
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = status.error,
                            color = colors.error,
                            fontSize = 12.sp,
                            lineHeight = 16.sp
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.height(16.dp))

            Row(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                if (status.isRunning) {
                    ActionPillButton(
                        text = stringResource(R.string.action_stop),
                        icon = Icons.Rounded.Stop,
                        variant = ButtonVariant.DANGER,
                        enabled = !status.isBusy,
                        onClick = onStop,
                        modifier = Modifier.weight(1f)
                    )
                    ActionPillButton(
                        text = stringResource(R.string.action_restart),
                        icon = Icons.Rounded.RestartAlt,
                        variant = ButtonVariant.SECONDARY,
                        enabled = !status.isBusy,
                        onClick = onRestart,
                        modifier = Modifier.weight(1f)
                    )
                } else if (status.isPaused) {
                    ActionPillButton(
                        text = stringResource(R.string.action_resume_now),
                        icon = Icons.Rounded.PlayArrow,
                        variant = ButtonVariant.PRIMARY,
                        enabled = !status.isBusy,
                        onClick = onStart,
                        modifier = Modifier.weight(1.4f)
                    )
                    ActionPillButton(
                        text = stringResource(R.string.action_stop),
                        icon = Icons.Rounded.Stop,
                        variant = ButtonVariant.DANGER,
                        enabled = !status.isBusy,
                        onClick = onStop,
                        modifier = Modifier.weight(0.8f)
                    )
                } else {
                    ActionPillButton(
                        text = stringResource(R.string.action_start),
                        icon = Icons.Rounded.PlayArrow,
                        variant = ButtonVariant.PRIMARY,
                        enabled = !status.isBusy,
                        onClick = onStart,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            }
        }

        // 2. Engine Health / Stats Card
        ServerCard {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                Text(
                    text = stringResource(R.string.stats_title),
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.weight(1f)
                )
                if (refreshingHealth) {
                    CircularProgressIndicator(
                        color = colors.accent,
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(18.dp)
                    )
                } else {
                    SmallIconButton(
                        icon = Icons.Rounded.Refresh,
                        contentDescription = stringResource(R.string.action_refresh),
                        enabled = status.isRunning,
                        onClick = onRefresh,
                        size = 32.dp
                    )
                }
            }

            Spacer(modifier = Modifier.height(12.dp))

            Row(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                StatTile(
                    label = stringResource(R.string.stat_providers),
                    value = if (status.isRunning && health != null) health.providerCount.toString() else "—",
                    accent = colors.accent,
                    modifier = Modifier.weight(1f)
                )
                StatTile(
                    label = stringResource(R.string.stat_live_channels),
                    value = if (status.isRunning && health != null) health.liveChannelsCount.toString() else "—",
                    accent = colors.sky,
                    modifier = Modifier.weight(1f)
                )
                StatTile(
                    label = stringResource(R.string.stat_library),
                    value = if (status.isRunning && health != null) health.libraryCount.toString() else "—",
                    accent = colors.success,
                    modifier = Modifier.weight(1f)
                )
            }

            if (!status.isRunning) {
                Spacer(modifier = Modifier.height(8.dp))
                Text(
                    text = stringResource(R.string.stats_offline),
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
            } else if (health == null) {
                Spacer(modifier = Modifier.height(8.dp))
                Text(
                    text = stringResource(R.string.stats_waiting),
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
            } else if (health.extraBackupsCount > 0 || health.extraChannelsCount > 0) {
                Spacer(modifier = Modifier.height(10.dp))
                Surface(
                    shape = AtlasShapes.Control,
                    color = colors.surfaceVariant.copy(alpha = 0.55f),
                    border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.7f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(AtlasShapes.Control)
                        .clickable(onClick = onGoToStreams)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.LiveTv,
                            contentDescription = null,
                            tint = colors.accent,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = stringResource(
                                R.string.stats_extra_summary,
                                health.extraBackupsCount,
                                health.extraChannelsCount
                            ),
                            color = colors.textPrimary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Text(
                            text = stringResource(R.string.stats_manage_streams),
                            color = colors.accent,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }

            if (status.isRunning && health != null) {
                Spacer(modifier = Modifier.height(8.dp))
                Surface(
                    shape = AtlasShapes.Control,
                    color = colors.surfaceVariant.copy(alpha = 0.45f),
                    border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.6f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(AtlasShapes.Control)
                        .clickable(onClick = onGoToMedia)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.LibraryMusic,
                            contentDescription = null,
                            tint = colors.sky,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = stringResource(
                                R.string.stats_media_radio_summary,
                                health.localMediaCount,
                                health.radioStationsCount
                            ),
                            color = colors.textPrimary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Text(
                            text = stringResource(R.string.stats_open_media),
                            color = colors.sky,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }

            // Compact device health & crash recovery chips
            val showTemp = deviceHealth.batteryTempC > 0f
            val showBatt = deviceHealth.hasBattery && deviceHealth.batteryPercent >= 0
            if (showBatt || showTemp || deviceHealth.recovery.crashRecoveryCount > 0) {
                Spacer(modifier = Modifier.height(10.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (showBatt) {
                        StatusBadge(
                            label = stringResource(
                                if (deviceHealth.isCharging) R.string.health_chip_charging else R.string.health_chip_battery,
                                deviceHealth.batteryPercent
                            ),
                            tint = when {
                                deviceHealth.isCharging -> colors.success
                                deviceHealth.batteryPercent <= settings.minBatteryPercent -> colors.error
                                else -> colors.textSecondary
                            },
                            icon = Icons.Rounded.BatteryChargingFull
                        )
                    } else if (deviceHealth.isCharging) {
                        StatusBadge(
                            label = stringResource(R.string.health_chip_ac),
                            tint = colors.success,
                            icon = Icons.Rounded.BatteryChargingFull
                        )
                    }
                    if (showTemp) {
                        StatusBadge(
                            label = stringResource(R.string.health_chip_temp, deviceHealth.batteryTempC),
                            tint = when {
                                deviceHealth.thermalLevel.severity >= ThermalLevel.SEVERE.severity -> colors.error
                                deviceHealth.thermalLevel == ThermalLevel.MODERATE -> colors.gold
                                else -> colors.textSecondary
                            },
                            icon = Icons.Rounded.Thermostat
                        )
                    }
                    if (deviceHealth.recovery.crashRecoveryCount > 0) {
                        StatusBadge(
                            label = stringResource(R.string.health_chip_recoveries, deviceHealth.recovery.crashRecoveryCount),
                            tint = colors.gold,
                            icon = Icons.Rounded.RestartAlt
                        )
                    }
                }
            }
        }

        // 3. Addresses & Endpoints Card
        ServerCard {
            Text(
                text = stringResource(R.string.endpoints_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = stringResource(
                    if (status.isRunning) R.string.endpoints_subtitle_running
                    else R.string.endpoints_subtitle_stopped
                ),
                color = colors.textSecondary,
                fontSize = 12.sp
            )

            if (status.isRunning && status.isLanBound && !status.authActive) {
                Spacer(modifier = Modifier.height(10.dp))
                Surface(
                    shape = AtlasShapes.Control,
                    color = colors.gold.copy(alpha = 0.11f),
                    border = BorderStroke(1.dp, colors.gold.copy(alpha = 0.34f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 9.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.WarningAmber,
                            contentDescription = null,
                            tint = colors.gold,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = stringResource(R.string.open_lan_tip),
                            color = colors.textPrimary,
                            fontSize = 11.sp,
                            lineHeight = 15.sp,
                            modifier = Modifier.weight(1f)
                        )
                        SelectableChip(
                            label = stringResource(R.string.configure_auth_action),
                            selected = false,
                            onClick = onGoToAuthSettings
                        )
                    }
                }
            }

            if (addresses.isNotEmpty()) {
                Spacer(modifier = Modifier.height(12.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    addresses.forEach { addr ->
                        val kindLabel = networkKindLabel(addr.kind)
                        SelectableChip(
                            label = "$kindLabel • ${addr.ip}",
                            icon = networkKindIcon(addr.kind),
                            selected = addr.ip == activeAddr?.ip,
                            onClick = { onSelectIp(addr.ip) }
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.height(12.dp))

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .alpha(if (status.isRunning) 1f else 0.6f)
            ) {
                SERVER_ENDPOINTS.forEachIndexed { index, item ->
                    val fullUrl = activeBaseUrl + item.path
                    val title = stringResource(item.titleRes)
                    if (index > 0) {
                        HorizontalDivider(
                            color = colors.cardBorder.copy(alpha = 0.5f),
                            thickness = 0.75.dp,
                            modifier = Modifier.padding(vertical = 8.dp)
                        )
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = title,
                                color = colors.textPrimary,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Text(
                                text = fullUrl,
                                color = colors.sky,
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Text(
                                text = stringResource(item.descRes),
                                color = colors.textSecondary,
                                fontSize = 11.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        val descText = stringResource(item.descRes)
                        SmallIconButton(
                            icon = Icons.Rounded.QrCode2,
                            contentDescription = stringResource(R.string.action_show_qr),
                            onClick = { onShowQr(title, descText, fullUrl) },
                            size = 34.dp
                        )
                        if (item.shareable && !isTv) {
                            SmallIconButton(
                                icon = Icons.Rounded.Share,
                                contentDescription = stringResource(R.string.action_share),
                                onClick = { onShare(fullUrl) },
                                size = 34.dp
                            )
                        }
                        if (item.openable && status.isRunning) {
                            SmallIconButton(
                                icon = Icons.Rounded.OpenInBrowser,
                                contentDescription = stringResource(R.string.action_open),
                                onClick = { onOpenBrowser(fullUrl) },
                                size = 34.dp
                            )
                        }
                        SmallIconButton(
                            icon = Icons.Rounded.ContentCopy,
                            contentDescription = stringResource(R.string.action_copy),
                            onClick = { onCopy(title, fullUrl) },
                            size = 34.dp
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun StatTile(
    label: String,
    value: String,
    accent: Color,
    modifier: Modifier = Modifier
) {
    val colors = AtlasThemeTokens.colors
    Surface(
        shape = AtlasShapes.Tile,
        color = colors.surfaceVariant.copy(alpha = 0.55f),
        border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.7f)),
        modifier = modifier
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 12.dp)
        ) {
            Text(
                text = value,
                color = accent,
                fontSize = 22.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1
            )
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = label,
                color = colors.textSecondary,
                fontSize = 11.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SettingsTabContent(
    settings: ServerSettings,
    status: ServerStatus,
    deviceHealth: DeviceHealthState,
    tlsCertInfo: TlsCertInfo,
    tlsBusy: Boolean,
    batteryUnrestricted: Boolean,
    dataDir: String,
    backupBusy: Boolean,
    includeCredsInBackup: Boolean,
    onToggleIncludeCredsInBackup: (Boolean) -> Unit,
    onExportBackup: () -> Unit,
    onRestoreBackup: () -> Unit,
    onSaveNetwork: (Boolean, Int) -> Unit,
    onToggleAuth: (Boolean) -> Unit,
    onSaveCredentials: (String, String, Boolean) -> Unit,
    onToggleAuthRateLimit: (Boolean) -> Unit,
    onSaveAllowlist: (String) -> Unit,
    onToggleAdminToken: (Boolean) -> Unit,
    onSaveAdminToken: (String, Boolean) -> Unit,
    onSaveMdns: (Boolean, String) -> Unit,
    onToggleTls: (Boolean) -> Unit,
    onRegenerateTlsCert: () -> Unit,
    onExportTlsCert: () -> Unit,
    onImportTlsCert: () -> Unit,
    onUpdateThermalGuard: (Boolean, Int) -> Unit,
    onUpdateLowBatteryGuard: (Boolean, Int) -> Unit,
    onResetRecoveryStats: () -> Unit,
    onToggleAutoStart: (Boolean) -> Unit,
    onToggleBoot: (Boolean) -> Unit,
    onToggleKeepAwake: (Boolean) -> Unit,
    onOpenBatterySettings: () -> Unit,
    onSelectTheme: (String) -> Unit,
    onSelectPalette: (String) -> Unit,
    onCopyText: (String, String) -> Unit,
    onNotify: (String) -> Unit
) {
    val context = LocalContext.current
    val colors = AtlasThemeTokens.colors

    var bindLanDraft by remember(settings.bindLan) { mutableStateOf(settings.bindLan) }
    var portInput by remember(settings.port) { mutableStateOf(settings.port.toString()) }
    var usernameInput by remember(settings.lanUsername) { mutableStateOf(settings.lanUsername) }
    var passwordInput by remember(settings.lanPassword) { mutableStateOf(settings.lanPassword) }
    var showPassword by remember { mutableStateOf(false) }
    var allowlistInput by remember(settings.lanIpAllowlist) { mutableStateOf(settings.lanIpAllowlist) }
    var adminTokenInput by remember(settings.adminToken) { mutableStateOf(settings.adminToken) }
    var showAdminToken by remember { mutableStateOf(false) }
    var mdnsEnabledDraft by remember(settings.mdnsEnabled) { mutableStateOf(settings.mdnsEnabled) }
    var mdnsNameInput by remember(settings.mdnsServiceName) { mutableStateOf(settings.mdnsServiceName) }

    val badAllowlistToken = remember(allowlistInput) { validateIpAllowlist(allowlistInput) }
    val allowlistDirty = allowlistInput.trim() != settings.lanIpAllowlist.trim()
    val adminTokenValid = isValidAdminToken(adminTokenInput)
    val adminTokenDirty = adminTokenInput.trim() != settings.adminToken.trim()
    val mdnsDirty = mdnsEnabledDraft != settings.mdnsEnabled ||
        sanitizeMdnsServiceName(mdnsNameInput) != sanitizeMdnsServiceName(settings.mdnsServiceName)

    val parsedPort = parsePort(portInput)
    val portError = portInput.isNotBlank() && parsedPort == null
    val networkDirty = bindLanDraft != settings.bindLan || parsedPort != settings.port

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = colors.accent,
        unfocusedBorderColor = colors.cardBorder,
        focusedLabelColor = colors.accent,
        unfocusedLabelColor = colors.textSecondary,
        focusedTextColor = colors.textPrimary,
        unfocusedTextColor = colors.textPrimary,
        cursorColor = colors.accent,
        errorBorderColor = colors.error
    )

    Column(
        verticalArrangement = Arrangement.spacedBy(14.dp),
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(bottom = 20.dp)
    ) {
        // 1. Network
        ServerCard {
            Text(
                text = stringResource(R.string.settings_network_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(10.dp))

            SettingToggleRow(
                title = stringResource(R.string.settings_bind_lan_title),
                description = stringResource(R.string.settings_bind_lan_desc),
                checked = bindLanDraft,
                onCheckedChange = { bindLanDraft = it }
            )

            Spacer(modifier = Modifier.height(10.dp))

            OutlinedTextField(
                value = portInput,
                onValueChange = { raw ->
                    portInput = raw.filter { it.isDigit() }.take(5)
                },
                label = { Text(stringResource(R.string.settings_port_label)) },
                singleLine = true,
                isError = portError,
                supportingText = if (portError) {
                    { Text(stringResource(R.string.settings_port_invalid), color = colors.error) }
                } else null,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Number,
                    imeAction = ImeAction.Done
                ),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(12.dp))

            ActionPillButton(
                text = stringResource(R.string.action_save_apply),
                icon = Icons.Rounded.Save,
                variant = if (networkDirty && parsedPort != null) ButtonVariant.PRIMARY else ButtonVariant.SECONDARY,
                enabled = parsedPort != null && networkDirty && !status.isBusy,
                onClick = {
                    val port = parsedPort ?: return@ActionPillButton
                    onSaveNetwork(bindLanDraft, port)
                }
            )
        }

        // 2. Authentication
        ServerCard {
            Text(
                text = stringResource(R.string.settings_auth_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(10.dp))

            SettingToggleRow(
                title = stringResource(R.string.settings_auth_toggle_title),
                description = stringResource(R.string.settings_auth_toggle_desc),
                checked = settings.authEnabled,
                onCheckedChange = onToggleAuth
            )

            Spacer(modifier = Modifier.height(10.dp))

            OutlinedTextField(
                value = usernameInput,
                onValueChange = { usernameInput = it.take(64) },
                label = { Text(stringResource(R.string.settings_username_label)) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Ascii,
                    imeAction = ImeAction.Next
                ),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(8.dp))

            OutlinedTextField(
                value = passwordInput,
                onValueChange = { passwordInput = it.take(128) },
                label = { Text(stringResource(R.string.settings_password_label)) },
                singleLine = true,
                visualTransformation = if (showPassword) VisualTransformation.None else PasswordVisualTransformation(),
                trailingIcon = {
                    IconButton(onClick = { showPassword = !showPassword }) {
                        Icon(
                            imageVector = if (showPassword) Icons.Rounded.VisibilityOff else Icons.Rounded.Visibility,
                            contentDescription = stringResource(
                                if (showPassword) R.string.settings_hide_password
                                else R.string.settings_show_password
                            ),
                            tint = colors.textSecondary
                        )
                    }
                },
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Password,
                    imeAction = ImeAction.Done
                ),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(12.dp))

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(R.string.action_save_credentials),
                    icon = Icons.Rounded.Save,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !status.isBusy,
                    onClick = {
                        if (!isValidLanCredentials(usernameInput, passwordInput)) {
                            onNotify(context.getString(R.string.settings_auth_invalid))
                        } else {
                            onSaveCredentials(usernameInput.trim(), passwordInput, !settings.authEnabled)
                        }
                    }
                )
                ActionPillButton(
                    text = stringResource(R.string.action_generate),
                    icon = Icons.Rounded.VpnKey,
                    variant = ButtonVariant.SECONDARY,
                    onClick = {
                        passwordInput = generateSecurePassword(16)
                        if (usernameInput.isBlank()) {
                            usernameInput = "atlas"
                        }
                        showPassword = true
                        onNotify(context.getString(R.string.settings_password_generated))
                    }
                )
            }

            Spacer(modifier = Modifier.height(10.dp))
            Text(
                text = stringResource(R.string.settings_auth_note),
                color = colors.textSecondary,
                fontSize = 11.sp,
                lineHeight = 16.sp
            )

            Spacer(modifier = Modifier.height(14.dp))
            HorizontalDivider(color = colors.cardBorder.copy(alpha = 0.6f))
            Spacer(modifier = Modifier.height(12.dp))

            SettingToggleRow(
                title = stringResource(R.string.settings_rate_limit_title),
                description = stringResource(R.string.settings_rate_limit_desc),
                checked = settings.authRateLimitEnabled,
                onCheckedChange = onToggleAuthRateLimit
            )

            Spacer(modifier = Modifier.height(12.dp))

            OutlinedTextField(
                value = allowlistInput,
                onValueChange = { allowlistInput = it.take(512) },
                label = { Text(stringResource(R.string.settings_allowlist_label)) },
                placeholder = { Text(stringResource(R.string.settings_allowlist_placeholder)) },
                isError = badAllowlistToken != null,
                supportingText = if (badAllowlistToken != null) {
                    {
                        Text(
                            text = stringResource(R.string.settings_allowlist_invalid, badAllowlistToken),
                            color = colors.error
                        )
                    }
                } else null,
                maxLines = 3,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Ascii,
                    imeAction = ImeAction.Done
                ),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(8.dp))

            val activeAllowTokens = remember(allowlistInput) {
                allowlistInput.split(',', ';', '\n', '\r', '\t', ' ')
                    .map { it.trim().lowercase(Locale.ROOT) }
                    .filter { it.isNotEmpty() }
                    .toSet()
            }
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                listOf(
                    "192.168.0.0/16" to "192.168.0.0/16",
                    "10.0.0.0/8" to "10.0.0.0/8",
                    "100.64.0.0/10" to "${stringResource(R.string.settings_allowlist_tailscale)} (100.64/10)"
                ).forEach { (cidr, label) ->
                    SelectableChip(
                        label = label,
                        selected = cidr in activeAllowTokens,
                        onClick = { allowlistInput = toggleAllowlistPreset(allowlistInput, cidr) }
                    )
                }
            }

            Spacer(modifier = Modifier.height(10.dp))

            ActionPillButton(
                text = stringResource(R.string.action_save_allowlist),
                icon = Icons.Rounded.Save,
                variant = if (allowlistDirty && badAllowlistToken == null) ButtonVariant.PRIMARY else ButtonVariant.SECONDARY,
                enabled = allowlistDirty && badAllowlistToken == null && !status.isBusy,
                onClick = { onSaveAllowlist(allowlistInput.trim()) }
            )

            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = stringResource(R.string.settings_allowlist_hint),
                color = colors.textSecondary,
                fontSize = 11.sp,
                lineHeight = 16.sp
            )

            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 12.dp)
            )

            // Read-Only vs Admin API Token
            SettingToggleRow(
                title = stringResource(R.string.settings_admin_token_title),
                description = stringResource(R.string.settings_admin_token_desc),
                checked = settings.adminTokenEnabled,
                onCheckedChange = onToggleAdminToken
            )
            Spacer(modifier = Modifier.height(8.dp))
            OutlinedTextField(
                value = adminTokenInput,
                onValueChange = { adminTokenInput = it.take(128) },
                label = { Text(stringResource(R.string.settings_admin_token_label)) },
                singleLine = true,
                isError = adminTokenInput.isNotBlank() && !adminTokenValid,
                visualTransformation = if (showAdminToken) {
                    VisualTransformation.None
                } else {
                    PasswordVisualTransformation()
                },
                trailingIcon = {
                    IconButton(onClick = { showAdminToken = !showAdminToken }) {
                        Icon(
                            imageVector = if (showAdminToken) Icons.Rounded.VisibilityOff else Icons.Rounded.Visibility,
                            contentDescription = null,
                            tint = colors.textSecondary
                        )
                    }
                },
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(8.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(R.string.settings_admin_token_generate),
                    icon = Icons.Rounded.VpnKey,
                    variant = ButtonVariant.SECONDARY,
                    onClick = {
                        adminTokenInput = generateSecurePassword(24)
                        showAdminToken = true
                    }
                )
                ActionPillButton(
                    text = stringResource(R.string.action_copy),
                    icon = Icons.Rounded.ContentCopy,
                    variant = ButtonVariant.SECONDARY,
                    enabled = adminTokenInput.isNotBlank(),
                    onClick = {
                        onCopyText("X-Atlas-Token", adminTokenInput.trim())
                    }
                )
                ActionPillButton(
                    text = stringResource(R.string.settings_admin_token_save),
                    icon = Icons.Rounded.Save,
                    variant = if (adminTokenDirty && adminTokenValid) ButtonVariant.PRIMARY else ButtonVariant.SECONDARY,
                    enabled = adminTokenDirty && (adminTokenInput.isBlank() || adminTokenValid) && !status.isBusy,
                    onClick = {
                        val trimmed = adminTokenInput.trim()
                        if (trimmed.isEmpty()) {
                            onSaveAdminToken("", false)
                        } else {
                            onSaveAdminToken(trimmed, !settings.adminTokenEnabled)
                        }
                    }
                )
            }
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = stringResource(R.string.settings_admin_token_hint),
                color = colors.textSecondary,
                fontSize = 11.sp,
                lineHeight = 16.sp
            )
        }

        // 2b. mDNS / Zeroconf Discovery
        ServerCard {
            Text(
                text = stringResource(R.string.settings_mdns_card_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(10.dp))
            SettingToggleRow(
                title = stringResource(R.string.settings_mdns_title),
                description = stringResource(R.string.settings_mdns_desc),
                checked = mdnsEnabledDraft,
                onCheckedChange = { mdnsEnabledDraft = it }
            )
            Spacer(modifier = Modifier.height(8.dp))
            OutlinedTextField(
                value = mdnsNameInput,
                onValueChange = { mdnsNameInput = it.take(63) },
                label = { Text(stringResource(R.string.settings_mdns_name_label)) },
                singleLine = true,
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(8.dp))
            ActionPillButton(
                text = stringResource(R.string.settings_mdns_save),
                icon = Icons.Rounded.Save,
                variant = if (mdnsDirty) ButtonVariant.PRIMARY else ButtonVariant.SECONDARY,
                enabled = mdnsDirty && !status.isBusy,
                onClick = {
                    val clean = sanitizeMdnsServiceName(mdnsNameInput)
                    mdnsNameInput = clean
                    onSaveMdns(mdnsEnabledDraft, clean)
                }
            )
        }

        // 2c. Optional HTTPS / TLS
        ServerCard {
            Text(
                text = stringResource(R.string.settings_tls_card_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(10.dp))
            SettingToggleRow(
                title = stringResource(R.string.settings_tls_title),
                description = stringResource(R.string.settings_tls_desc),
                checked = settings.tlsEnabled,
                onCheckedChange = onToggleTls
            )
            Spacer(modifier = Modifier.height(8.dp))
            Surface(
                shape = AtlasShapes.Control,
                color = colors.surfaceVariant.copy(alpha = 0.45f),
                border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.6f)),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.padding(10.dp)) {
                    if (!tlsCertInfo.exists) {
                        Text(
                            text = stringResource(R.string.settings_tls_cert_none),
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            lineHeight = 16.sp
                        )
                    } else {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = stringResource(
                                    if (tlsCertInfo.custom) R.string.settings_tls_cert_custom
                                    else R.string.settings_tls_cert_self
                                ),
                                color = colors.textPrimary,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier.weight(1f)
                            )
                            if (tlsCertInfo.expired) {
                                Text(
                                    text = stringResource(R.string.settings_tls_cert_expired),
                                    color = colors.error,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold
                                )
                            }
                        }
                        Spacer(modifier = Modifier.height(2.dp))
                        Text(
                            text = stringResource(
                                R.string.settings_tls_cert_meta,
                                tlsCertInfo.sans.size,
                                formatEpochDate(tlsCertInfo.notAfter)
                            ),
                            color = colors.textSecondary,
                            fontSize = 11.sp
                        )
                        if (tlsCertInfo.fingerprintSha256.isNotBlank()) {
                            Spacer(modifier = Modifier.height(4.dp))
                            Text(
                                text = "SHA-256: ${tlsCertInfo.fingerprintSha256}",
                                color = colors.sky,
                                fontSize = 10.sp,
                                fontFamily = FontFamily.Monospace,
                                lineHeight = 14.sp,
                                modifier = Modifier.clickable {
                                    onCopyText("TLS SHA-256", tlsCertInfo.fingerprintSha256)
                                }
                            )
                        }
                    }
                }
            }
            Spacer(modifier = Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(R.string.settings_tls_regen),
                    icon = Icons.Rounded.Refresh,
                    variant = ButtonVariant.SECONDARY,
                    enabled = !tlsBusy && !status.isBusy,
                    onClick = onRegenerateTlsCert
                )
                ActionPillButton(
                    text = stringResource(R.string.settings_tls_export),
                    icon = Icons.Rounded.Download,
                    variant = ButtonVariant.SECONDARY,
                    enabled = tlsCertInfo.exists && !tlsBusy,
                    onClick = onExportTlsCert
                )
                ActionPillButton(
                    text = stringResource(R.string.settings_tls_import),
                    icon = Icons.Rounded.UploadFile,
                    variant = ButtonVariant.SECONDARY,
                    enabled = !tlsBusy && !status.isBusy,
                    onClick = onImportTlsCert
                )
                if (tlsBusy) {
                    CircularProgressIndicator(
                        color = colors.accent,
                        strokeWidth = 2.dp,
                        modifier = Modifier
                            .size(18.dp)
                            .align(Alignment.CenterVertically)
                    )
                }
            }
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = stringResource(R.string.settings_tls_note),
                color = colors.textSecondary,
                fontSize = 11.sp,
                lineHeight = 16.sp
            )
        }

        // 3. Background & Power
        ServerCard {
            Text(
                text = stringResource(R.string.settings_power_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(10.dp))

            SettingToggleRow(
                title = stringResource(R.string.settings_autostart_title),
                description = stringResource(R.string.settings_autostart_desc),
                checked = settings.autoStartOnLaunch,
                onCheckedChange = onToggleAutoStart
            )
            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 4.dp)
            )
            SettingToggleRow(
                title = stringResource(R.string.settings_boot_title),
                description = stringResource(R.string.settings_boot_desc),
                checked = settings.startOnBoot,
                onCheckedChange = onToggleBoot
            )
            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 4.dp)
            )
            SettingToggleRow(
                title = stringResource(R.string.settings_wakelock_title),
                description = stringResource(R.string.settings_wakelock_desc),
                checked = settings.keepAwake,
                onCheckedChange = onToggleKeepAwake
            )
            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 8.dp)
            )

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Icon(
                    imageVector = Icons.Rounded.BatteryChargingFull,
                    contentDescription = null,
                    tint = if (batteryUnrestricted) colors.success else colors.gold,
                    modifier = Modifier.size(20.dp)
                )
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.settings_battery_title),
                        color = colors.textPrimary,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium
                    )
                    Text(
                        text = stringResource(
                            if (batteryUnrestricted) R.string.settings_battery_unrestricted
                            else R.string.settings_battery_optimized
                        ),
                        color = if (batteryUnrestricted) colors.success else colors.textSecondary,
                        fontSize = 12.sp
                    )
                }
                SelectableChip(
                    label = stringResource(R.string.settings_battery_open),
                    selected = false,
                    onClick = onOpenBatterySettings
                )
            }

            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 10.dp)
            )

            // Thermal Guard
            SettingToggleRow(
                title = stringResource(R.string.settings_thermal_guard_title),
                description = stringResource(R.string.settings_thermal_guard_desc),
                checked = settings.thermalGuardEnabled,
                onCheckedChange = { onUpdateThermalGuard(it, settings.maxBatteryTempC) }
            )
            if (settings.thermalGuardEnabled) {
                Spacer(modifier = Modifier.height(6.dp))
                Text(
                    text = stringResource(R.string.settings_thermal_limit),
                    color = colors.textSecondary,
                    fontSize = 11.sp
                )
                Spacer(modifier = Modifier.height(4.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    MAX_TEMP_OPTIONS.forEach { temp ->
                        SelectableChip(
                            label = "${temp}°C",
                            selected = settings.maxBatteryTempC == temp,
                            onClick = { onUpdateThermalGuard(true, temp) }
                        )
                    }
                }
            }

            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 8.dp)
            )

            // Low-Battery Guard
            SettingToggleRow(
                title = stringResource(R.string.settings_battery_guard_title),
                description = stringResource(R.string.settings_battery_guard_desc),
                checked = settings.lowBatteryGuardEnabled,
                onCheckedChange = { onUpdateLowBatteryGuard(it, settings.minBatteryPercent) }
            )
            if (settings.lowBatteryGuardEnabled) {
                Spacer(modifier = Modifier.height(6.dp))
                Text(
                    text = stringResource(R.string.settings_battery_limit),
                    color = colors.textSecondary,
                    fontSize = 11.sp
                )
                Spacer(modifier = Modifier.height(4.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    MIN_BATTERY_OPTIONS.forEach { pct ->
                        SelectableChip(
                            label = "$pct%",
                            selected = settings.minBatteryPercent == pct,
                            onClick = { onUpdateLowBatteryGuard(true, pct) }
                        )
                    }
                }
            }

            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 10.dp)
            )

            // Crash Recovery & Device Health Stats
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.settings_recovery_title),
                        color = colors.textPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Text(
                        text = stringResource(
                            R.string.settings_recovery_summary,
                            deviceHealth.recovery.totalStarts,
                            deviceHealth.recovery.crashRecoveryCount
                        ),
                        color = colors.textSecondary,
                        fontSize = 12.sp
                    )
                    val lastAt = deviceHealth.recovery.lastRecoveryAt
                    Text(
                        text = if (lastAt > 0L) {
                            stringResource(
                                R.string.settings_recovery_last,
                                formatEpochDateTime(lastAt),
                                deviceHealth.recovery.lastRecoveryReason.ifBlank { "restart" }
                            )
                        } else {
                            stringResource(R.string.settings_recovery_none)
                        },
                        color = colors.textSecondary,
                        fontSize = 11.sp
                    )
                }
                SelectableChip(
                    label = stringResource(R.string.settings_recovery_reset),
                    selected = false,
                    onClick = onResetRecoveryStats
                )
            }
        }

        // 4. Backup & Restore
        ServerCard {
            Text(
                text = stringResource(R.string.settings_backup_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = stringResource(R.string.settings_backup_subtitle),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 17.sp
            )
            Spacer(modifier = Modifier.height(10.dp))
            SettingToggleRow(
                title = stringResource(R.string.settings_backup_include_creds),
                description = stringResource(R.string.settings_backup_include_creds_warn),
                checked = includeCredsInBackup,
                onCheckedChange = onToggleIncludeCredsInBackup
            )
            Spacer(modifier = Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(if (backupBusy) R.string.settings_backup_working else R.string.settings_backup_export),
                    icon = Icons.Rounded.Download,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !backupBusy,
                    onClick = onExportBackup
                )
                ActionPillButton(
                    text = stringResource(R.string.settings_backup_restore),
                    icon = Icons.Rounded.UploadFile,
                    variant = ButtonVariant.SECONDARY,
                    enabled = !backupBusy,
                    onClick = onRestoreBackup
                )
                if (backupBusy) {
                    CircularProgressIndicator(
                        color = colors.accent,
                        strokeWidth = 2.dp,
                        modifier = Modifier
                            .size(18.dp)
                            .align(Alignment.CenterVertically)
                    )
                }
            }
        }

        // 5. Appearance & Info
        ServerCard {
            Text(
                text = stringResource(R.string.settings_appearance_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(10.dp))

            Text(
                text = stringResource(R.string.settings_theme_label),
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium
            )
            Spacer(modifier = Modifier.height(6.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                SelectableChip(
                    label = stringResource(R.string.settings_theme_dark),
                    icon = Icons.Rounded.DarkMode,
                    selected = settings.themeMode != "light",
                    onClick = { onSelectTheme("dark") }
                )
                SelectableChip(
                    label = stringResource(R.string.settings_theme_light),
                    icon = Icons.Rounded.LightMode,
                    selected = settings.themeMode == "light",
                    onClick = { onSelectTheme("light") }
                )
            }

            Spacer(modifier = Modifier.height(12.dp))
            Text(
                text = stringResource(R.string.settings_palette_label),
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium
            )
            Spacer(modifier = Modifier.height(6.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                SelectableChip(
                    label = stringResource(R.string.palette_coral),
                    swatchColor = Color(0xFFF59879),
                    selected = settings.colorPalette == "coral",
                    onClick = { onSelectPalette("coral") }
                )
                SelectableChip(
                    label = stringResource(R.string.palette_ocean),
                    swatchColor = Color(0xFF73B7FF),
                    selected = settings.colorPalette == "ocean",
                    onClick = { onSelectPalette("ocean") }
                )
                SelectableChip(
                    label = stringResource(R.string.palette_forest),
                    swatchColor = Color(0xFF72D6A0),
                    selected = settings.colorPalette == "forest",
                    onClick = { onSelectPalette("forest") }
                )
                SelectableChip(
                    label = stringResource(R.string.palette_violet),
                    swatchColor = Color(0xFFC2A0FF),
                    selected = settings.colorPalette == "violet",
                    onClick = { onSelectPalette("violet") }
                )
            }

            HorizontalDivider(
                color = colors.cardBorder.copy(alpha = 0.45f),
                thickness = 0.75.dp,
                modifier = Modifier.padding(vertical = 12.dp)
            )

            InfoRow(
                label = stringResource(R.string.settings_version),
                value = "${BuildConfig.VERSION_NAME} (${BuildConfig.APPLICATION_ID})"
            )
            Spacer(modifier = Modifier.height(6.dp))
            InfoRow(
                label = stringResource(R.string.settings_engine),
                value = stringResource(R.string.settings_engine_value)
            )
            Spacer(modifier = Modifier.height(8.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.settings_data_dir),
                        color = colors.textSecondary,
                        fontSize = 11.sp
                    )
                    Text(
                        text = dataDir,
                        color = colors.textPrimary,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                SmallIconButton(
                    icon = Icons.Rounded.ContentCopy,
                    contentDescription = stringResource(R.string.action_copy),
                    onClick = { onCopyText("Data Directory", dataDir) },
                    size = 32.dp
                )
            }
        }
    }
}

@Composable
private fun InfoRow(label: String, value: String) {
    val colors = AtlasThemeTokens.colors
    Row(
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier.fillMaxWidth()
    ) {
        Text(text = label, color = colors.textSecondary, fontSize = 12.sp)
        Spacer(modifier = Modifier.width(12.dp))
        Text(
            text = value,
            color = colors.textPrimary,
            fontSize = 12.sp,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun LogsTabContent(
    logsText: String,
    onCopyLogs: (String) -> Unit,
    onExportLogs: (String) -> Unit,
    onClearLogs: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    var autoScroll by remember { mutableStateOf(true) }
    var searchQuery by remember { mutableStateOf("") }
    var category by remember { mutableStateOf(LogFilterCategory.ALL) }
    val listState = rememberLazyListState()
    val horizontalScroll = rememberScrollState()

    val totalCount = remember(logsText) {
        if (logsText.isBlank()) 0 else logsText.split('\n').count { it.isNotEmpty() }
    }
    val filteredLines = remember(logsText, searchQuery, category) {
        filterServerLogLines(logsText, searchQuery, category)
    }
    val visibleText = remember(filteredLines) { filteredLines.joinToString("\n") }

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = colors.accent,
        unfocusedBorderColor = colors.cardBorder,
        focusedLabelColor = colors.accent,
        unfocusedLabelColor = colors.textSecondary,
        focusedTextColor = colors.textPrimary,
        unfocusedTextColor = colors.textPrimary,
        cursorColor = colors.accent
    )

    LaunchedEffect(filteredLines.size, autoScroll) {
        if (autoScroll && filteredLines.isNotEmpty()) {
            listState.scrollToItem(filteredLines.lastIndex)
        }
    }

    ServerCard(
        modifier = Modifier
            .fillMaxSize()
            .padding(bottom = 12.dp),
        contentPadding = PaddingValues(16.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = stringResource(R.string.logs_title),
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold
                )
                Spacer(modifier = Modifier.height(2.dp))
                Text(
                    text = stringResource(R.string.logs_subtitle),
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
            }
            if (totalCount > 0) {
                StatusBadge(
                    label = stringResource(R.string.logs_count_shown, filteredLines.size, totalCount),
                    tint = if (filteredLines.size < totalCount) colors.accent else colors.textSecondary
                )
            }
        }

        Spacer(modifier = Modifier.height(10.dp))

        OutlinedTextField(
            value = searchQuery,
            onValueChange = { searchQuery = it.take(120) },
            label = { Text(stringResource(R.string.logs_search_label)) },
            leadingIcon = {
                Icon(
                    imageVector = Icons.Rounded.Search,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(18.dp)
                )
            },
            trailingIcon = if (searchQuery.isNotEmpty()) {
                {
                    IconButton(onClick = { searchQuery = "" }) {
                        Icon(
                            imageVector = Icons.Rounded.Close,
                            contentDescription = stringResource(R.string.logs_clear_search_cd),
                            tint = colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
            } else null,
            singleLine = true,
            colors = fieldColors,
            modifier = Modifier.fillMaxWidth()
        )

        Spacer(modifier = Modifier.height(8.dp))

        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            listOf(
                LogFilterCategory.ALL to R.string.logs_filter_all,
                LogFilterCategory.ERROR to R.string.logs_filter_errors,
                LogFilterCategory.LIVE to R.string.logs_filter_live,
                LogFilterCategory.AUTH to R.string.logs_filter_auth,
                LogFilterCategory.SCHED to R.string.logs_filter_sched
            ).forEach { (cat, labelRes) ->
                SelectableChip(
                    label = stringResource(labelRes),
                    selected = category == cat,
                    onClick = { category = cat }
                )
            }
        }

        Spacer(modifier = Modifier.height(8.dp))

        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            SelectableChip(
                label = stringResource(R.string.logs_autoscroll),
                icon = Icons.Rounded.VerticalAlignBottom,
                selected = autoScroll,
                onClick = { autoScroll = !autoScroll }
            )
            SelectableChip(
                label = stringResource(R.string.action_copy_logs),
                icon = Icons.Rounded.ContentCopy,
                selected = false,
                onClick = { onCopyLogs(visibleText) }
            )
            SelectableChip(
                label = stringResource(R.string.logs_export),
                icon = Icons.Rounded.Download,
                selected = false,
                onClick = { onExportLogs(visibleText) }
            )
            SelectableChip(
                label = stringResource(R.string.action_clear),
                icon = Icons.Rounded.DeleteOutline,
                selected = false,
                onClick = onClearLogs
            )
        }

        Spacer(modifier = Modifier.height(10.dp))

        Surface(
            shape = AtlasShapes.Control,
            color = colors.terminalBackground,
            border = BorderStroke(1.dp, colors.terminalBorder),
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .heightIn(min = 200.dp)
        ) {
            if (totalCount == 0) {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(24.dp)
                ) {
                    Text(
                        text = stringResource(R.string.logs_empty),
                        color = Color(0xFF8396AE),
                        fontSize = 13.sp
                    )
                }
            } else if (filteredLines.isEmpty()) {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(24.dp)
                ) {
                    Text(
                        text = stringResource(R.string.logs_no_matches),
                        color = Color(0xFF8396AE),
                        fontSize = 13.sp
                    )
                }
            } else {
                SelectionContainer {
                    LazyColumn(
                        state = listState,
                        verticalArrangement = Arrangement.spacedBy(3.dp),
                        contentPadding = PaddingValues(12.dp),
                        modifier = Modifier
                            .fillMaxSize()
                            .horizontalScroll(horizontalScroll)
                    ) {
                        items(filteredLines) { line ->
                            Text(
                                text = line,
                                color = logLineColor(line),
                                fontSize = 11.sp,
                                lineHeight = 16.sp,
                                fontFamily = FontFamily.Monospace,
                                softWrap = false
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun logLineColor(line: String): Color = when {
    line.contains("[ERR]") || line.contains("[FATAL]") -> Color(0xFFF87171)
    line.contains("[WARN]") -> Color(0xFFFBBF24)
    line.contains("[SERVICE]") || line.contains("[SCHED]") -> Color(0xFFF59879)
    line.contains("[LIVE]") || line.contains("[EPG]") || line.contains("[HEALTH]") -> Color(0xFFF8B477)
    line.contains("[REQ]") -> Color(0xFF7DD3FC)
    line.contains("[WEBDAV]") -> Color(0xFFC4B5FD)
    line.contains("[AUTH]") -> Color(0xFF34D399)
    else -> Color(0xFFD5DFEB)
}

@Composable
private fun networkKindLabel(kind: NetworkKind): String = when (kind) {
    NetworkKind.WIFI -> stringResource(R.string.net_wifi)
    NetworkKind.TAILSCALE -> stringResource(R.string.net_tailscale)
    NetworkKind.ETHERNET -> stringResource(R.string.net_ethernet)
    NetworkKind.VPN -> stringResource(R.string.net_vpn)
    NetworkKind.OTHER -> stringResource(R.string.net_other)
    NetworkKind.LOCALHOST -> stringResource(R.string.net_localhost)
}

private fun networkKindIcon(kind: NetworkKind): ImageVector = when (kind) {
    NetworkKind.WIFI -> Icons.Rounded.Wifi
    NetworkKind.ETHERNET -> Icons.Rounded.Lan
    NetworkKind.TAILSCALE, NetworkKind.VPN -> Icons.Rounded.Shield
    NetworkKind.OTHER -> Icons.Rounded.Public
    NetworkKind.LOCALHOST -> Icons.Rounded.Computer
}

private fun isIgnoringBatteryOptimizations(context: Context): Boolean {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) return true
    val pm = context.getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return false
    return runCatching { pm.isIgnoringBatteryOptimizations(context.packageName) }.getOrDefault(false)
}

private fun openBatterySettings(context: Context): Boolean {
    val intents = listOf(
        Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS),
        Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
            data = Uri.fromParts("package", context.packageName, null)
        }
    )
    for (intent in intents) {
        if (runCatching { context.startActivity(intent) }.isSuccess) {
            return true
        }
    }
    return false
}

private fun openInBrowser(context: Context, url: String): Boolean =
    runCatching {
        context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
    }.isSuccess

private fun shareServerUrl(context: Context, url: String) {
    runCatching {
        val intent = Intent(Intent.ACTION_SEND).apply {
            type = "text/plain"
            putExtra(Intent.EXTRA_TEXT, context.getString(R.string.share_text, url))
        }
        context.startActivity(
            Intent.createChooser(intent, context.getString(R.string.share_chooser))
        )
    }
}

private fun resolveSafDisplayName(context: Context, uri: Uri): String {
    runCatching {
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
            if (cursor.moveToFirst()) {
                val idx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (idx >= 0) {
                    val name = cursor.getString(idx)
                    if (!name.isNullOrBlank()) return name
                }
            }
        }
    }
    return uri.lastPathSegment?.substringAfterLast('/')?.ifBlank { "media_file" } ?: "media_file"
}

private fun formatEpochDate(epochSec: Long): String {
    if (epochSec <= 0L) return "—"
    return SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date(epochSec * 1000L))
}

private fun formatEpochDateTime(epochSec: Long): String {
    if (epochSec <= 0L) return "—"
    return SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.US).format(Date(epochSec * 1000L))
}
