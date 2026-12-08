package app.atlas.server.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import androidx.core.app.NotificationCompat
import app.atlas.server.AtlasServerApp
import app.atlas.server.MainActivity
import app.atlas.server.R
import app.atlas.server.data.AtlasJson
import app.atlas.server.data.BackupRestoreSummary
import app.atlas.server.data.CatalogStats
import app.atlas.server.data.ChannelPrefsSummary
import app.atlas.server.data.EPGStatus
import app.atlas.server.data.ExtraSourcesConfig
import app.atlas.server.data.SchedulerStatus
import app.atlas.server.data.ServerPhase
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.ServerStatus
import app.atlas.server.data.StreamHealthSummary
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import mobile.Mobile
import java.io.File
import java.util.Locale

class AtlasServerService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val engineMutex = Mutex()
    private var wakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private var networkDebounceJob: Job? = null

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val action = intent?.action ?: ACTION_START

        if (action == ACTION_STOP) {
            scope.launch {
                engineMutex.withLock {
                    stopEngineLocked(nextPhase = ServerPhase.STOPPED, error = null)
                }
                stopForeground(STOP_FOREGROUND_REMOVE)
                stopSelf()
            }
            return START_NOT_STICKY
        }

        val current = _state.value
        val placeholderNotif = buildNotification(
            text = getString(R.string.notif_starting, current.host, current.port),
            showControls = false
        )
        startForegroundCompat(placeholderNotif)

        val forceRestart = action == ACTION_RESTART
        scope.launch {
            engineMutex.withLock {
                val settings = AtlasServerApp.instance.settings.getSettings()
                startOrRestartLocked(settings, forceRestart = forceRestart)
            }
        }

        return START_STICKY
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Handle OS foreground-service timeout callbacks cleanly to avoid RemoteServiceException
        // (specialUse removes Android 15's 6-hour dataSync limit, kept as defensive safety net).
        runCatching { Mobile.appendLog("Foreground service timeout reached; stopping server.") }
        scope.launch {
            engineMutex.withLock {
                stopEngineLocked(
                    nextPhase = ServerPhase.ERROR,
                    error = getString(R.string.err_timeout)
                )
            }
            postAlertNotification(getString(R.string.notif_timeout))
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf(startId)
        }
    }

    override fun onDestroy() {
        unregisterNetworkCallback()
        runCatching {
            if (Mobile.isRunning()) {
                Mobile.stopServer()
            }
        }
        releaseLocks()
        val prev = _state.value
        if (prev.phase != ServerPhase.ERROR) {
            _state.value = prev.copy(
                phase = ServerPhase.STOPPED,
                baseUrl = "",
                lanUrl = "",
                keepAwakeActive = false,
                error = null
            )
        }
        scope.cancel()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun startForegroundCompat(notification: Notification) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIF_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIF_ID, notification)
        }
    }

    private suspend fun startOrRestartLocked(settings: ServerSettings, forceRestart: Boolean) {
        val prev = _state.value
        val sameConfig = prev.phase == ServerPhase.RUNNING &&
            Mobile.isRunning() &&
            prev.host == settings.bindHost &&
            prev.port == settings.port &&
            prev.authActive == settings.effectiveAuthActive

        if (!forceRestart && sameConfig) {
            // Only update wake/wifi locks if that setting changed.
            applyLocks(settings.keepAwake)
            _state.value = prev.copy(keepAwakeActive = settings.keepAwake)
            updateRunningNotification(_state.value)
            return
        }

        _state.value = ServerStatus(
            phase = ServerPhase.STARTING,
            host = settings.bindHost,
            port = settings.port,
            authActive = settings.effectiveAuthActive,
            keepAwakeActive = false,
            error = null
        )
        notifyStatus(getString(R.string.notif_starting, settings.bindHost, settings.port), showControls = false)

        try {
            if (Mobile.isRunning()) {
                Mobile.appendLog("Restarting server with updated configuration...")
                Mobile.stopServer()
            }
            releaseLocks()

            val extraFile = File(filesDir, "extra_sources.json")
            if (extraFile.isFile) {
                val diskCfg = getExtraSourcesConfig(applicationContext)
                if (diskCfg != null && diskCfg != settings.toExtraSourcesConfig()) {
                    AtlasServerApp.instance.settings.replaceExtraSourcesConfig(diskCfg)
                }
            } else {
                syncExtraSources(applicationContext, settings.toExtraSourcesConfig())
            }

            Mobile.setLANSecurityConfig(
                settings.lanIpAllowlist.trim(),
                settings.authRateLimitEnabled
            )
            syncUiPrefs(
                themeMode = settings.themeMode,
                colorPalette = settings.colorPalette,
                language = Locale.getDefault().language
            )

            Mobile.startServerWithAuth(
                filesDir.absolutePath,
                settings.bindHost,
                settings.port.toLong(),
                settings.effectiveUsername,
                settings.effectivePassword
            )

            applyLocks(settings.keepAwake)
            registerNetworkCallback()

            val base = Mobile.getBaseURL().ifBlank { "http://127.0.0.1:${settings.port}" }
            val lan = if (settings.bindLan) Mobile.getLANURL() else ""
            val authNote = when {
                !settings.bindLan -> "localhost-only"
                settings.effectiveAuthActive && settings.lanIpAllowlist.isNotBlank() -> "LAN + Basic Auth + IP allowlist"
                settings.effectiveAuthActive -> "LAN + Basic Auth"
                settings.lanIpAllowlist.isNotBlank() -> "LAN + IP allowlist"
                else -> "LAN (open)"
            }
            Mobile.appendLog("Listening on ${settings.bindHost}:${settings.port} ($authNote)")

            val runningStatus = ServerStatus(
                phase = ServerPhase.RUNNING,
                host = settings.bindHost,
                port = settings.port,
                baseUrl = base,
                lanUrl = lan,
                authActive = settings.effectiveAuthActive,
                keepAwakeActive = settings.keepAwake,
                networkRevision = prev.networkRevision + 1L,
                error = null
            )
            _state.value = runningStatus
            updateRunningNotification(runningStatus)
            AtlasTileService.requestSync(applicationContext)
        } catch (e: Exception) {
            unregisterNetworkCallback()
            releaseLocks()
            val message = e.message?.takeIf { it.isNotBlank() } ?: getString(R.string.err_start_failed)
            runCatching { Mobile.appendLog("Start error: $message") }
            _state.value = ServerStatus(
                phase = ServerPhase.ERROR,
                host = settings.bindHost,
                port = settings.port,
                authActive = settings.effectiveAuthActive,
                keepAwakeActive = false,
                error = message
            )
            AtlasTileService.requestSync(applicationContext)
            postAlertNotification(getString(R.string.notif_error, message))
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
    }

    private fun stopEngineLocked(nextPhase: ServerPhase, error: String?) {
        val prev = _state.value
        _state.value = prev.copy(phase = ServerPhase.STOPPING, error = null)
        AtlasTileService.requestSync(applicationContext)
        unregisterNetworkCallback()
        runCatching {
            if (Mobile.isRunning()) {
                Mobile.stopServer()
            }
        }
        releaseLocks()
        _state.value = ServerStatus(
            phase = nextPhase,
            host = prev.host,
            port = prev.port,
            baseUrl = "",
            lanUrl = "",
            authActive = false,
            keepAwakeActive = false,
            networkRevision = prev.networkRevision,
            error = error
        )
        AtlasTileService.requestSync(applicationContext)
    }

    private fun registerNetworkCallback() {
        if (networkCallback != null) return
        val cm = getSystemService(CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) = scheduleNetworkRefresh()
            override fun onLost(network: Network) = scheduleNetworkRefresh()
            override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) =
                scheduleNetworkRefresh()
        }
        val request = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_RESTRICTED)
            .build()
        val ok = runCatching { cm.registerNetworkCallback(request, cb) }.isSuccess
        if (ok) {
            networkCallback = cb
        }
    }

    private fun unregisterNetworkCallback() {
        networkDebounceJob?.cancel()
        networkDebounceJob = null
        val cb = networkCallback ?: return
        networkCallback = null
        val cm = getSystemService(CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        runCatching { cm.unregisterNetworkCallback(cb) }
    }

    private fun scheduleNetworkRefresh() {
        networkDebounceJob?.cancel()
        networkDebounceJob = scope.launch {
            delay(600L)
            val current = _state.value
            if (!current.isRunning || !Mobile.isRunning()) return@launch
            val newLan = if (current.isLanBound) {
                runCatching { Mobile.getLANURL() }.getOrDefault("")
            } else {
                ""
            }
            val updated = current.copy(
                lanUrl = newLan,
                networkRevision = current.networkRevision + 1L
            )
            _state.value = updated
            if (current.isLanBound && newLan != current.lanUrl) {
                val label = newLan.ifBlank { current.baseUrl }
                runCatching { Mobile.appendLog("Network changed — updated URL: $label") }
                updateRunningNotification(updated)
                AtlasTileService.requestSync(applicationContext)
            }
        }
    }

    private fun applyLocks(enabled: Boolean) {
        if (!enabled) {
            releaseLocks()
            return
        }
        runCatching {
            if (wakeLock == null) {
                val pm = getSystemService(POWER_SERVICE) as? PowerManager
                wakeLock = pm?.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "AtlasServer:EngineWakeLock")
                    ?.apply { setReferenceCounted(false) }
            }
            if (wakeLock?.isHeld == false) {
                wakeLock?.acquire()
            }
        }
        runCatching {
            if (wifiLock == null) {
                val wm = applicationContext.getSystemService(WIFI_SERVICE) as? WifiManager
                val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                } else {
                    @Suppress("DEPRECATION")
                    WifiManager.WIFI_MODE_FULL_HIGH_PERF
                }
                wifiLock = wm?.createWifiLock(mode, "AtlasServer:EngineWifiLock")
                    ?.apply { setReferenceCounted(false) }
            }
            if (wifiLock?.isHeld == false) {
                wifiLock?.acquire()
            }
        }
    }

    private fun releaseLocks() {
        runCatching {
            if (wakeLock?.isHeld == true) wakeLock?.release()
        }
        wakeLock = null
        runCatching {
            if (wifiLock?.isHeld == true) wifiLock?.release()
        }
        wifiLock = null
    }

    private fun updateRunningNotification(status: ServerStatus) {
        val text = if (status.isLanBound && status.lanUrl.isNotBlank()) {
            getString(R.string.notif_running_lan, status.lanUrl)
        } else {
            getString(R.string.notif_running_local, status.baseUrl)
        }
        notifyStatus(text, showControls = true)
    }

    private fun notifyStatus(text: String, showControls: Boolean) {
        val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
        nm.notify(NOTIF_ID, buildNotification(text, showControls))
    }

    private fun postAlertNotification(text: String) {
        runCatching {
            val openIntent = PendingIntent.getActivity(
                this,
                10,
                Intent(this, MainActivity::class.java),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            )
            val notif = NotificationCompat.Builder(this, CHANNEL_ID)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(getString(R.string.notif_title))
                .setContentText(text)
                .setAutoCancel(true)
                .setContentIntent(openIntent)
                .build()
            val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
            nm.notify(ALERT_NOTIF_ID, notif)
        }
    }

    private fun buildNotification(text: String, showControls: Boolean): Notification {
        val openIntent = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val builder = NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(getString(R.string.notif_title))
            .setContentText(text)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(openIntent)

        if (showControls) {
            val restartIntent = PendingIntent.getService(
                this,
                1,
                Intent(this, AtlasServerService::class.java).apply { action = ACTION_RESTART },
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            )
            val stopIntent = PendingIntent.getService(
                this,
                2,
                Intent(this, AtlasServerService::class.java).apply { action = ACTION_STOP },
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            )
            builder
                .addAction(0, getString(R.string.notif_action_restart), restartIntent)
                .addAction(0, getString(R.string.notif_action_stop), stopIntent)
        }
        return builder.build()
    }

    companion object {
        const val CHANNEL_ID = "atlas_server_channel"
        private const val NOTIF_ID = 8085
        private const val ALERT_NOTIF_ID = 8086
        const val ACTION_START = "app.atlas.server.action.START_SERVER"
        const val ACTION_RESTART = "app.atlas.server.action.RESTART_SERVER"
        const val ACTION_STOP = "app.atlas.server.action.STOP_SERVER"

        private val _state = MutableStateFlow(ServerStatus())
        val state: StateFlow<ServerStatus> = _state

        fun createNotificationChannel(context: Context) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                val ch = NotificationChannel(
                    CHANNEL_ID,
                    context.getString(R.string.notif_channel_name),
                    NotificationManager.IMPORTANCE_LOW
                ).apply {
                    description = context.getString(R.string.notif_channel_desc)
                }
                val nm = context.getSystemService(NOTIFICATION_SERVICE) as NotificationManager
                nm.createNotificationChannel(ch)
            }
        }

        fun start(context: Context) {
            val intent = Intent(context, AtlasServerService::class.java).apply {
                action = ACTION_START
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        fun restart(context: Context) {
            val intent = Intent(context, AtlasServerService::class.java).apply {
                action = ACTION_RESTART
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        fun stop(context: Context) {
            val intent = Intent(context, AtlasServerService::class.java).apply {
                action = ACTION_STOP
            }
            val sent = runCatching { context.startService(intent) }.isSuccess
            if (!sent) {
                runCatching { context.stopService(Intent(context, AtlasServerService::class.java)) }
            }
        }

        fun isEngineRunning(): Boolean = runCatching { Mobile.isRunning() }.getOrDefault(false)

        fun getUptimeSeconds(): Long = runCatching { Mobile.getUptimeSeconds() }.getOrDefault(0L)

        fun getLogsSnapshot(): String = runCatching { Mobile.getLogs() }.getOrDefault("")

        fun clearLogs() {
            runCatching { Mobile.clearLogs() }
        }

        fun syncExtraSources(context: Context, config: ExtraSourcesConfig) {
            runCatching {
                val payload = AtlasJson.encodeToString(ExtraSourcesConfig.serializer(), config)
                Mobile.configureExtraSources(context.filesDir.absolutePath, payload)
            }
        }

        fun reloadLiveCatalog(context: Context): CatalogStats? = runCatching {
            val raw = Mobile.reloadLiveCatalog(context.filesDir.absolutePath)
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(CatalogStats.serializer(), raw)
        }.getOrNull()

        fun getExtraSourcesStats(): CatalogStats? = runCatching {
            val raw = Mobile.getExtraSourcesStats()
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(CatalogStats.serializer(), raw)
        }.getOrNull()

        fun getExtraSourcesConfig(context: Context): ExtraSourcesConfig? = runCatching {
            val raw = Mobile.getExtraSourcesConfig(context.filesDir.absolutePath)
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(ExtraSourcesConfig.serializer(), raw)
        }.getOrNull()

        fun startStreamHealthCheck(context: Context, force: Boolean = true): StreamHealthSummary? = runCatching {
            val raw = Mobile.startStreamHealthCheck(context.filesDir.absolutePath, force)
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(StreamHealthSummary.serializer(), raw)
        }.getOrNull()

        fun getStreamHealthSummary(): StreamHealthSummary? = runCatching {
            val raw = Mobile.getStreamHealthSummary()
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(StreamHealthSummary.serializer(), raw)
        }.getOrNull()

        fun refreshEpg(context: Context): EPGStatus? = runCatching {
            val raw = Mobile.refreshEPG(context.filesDir.absolutePath)
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(EPGStatus.serializer(), raw)
        }.getOrNull()

        fun getEpgStatus(): EPGStatus? = runCatching {
            val raw = Mobile.getEPGStatus()
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(EPGStatus.serializer(), raw)
        }.getOrNull()

        fun getSchedulerStatus(): SchedulerStatus? = runCatching {
            val raw = Mobile.getSchedulerStatus()
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(SchedulerStatus.serializer(), raw)
        }.getOrNull()

        fun getChannelPrefsSummary(context: Context): ChannelPrefsSummary? = runCatching {
            val raw = Mobile.getChannelPrefsSummary(context.filesDir.absolutePath)
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(ChannelPrefsSummary.serializer(), raw)
        }.getOrNull()

        fun exportBackupJson(context: Context): String =
            Mobile.exportBackupJSON(context.filesDir.absolutePath)

        fun importBackupJson(context: Context, bundleJson: String): BackupRestoreSummary {
            val raw = Mobile.importBackupJSON(context.filesDir.absolutePath, bundleJson)
            return if (raw.isBlank()) BackupRestoreSummary()
            else AtlasJson.decodeFromString(BackupRestoreSummary.serializer(), raw)
        }

        fun syncUiPrefs(themeMode: String, colorPalette: String, language: String) {
            runCatching {
                val normLang = if (language.lowercase(Locale.ROOT).startsWith("en")) "en" else "tr"
                Mobile.setUIPrefs(themeMode, colorPalette, normLang)
            }
        }
    }
}
