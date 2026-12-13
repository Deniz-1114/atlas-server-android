package app.atlas.server.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.wifi.WifiManager
import android.os.BatteryManager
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
import app.atlas.server.data.ChannelPref
import app.atlas.server.data.ChannelPrefsSummary
import app.atlas.server.data.ChannelPickerPage
import app.atlas.server.data.ChannelSources
import app.atlas.server.data.ClientsSnapshot
import app.atlas.server.data.CrashRecoveryStats
import app.atlas.server.data.DeviceHealthState
import app.atlas.server.data.EPGStatus
import app.atlas.server.data.ExtraSourcesConfig
import app.atlas.server.data.GuardDecision
import app.atlas.server.data.GuardPauseReason
import app.atlas.server.data.LocalMediaItem
import app.atlas.server.data.RadioStationItem
import app.atlas.server.data.SchedulerStatus
import app.atlas.server.data.ServerPhase
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.ServerStatus
import app.atlas.server.data.StreamHealthSummary
import app.atlas.server.data.ThermalLevel
import app.atlas.server.data.TlsCertInfo
import app.atlas.server.data.evaluateDeviceGuard
import app.atlas.server.data.isSupportedMediaFilename
import app.atlas.server.data.sanitizeLocalMediaFilename
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.builtins.ListSerializer
import mobile.Mobile
import java.io.File
import java.io.InputStream
import java.util.Locale

class AtlasServerService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val engineMutex = Mutex()
    private var wakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private var networkDebounceJob: Job? = null
    private var guardMonitorJob: Job? = null
    @Volatile
    private var guardSnoozeUntilMs: Long = 0L
    private lateinit var mdnsAdvertiser: AtlasMdnsAdvertiser

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel(this)
        mdnsAdvertiser = AtlasMdnsAdvertiser(this) { registeredLabel ->
            _state.update { cur ->
                if (cur.isRunning || registeredLabel.isEmpty()) {
                    cur.copy(mdnsRegisteredName = registeredLabel)
                } else {
                    cur
                }
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val isStickyRestart = intent == null
        val action = intent?.action ?: ACTION_START

        if (action == ACTION_STOP) {
            guardSnoozeUntilMs = 0L
            scope.launch {
                engineMutex.withLock {
                    stopGuardMonitor()
                    stopEngineLocked(nextPhase = ServerPhase.STOPPED, error = null)
                    runCatching { AtlasServerApp.instance.settings.recordCleanShutdown() }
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
        val manualResumeFromGuard = !isStickyRestart && current.isPaused
        if (manualResumeFromGuard) {
            guardSnoozeUntilMs = System.currentTimeMillis() + GUARD_MANUAL_SNOOZE_MS
            runCatching { Mobile.appendLog("[GUARD] Manual start override — pausing guard checks for 15 minutes.") }
        }
        scope.launch {
            engineMutex.withLock {
                val settings = AtlasServerApp.instance.settings.getSettings()
                startOrRestartLocked(
                    settings = settings,
                    forceRestart = forceRestart || manualResumeFromGuard,
                    isStickyRestart = isStickyRestart,
                    recordStats = true
                )
            }
        }

        return START_STICKY
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Handle OS foreground-service timeout callbacks cleanly to avoid RemoteServiceException
        // (specialUse removes Android 15's 6-hour dataSync limit, kept as defensive safety net).
        runCatching { Mobile.appendLog("[GUARD] Foreground service timeout reached; stopping server.") }
        scope.launch {
            engineMutex.withLock {
                stopGuardMonitor()
                stopEngineLocked(
                    nextPhase = ServerPhase.ERROR,
                    error = getString(R.string.err_timeout)
                )
                runCatching { AtlasServerApp.instance.settings.recordUnexpectedStop("timeout") }
                refreshDeviceHealthLocked()
            }
            postAlertNotification(getString(R.string.notif_timeout))
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf(startId)
        }
    }

    override fun onDestroy() {
        stopGuardMonitor()
        unregisterNetworkCallback()
        if (::mdnsAdvertiser.isInitialized) {
            runCatching { mdnsAdvertiser.unregister() }
        }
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
                mdnsRegisteredName = "",
                guardPauseReason = null,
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

    private suspend fun startOrRestartLocked(
        settings: ServerSettings,
        forceRestart: Boolean,
        isStickyRestart: Boolean = false,
        recordStats: Boolean = true
    ) {
        val prev = _state.value
        val sameConfig = prev.phase == ServerPhase.RUNNING &&
            Mobile.isRunning() &&
            prev.host == settings.bindHost &&
            prev.port == settings.port &&
            prev.authActive == settings.effectiveAuthActive &&
            prev.adminTokenActive == settings.effectiveAdminTokenActive &&
            prev.tlsActive == settings.tlsEnabled

        if (!forceRestart && sameConfig) {
            // Only update wake/wifi locks & mDNS if those settings changed.
            applyLocks(settings.keepAwake)
            syncMdnsLocked(settings)
            _state.update { it.copy(keepAwakeActive = settings.keepAwake) }
            updateRunningNotification(_state.value)
            startGuardMonitor()
            return
        }

        _state.value = ServerStatus(
            phase = ServerPhase.STARTING,
            host = settings.bindHost,
            port = settings.port,
            authActive = settings.effectiveAuthActive,
            adminTokenActive = settings.effectiveAdminTokenActive,
            tlsActive = settings.tlsEnabled,
            keepAwakeActive = false,
            error = null
        )
        notifyStatus(getString(R.string.notif_starting, settings.bindHost, settings.port), showControls = false)

        try {
            if (Mobile.isRunning()) {
                Mobile.appendLog("Restarting server with updated configuration...")
                Mobile.stopServer()
                runCatching { AtlasServerApp.instance.settings.recordCleanShutdown() }
            }
            mdnsAdvertiser.unregister()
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
            Mobile.setAdminToken(settings.effectiveAdminToken)
            Mobile.setTLSConfig(settings.tlsEnabled)
            Mobile.setExtraMediaDir(settings.extraMediaDir.trim())
            Mobile.setRadioCountry(settings.radioCountry)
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

            if (recordStats) {
                val (wasRecovery, stats) = AtlasServerApp.instance.settings.recordEngineStart(isStickyRestart)
                if (wasRecovery) {
                    Mobile.appendLog(
                        "[GUARD] Recovered after unexpected stop (${stats.lastRecoveryReason}; total recoveries: ${stats.crashRecoveryCount})"
                    )
                }
                _deviceHealth.value = readDeviceHealthSnapshot(
                    context = applicationContext,
                    guardPauseReason = null,
                    recovery = stats
                )
            }

            applyLocks(settings.keepAwake)
            registerNetworkCallback()

            val scheme = if (settings.tlsEnabled) "https" else "http"
            val base = Mobile.getBaseURL().ifBlank { "$scheme://127.0.0.1:${settings.port}" }
            val lan = if (settings.bindLan) Mobile.getLANURL() else ""
            val flags = buildList {
                add(if (settings.bindLan) "LAN" else "localhost-only")
                if (settings.tlsEnabled) add("HTTPS/TLS")
                if (settings.effectiveAuthActive) add("Basic Auth")
                if (settings.effectiveAdminTokenActive) add("Admin Token")
                if (settings.bindLan && settings.lanIpAllowlist.isNotBlank()) add("IP allowlist")
                if (settings.bindLan && settings.mdnsEnabled) add("mDNS")
            }.joinToString(" + ")
            Mobile.appendLog("Listening on ${settings.bindHost}:${settings.port} ($flags)")

            val runningStatus = ServerStatus(
                phase = ServerPhase.RUNNING,
                host = settings.bindHost,
                port = settings.port,
                baseUrl = base,
                lanUrl = lan,
                authActive = settings.effectiveAuthActive,
                adminTokenActive = settings.effectiveAdminTokenActive,
                tlsActive = settings.tlsEnabled,
                mdnsRegisteredName = "",
                guardPauseReason = null,
                keepAwakeActive = settings.keepAwake,
                networkRevision = prev.networkRevision + 1L,
                error = null
            )
            _state.value = runningStatus
            syncMdnsLocked(settings)
            startGuardMonitor()
            updateRunningNotification(_state.value)
            AtlasTileService.requestSync(applicationContext)
        } catch (e: Exception) {
            stopGuardMonitor()
            mdnsAdvertiser.unregister()
            unregisterNetworkCallback()
            releaseLocks()
            val message = e.message?.takeIf { it.isNotBlank() } ?: getString(R.string.err_start_failed)
            runCatching { Mobile.appendLog("Start error: $message") }
            runCatching { AtlasServerApp.instance.settings.recordCleanShutdown() }
            _state.value = ServerStatus(
                phase = ServerPhase.ERROR,
                host = settings.bindHost,
                port = settings.port,
                authActive = settings.effectiveAuthActive,
                adminTokenActive = settings.effectiveAdminTokenActive,
                tlsActive = settings.tlsEnabled,
                keepAwakeActive = false,
                error = message
            )
            AtlasTileService.requestSync(applicationContext)
            postAlertNotification(getString(R.string.notif_error, message))
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
    }

    private fun syncMdnsLocked(settings: ServerSettings) {
        if (settings.bindLan && settings.mdnsEnabled) {
            mdnsAdvertiser.register(
                serviceName = settings.mdnsServiceName,
                port = settings.port,
                tlsEnabled = settings.tlsEnabled,
                authActive = settings.effectiveAuthActive,
                adminTokenActive = settings.effectiveAdminTokenActive
            )
        } else {
            mdnsAdvertiser.unregister()
        }
    }

    private fun startGuardMonitor() {
        if (guardMonitorJob?.isActive == true) return
        guardMonitorJob = scope.launch {
            while (isActive) {
                delay(GUARD_POLL_INTERVAL_MS)
                runCatching {
                    engineMutex.withLock {
                        evaluateGuardTickLocked()
                    }
                }
            }
        }
    }

    private fun stopGuardMonitor() {
        guardMonitorJob?.cancel()
        guardMonitorJob = null
    }

    private suspend fun refreshDeviceHealthLocked() {
        val stats = runCatching { AtlasServerApp.instance.settings.getRecoveryStats() }
            .getOrDefault(CrashRecoveryStats())
        _deviceHealth.value = readDeviceHealthSnapshot(
            context = applicationContext,
            guardPauseReason = _state.value.guardPauseReason,
            recovery = stats
        )
    }

    private suspend fun evaluateGuardTickLocked() {
        val current = _state.value
        val settings = AtlasServerApp.instance.settings.getSettings()
        val stats = AtlasServerApp.instance.settings.getRecoveryStats()
        val snapshot = readDeviceHealthSnapshot(
            context = applicationContext,
            guardPauseReason = current.guardPauseReason,
            recovery = stats
        )
        _deviceHealth.value = snapshot

        if (current.phase != ServerPhase.RUNNING && current.phase != ServerPhase.PAUSED) {
            return
        }
        if (current.phase == ServerPhase.RUNNING && System.currentTimeMillis() < guardSnoozeUntilMs) {
            return
        }

        val decision = evaluateDeviceGuard(
            isRunning = current.phase == ServerPhase.RUNNING,
            currentPauseReason = current.guardPauseReason,
            hasBattery = snapshot.hasBattery,
            batteryPercent = snapshot.batteryPercent,
            isCharging = snapshot.isCharging,
            batteryTempC = snapshot.batteryTempC,
            thermalLevel = snapshot.thermalLevel,
            thermalGuardEnabled = settings.thermalGuardEnabled,
            maxBatteryTempC = settings.maxBatteryTempC,
            lowBatteryGuardEnabled = settings.lowBatteryGuardEnabled,
            minBatteryPercent = settings.minBatteryPercent
        )

        when (decision) {
            GuardDecision.PAUSE_OVERHEAT -> pauseForGuardLocked(
                reason = GuardPauseReason.OVERHEAT,
                detail = if (snapshot.batteryTempC > 0f) {
                    String.format(Locale.US, "%.1f°C / %s", snapshot.batteryTempC, snapshot.thermalLevel.name)
                } else {
                    snapshot.thermalLevel.name
                }
            )
            GuardDecision.PAUSE_LOW_BATTERY -> pauseForGuardLocked(
                reason = GuardPauseReason.LOW_BATTERY,
                detail = "${snapshot.batteryPercent}%"
            )
            GuardDecision.RESUME -> {
                Mobile.appendLog("[GUARD] Conditions normal again — auto-resuming server.")
                startOrRestartLocked(settings = settings, forceRestart = true, isStickyRestart = false, recordStats = false)
            }
            GuardDecision.NONE -> Unit
        }
    }

    private suspend fun pauseForGuardLocked(reason: GuardPauseReason, detail: String) {
        val prev = _state.value
        Mobile.appendLog("[GUARD] Pausing server ($reason: $detail) — will resume automatically once safe.")
        mdnsAdvertiser.unregister()
        runCatching {
            if (Mobile.isRunning()) {
                Mobile.stopServer()
            }
        }
        releaseLocks()
        AtlasServerApp.instance.settings.recordGuardPause()

        _state.value = prev.copy(
            phase = ServerPhase.PAUSED,
            baseUrl = "",
            lanUrl = "",
            mdnsRegisteredName = "",
            guardPauseReason = reason,
            keepAwakeActive = false,
            error = null
        )
        refreshDeviceHealthLocked()
        val notifText = when (reason) {
            GuardPauseReason.OVERHEAT -> getString(R.string.notif_paused_thermal, detail)
            GuardPauseReason.LOW_BATTERY -> getString(R.string.notif_paused_battery, detail)
        }
        notifyStatus(notifText, showControls = true)
        AtlasTileService.requestSync(applicationContext)
    }

    private fun stopEngineLocked(nextPhase: ServerPhase, error: String?) {
        val prev = _state.value
        _state.value = prev.copy(phase = ServerPhase.STOPPING, error = null)
        AtlasTileService.requestSync(applicationContext)
        mdnsAdvertiser.unregister()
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
            adminTokenActive = false,
            tlsActive = prev.tlsActive,
            mdnsRegisteredName = "",
            guardPauseReason = null,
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
                runCatching {
                    val settings = AtlasServerApp.instance.settings.getSettings()
                    syncMdnsLocked(settings)
                }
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
        private const val GUARD_POLL_INTERVAL_MS = 30_000L
        private const val GUARD_MANUAL_SNOOZE_MS = 15 * 60_000L
        const val ACTION_START = "app.atlas.server.action.START_SERVER"
        const val ACTION_RESTART = "app.atlas.server.action.RESTART_SERVER"
        const val ACTION_STOP = "app.atlas.server.action.STOP_SERVER"

        private val _state = MutableStateFlow(ServerStatus())
        val state: StateFlow<ServerStatus> = _state

        private val _deviceHealth = MutableStateFlow(DeviceHealthState())
        val deviceHealth: StateFlow<DeviceHealthState> = _deviceHealth

        private val localMediaListSerializer = ListSerializer(LocalMediaItem.serializer())
        private val radioListSerializer = ListSerializer(RadioStationItem.serializer())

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

        /** Connected players as the server last saw them (see live.GetClientsSnapshot). */
        fun getClients(): ClientsSnapshot? = runCatching {
            val raw = Mobile.getClients()
            if (raw.isBlank() || raw == "{}") null
            else AtlasJson.decodeFromString(ClientsSnapshot.serializer(), raw)
        }.getOrNull()

        fun resetClients() {
            runCatching { Mobile.resetClients() }
        }

        /**
         * Searches the channel catalog for the source picker: the app never asks a
         * person to know a tvg-id. [onlyWithAlternatives] keeps just the channels
         * that actually have something to choose between.
         */
        fun searchChannels(
            context: Context,
            query: String,
            onlyWithAlternatives: Boolean = true,
            limit: Int = 200
        ): ChannelPickerPage? = runCatching {
            val raw = Mobile.listChannelsForPicker(
                context.filesDir.absolutePath,
                query.trim(),
                onlyWithAlternatives,
                // gomobile binds Go int as Long.
                limit.toLong()
            )
            if (raw.isBlank() || raw == "{}") null
            else AtlasJson.decodeFromString(ChannelPickerPage.serializer(), raw)
        }.getOrNull()

        /** The stream URLs a channel carries, for the per-channel source picker. */
        fun getChannelSources(context: Context, channelId: String): ChannelSources? = runCatching {
            val raw = Mobile.getChannelSources(context.filesDir.absolutePath, channelId)
            if (raw.isBlank() || raw == "{}") null
            else AtlasJson.decodeFromString(ChannelSources.serializer(), raw)
        }.getOrNull()

        /**
         * Pins one of a channel's stream URLs. An empty [url] clears the pin.
         * The other prefs for the channel are read back and preserved.
         */
        fun setChannelPreferredSource(context: Context, channelId: String, url: String) {
            runCatching {
                val prefs = Mobile.getChannelPrefs(context.filesDir.absolutePath)
                val current = if (prefs.isBlank()) emptyMap()
                else AtlasJson.decodeFromString(
                    MapSerializer(String.serializer(), ChannelPref.serializer()),
                    prefs
                )
                val existing = current[channelId] ?: ChannelPref()
                val updated = existing.copy(preferredSource = url.trim())
                Mobile.setChannelPref(
                    context.filesDir.absolutePath,
                    channelId,
                    AtlasJson.encodeToString(ChannelPref.serializer(), updated)
                )
            }
        }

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

        fun readDeviceHealthSnapshot(
            context: Context,
            guardPauseReason: GuardPauseReason? = _state.value.guardPauseReason,
            recovery: CrashRecoveryStats = _deviceHealth.value.recovery
        ): DeviceHealthState {
            var hasBattery = false
            var batteryPct = -1
            var isCharging = false
            var tempC = -1f
            runCatching {
                val batt = context.applicationContext.registerReceiver(
                    null,
                    IntentFilter(Intent.ACTION_BATTERY_CHANGED)
                )
                if (batt != null) {
                    hasBattery = batt.getBooleanExtra(BatteryManager.EXTRA_PRESENT, false)
                    val level = batt.getIntExtra(BatteryManager.EXTRA_LEVEL, -1)
                    val scale = batt.getIntExtra(BatteryManager.EXTRA_SCALE, -1)
                    if (hasBattery && level >= 0 && scale > 0) {
                        batteryPct = ((level * 100f) / scale).toInt().coerceIn(0, 100)
                    }
                    val status = batt.getIntExtra(BatteryManager.EXTRA_STATUS, -1)
                    val plugged = batt.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0)
                    isCharging = plugged != 0 ||
                        status == BatteryManager.BATTERY_STATUS_CHARGING ||
                        status == BatteryManager.BATTERY_STATUS_FULL
                    val rawTemp = batt.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, -1)
                    if (rawTemp > 0) {
                        tempC = rawTemp / 10f
                    }
                }
            }
            val thermal = runCatching {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val pm = context.applicationContext.getSystemService(POWER_SERVICE) as? PowerManager
                    when (pm?.currentThermalStatus) {
                        PowerManager.THERMAL_STATUS_LIGHT -> ThermalLevel.LIGHT
                        PowerManager.THERMAL_STATUS_MODERATE -> ThermalLevel.MODERATE
                        PowerManager.THERMAL_STATUS_SEVERE -> ThermalLevel.SEVERE
                        PowerManager.THERMAL_STATUS_CRITICAL,
                        PowerManager.THERMAL_STATUS_EMERGENCY,
                        PowerManager.THERMAL_STATUS_SHUTDOWN -> ThermalLevel.CRITICAL
                        else -> ThermalLevel.NORMAL
                    }
                } else {
                    when {
                        tempC >= 48f -> ThermalLevel.CRITICAL
                        tempC >= 44f -> ThermalLevel.SEVERE
                        tempC >= 40f -> ThermalLevel.MODERATE
                        tempC >= 37f -> ThermalLevel.LIGHT
                        else -> ThermalLevel.NORMAL
                    }
                }
            }.getOrDefault(ThermalLevel.NORMAL)

            return DeviceHealthState(
                hasBattery = hasBattery,
                batteryPercent = batteryPct,
                isCharging = isCharging,
                batteryTempC = tempC,
                thermalLevel = thermal,
                guardPauseReason = guardPauseReason,
                recovery = recovery
            )
        }

        fun publishDeviceHealth(context: Context, recovery: CrashRecoveryStats) {
            _deviceHealth.value = readDeviceHealthSnapshot(
                context = context,
                guardPauseReason = _state.value.guardPauseReason,
                recovery = recovery
            )
        }

        fun tlsCertFile(context: Context): File = File(File(context.filesDir, "tls"), "server.crt")

        fun getTlsCertInfo(context: Context): TlsCertInfo = runCatching {
            val raw = Mobile.getTLSCertInfo(context.filesDir.absolutePath)
            if (raw.isBlank()) TlsCertInfo()
            else AtlasJson.decodeFromString(TlsCertInfo.serializer(), raw)
        }.getOrDefault(TlsCertInfo())

        fun regenerateTlsCert(context: Context, extraIpsCsv: String = ""): TlsCertInfo {
            val raw = Mobile.regenerateTLSCert(context.filesDir.absolutePath, extraIpsCsv)
            return AtlasJson.decodeFromString(TlsCertInfo.serializer(), raw)
        }

        fun importTlsCert(context: Context, certPem: String, keyPem: String): TlsCertInfo {
            val raw = Mobile.importTLSCert(context.filesDir.absolutePath, certPem, keyPem)
            return AtlasJson.decodeFromString(TlsCertInfo.serializer(), raw)
        }

        fun getTlsCertPem(context: Context): String =
            Mobile.getTLSCertPEM(context.filesDir.absolutePath)

        fun setExtraMediaDir(dir: String) {
            runCatching { Mobile.setExtraMediaDir(dir.trim()) }
        }

        fun listLocalMedia(context: Context): List<LocalMediaItem> = runCatching {
            val raw = Mobile.listLocalMedia(context.filesDir.absolutePath)
            if (raw.isBlank()) emptyList()
            else AtlasJson.decodeFromString(localMediaListSerializer, raw)
        }.getOrDefault(emptyList())

        fun importLocalMediaStream(context: Context, rawFileName: String, input: InputStream): String {
            val safeName = sanitizeLocalMediaFilename(rawFileName)
            require(safeName.isNotBlank() && isSupportedMediaFilename(safeName)) {
                "Unsupported media file: $rawFileName"
            }
            val mediaDir = File(context.filesDir, "media").apply { mkdirs() }
            val target = File(mediaDir, safeName)
            val tmp = File.createTempFile(".import-", ".tmp", mediaDir)
            try {
                tmp.outputStream().use { out ->
                    val copied = input.copyTo(out, bufferSize = 64 * 1024)
                    require(copied > 0L) { "Empty file: $safeName" }
                }
                if (target.exists()) target.delete()
                check(tmp.renameTo(target)) { "Failed to save $safeName" }
                runCatching { Mobile.appendLog("[SERVICE] Imported local media file: $safeName") }
                return safeName
            } catch (e: Exception) {
                tmp.delete()
                throw e
            }
        }

        fun deleteLocalMedia(context: Context, id: String) {
            Mobile.deleteLocalMedia(context.filesDir.absolutePath, id)
        }

        fun listRadioStations(context: Context): List<RadioStationItem> = runCatching {
            val raw = Mobile.listRadioStations(context.filesDir.absolutePath)
            if (raw.isBlank()) emptyList()
            else AtlasJson.decodeFromString(radioListSerializer, raw)
        }.getOrDefault(emptyList())

        fun addRadioStation(
            context: Context,
            name: String,
            streamUrl: String,
            genre: String,
            country: String
        ): RadioStationItem {
            val raw = Mobile.addRadioStation(
                context.filesDir.absolutePath,
                name.trim(),
                streamUrl.trim(),
                genre.trim(),
                country.trim()
            )
            return AtlasJson.decodeFromString(RadioStationItem.serializer(), raw)
        }

        fun setRadioStationEnabled(context: Context, id: String, enabled: Boolean) {
            Mobile.setRadioStationEnabled(context.filesDir.absolutePath, id, enabled)
        }

        fun deleteRadioStation(context: Context, id: String) {
            Mobile.deleteRadioStation(context.filesDir.absolutePath, id)
        }

        /** Sets which country feeds the built-in radio catalog and refreshes it. */
        fun setRadioCountry(country: String) {
            runCatching { Mobile.setRadioCountry(country) }
        }

        /** Forces a radio catalog refresh; returns the engine status JSON or null. */
        fun refreshRadioCatalog(context: Context): String? = runCatching {
            Mobile.refreshRadioCatalog(context.filesDir.absolutePath).ifBlank { null }
        }.getOrNull()

        /** Searches the radio directory; returns [] on failure. */
        fun browseRadioStations(
            context: Context,
            country: String,
            tag: String,
            query: String,
            limit: Int = 60
        ): List<RadioStationItem> = runCatching {
            val raw = Mobile.browseRadioStations(
                context.filesDir.absolutePath,
                country.trim(),
                tag.trim(),
                query.trim(),
                limit.toLong()
            )
            if (raw.isBlank()) emptyList()
            else AtlasJson.decodeFromString(radioListSerializer, raw)
        }.getOrDefault(emptyList())

        /** Pins a directory station into the saved radio list. */
        fun importRadioStation(context: Context, uuid: String): RadioStationItem? = runCatching {
            val raw = Mobile.importRadioStation(context.filesDir.absolutePath, uuid)
            if (raw.isBlank()) null
            else AtlasJson.decodeFromString(RadioStationItem.serializer(), raw)
        }.getOrNull()

        /** Reports a play to the radio directory (fire-and-forget popularity signal). */
        fun reportRadioClick(uuid: String) {
            runCatching { Mobile.reportRadioClick(uuid) }
        }
    }
}
