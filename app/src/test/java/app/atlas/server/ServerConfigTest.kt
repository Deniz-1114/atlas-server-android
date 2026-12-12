package app.atlas.server

import app.atlas.server.data.AndroidBackupSettings
import app.atlas.server.data.AtlasJson
import app.atlas.server.data.BUILTIN_PLAYLIST_PRESETS
import app.atlas.server.data.CatalogStats
import app.atlas.server.data.ChannelPrefsSummary
import app.atlas.server.data.CustomM3USource
import app.atlas.server.data.DEFAULT_ENABLED_BUILTINS
import app.atlas.server.data.EPGStatus
import app.atlas.server.data.ExtraSourcesConfig
import app.atlas.server.data.IPTV_COUNTRIES
import app.atlas.server.data.IPTV_COUNTRY_BY_CODE
import app.atlas.server.data.IPTV_COUNTRY_GROUPS
import app.atlas.server.data.IPTV_COUNTRY_PRESET_IDS
import app.atlas.server.data.iptvCountryFromPresetId
import app.atlas.server.data.GuardDecision
import app.atlas.server.data.GuardPauseReason
import app.atlas.server.data.LogFilterCategory
import app.atlas.server.data.NetworkAddress
import app.atlas.server.data.NetworkKind
import app.atlas.server.data.NetworkUtils
import app.atlas.server.data.SchedulerStatus
import app.atlas.server.data.ServerHealth
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.StreamHealthSummary
import app.atlas.server.data.VALID_BUILTIN_PLAYLIST_IDS
import app.atlas.server.data.ThermalLevel
import app.atlas.server.data.TlsCertInfo
import app.atlas.server.data.attachAndroidSettingsToBackup
import app.atlas.server.data.deriveSourceNameFromUrl
import app.atlas.server.data.evaluateDeviceGuard
import app.atlas.server.data.extractAndroidSettingsFromBackup
import app.atlas.server.data.filterServerLogLines
import app.atlas.server.data.formatFileSize
import app.atlas.server.data.isSupportedMediaFilename
import app.atlas.server.data.isValidAdminToken
import app.atlas.server.data.normalizeAutoRefreshHours
import app.atlas.server.data.sanitizeLocalMediaFilename
import app.atlas.server.data.sanitizeMdnsServiceName
import app.atlas.server.data.toggleAllowlistPreset
import app.atlas.server.data.validateIpAllowlist
import app.atlas.server.ui.components.generateQrMatrix
import app.atlas.server.data.formatUptime
import app.atlas.server.data.generateSecurePassword
import app.atlas.server.data.isValidHttpUrl
import app.atlas.server.data.isValidLanCredentials
import app.atlas.server.data.isValidPort
import app.atlas.server.data.parsePort
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerConfigTest {

    @Test
    fun portValidationRespectsBounds() {
        assertFalse(isValidPort(0))
        assertFalse(isValidPort(80))
        assertFalse(isValidPort(1023))
        assertTrue(isValidPort(1024))
        assertTrue(isValidPort(8085))
        assertTrue(isValidPort(65535))
        assertFalse(isValidPort(65536))

        assertEquals(8085, parsePort(" 8085 "))
        assertNull(parsePort("abc"))
        assertNull(parsePort("443"))
        assertNull(parsePort("70000"))
    }

    @Test
    fun lanCredentialValidationMatchesRules() {
        assertTrue(isValidLanCredentials("atlas", "password123"))
        assertTrue(isValidLanCredentials("home.user_1-tv", "12345678"))
        assertFalse(isValidLanCredentials("", "password123"))
        assertFalse(isValidLanCredentials("bad user", "password123"))
        assertFalse(isValidLanCredentials("atlas", "short7"))
        assertFalse(isValidLanCredentials("atlas", "has\nnewline"))
    }

    @Test
    fun generatedPasswordIsValid() {
        val pw = generateSecurePassword(16)
        assertEquals(16, pw.length)
        assertTrue(isValidLanCredentials("atlas", pw))
    }

    @Test
    fun effectiveAuthRequiresLanEnabledAndValidCredentials() {
        val openLan = ServerSettings(bindLan = true, authEnabled = false, lanUsername = "atlas", lanPassword = "password123")
        assertFalse(openLan.effectiveAuthActive)
        assertEquals("", openLan.effectiveUsername)

        val localOnly = ServerSettings(bindLan = false, authEnabled = true, lanUsername = "atlas", lanPassword = "password123")
        assertFalse(localOnly.effectiveAuthActive)
        assertEquals("127.0.0.1", localOnly.bindHost)

        val protectedLan = ServerSettings(bindLan = true, authEnabled = true, lanUsername = " atlas ", lanPassword = "password123")
        assertTrue(protectedLan.effectiveAuthActive)
        assertEquals("0.0.0.0", protectedLan.bindHost)
        assertEquals("atlas", protectedLan.effectiveUsername)
        assertEquals("password123", protectedLan.effectivePassword)
    }

    @Test
    fun formatUptimeFormatsHoursAndDays() {
        assertEquals("00:00:00", formatUptime(-5))
        assertEquals("00:00:42", formatUptime(42))
        assertEquals("01:02:03", formatUptime(3723))
        assertEquals("2d 03:04:05", formatUptime(2 * 86_400L + 3 * 3_600L + 4 * 60L + 5L))
    }

    @Test
    fun networkClassificationDetectsTailscaleWifiEthernetLocalhost() {
        assertTrue(NetworkUtils.isTailscaleIp("100.64.0.1"))
        assertTrue(NetworkUtils.isTailscaleIp("100.127.255.254"))
        assertFalse(NetworkUtils.isTailscaleIp("100.63.0.1"))
        assertFalse(NetworkUtils.isTailscaleIp("192.168.1.10"))

        assertEquals(NetworkKind.LOCALHOST, NetworkUtils.classifyInterface("lo", "127.0.0.1"))
        assertEquals(NetworkKind.WIFI, NetworkUtils.classifyInterface("wlan0", "192.168.1.42"))
        assertEquals(NetworkKind.ETHERNET, NetworkUtils.classifyInterface("eth0", "192.168.1.50"))
        assertEquals(NetworkKind.TAILSCALE, NetworkUtils.classifyInterface("tun0", "100.87.104.11"))
        assertEquals(NetworkKind.VPN, NetworkUtils.classifyInterface("wg0", "10.8.0.2"))
    }

    @Test
    fun httpUrlValidationAndNameDerivationWork() {
        assertTrue(isValidHttpUrl("https://example.com/playlist.m3u8"))
        assertTrue(isValidHttpUrl("http://192.168.1.50:8080/live.m3u"))
        assertFalse(isValidHttpUrl(""))
        assertFalse(isValidHttpUrl("file:///sdcard/list.m3u"))
        assertFalse(isValidHttpUrl("ftp://example.com/list.m3u"))
        assertFalse(isValidHttpUrl("https:///missing-host.m3u"))
        assertFalse(isValidHttpUrl("not a url"))

        assertEquals("turkey", deriveSourceNameFromUrl("https://example.com/streams/turkey.m3u8?token=abc"))
        assertEquals("my_channels", deriveSourceNameFromUrl("https://example.com/my_channels.m3u"))
        assertEquals("iptv.example.com", deriveSourceNameFromUrl("https://iptv.example.com/"))
    }

    @Test
    fun extraSourcesConfigEncodesDefaultBooleansAndRoundTrips() {
        val settings = ServerSettings(
            includeNewExtraChannels = true,
            enabledBuiltinPlaylists = listOf("freetv_tr", "iptv_org_tr"),
            customM3USources = listOf(
                CustomM3USource(
                    id = "url_abc123",
                    name = "My FTA List",
                    kind = "url",
                    url = "https://example.com/fta.m3u",
                    enabled = true
                )
            )
        )
        val encoded = AtlasJson.encodeToString(ExtraSourcesConfig.serializer(), settings.toExtraSourcesConfig())
        // encodeDefaults = true is critical so Go does not see omitted booleans as false.
        assertTrue(encoded.contains("\"include_new_channels\":true"))
        assertTrue(encoded.contains("\"enabled\":true"))
        assertTrue(encoded.contains("\"enabled_builtins\":[\"freetv_tr\",\"iptv_org_tr\"]"))

        val decoded = AtlasJson.decodeFromString(ExtraSourcesConfig.serializer(), encoded)
        assertTrue(decoded.includeNewChannels)
        assertEquals(listOf("freetv_tr", "iptv_org_tr"), decoded.enabledBuiltins)
        assertEquals(1, decoded.customSources.size)
        assertEquals("My FTA List", decoded.customSources.first().name)
    }

    @Test
    fun catalogStatsAndHealthDecodeExtraFields() {
        val statsJson = """
            {
              "base_channels": 388,
              "extra_channels": 91,
              "extra_backups": 84,
              "total_channels": 479,
              "active_sources": 3,
              "include_new_channels": true,
              "sources": [
                {
                  "id": "iptv_org_tr",
                  "name": "iptv-org Turkey (FTA)",
                  "kind": "builtin",
                  "enabled": true,
                  "backups_added": 83,
                  "channels_added": 91,
                  "total_entries": 222,
                  "from_cache": false,
                  "error": "",
                  "updated_at": 1765000000
                }
              ]
            }
        """.trimIndent()
        val stats = AtlasJson.decodeFromString(CatalogStats.serializer(), statsJson)
        assertEquals(388, stats.baseChannels)
        assertEquals(91, stats.extraChannels)
        assertEquals(84, stats.extraBackups)
        assertEquals(479, stats.totalChannels)
        assertEquals(1, stats.sources.size)
        assertEquals("iptv_org_tr", stats.sources.first().id)

        val healthJson = """{"status":"ok","provider_count":6,"live_channels_count":479,"library_count":12,"extra_backups_count":84,"extra_channels_count":91,"active_extra_sources_count":3}"""
        val health = AtlasJson.decodeFromString(ServerHealth.serializer(), healthJson)
        assertEquals(479, health.liveChannelsCount)
        assertEquals(84, health.extraBackupsCount)
        assertEquals(91, health.extraChannelsCount)
        assertEquals(3, health.activeExtraSourcesCount)
    }

    @Test
    fun streamHealthSummaryDecodes() {
        val raw = """{"running":false,"checked":120,"total":120,"ok_count":85,"geo_count":10,"dead_count":25,"unknown_count":0,"started_at":1765000000,"finished_at":1765000040}"""
        val summary = AtlasJson.decodeFromString(StreamHealthSummary.serializer(), raw)
        assertFalse(summary.running)
        assertEquals(120, summary.checked)
        assertEquals(85, summary.okCount)
        assertEquals(10, summary.geoCount)
        assertEquals(25, summary.deadCount)
        assertTrue(summary.hasResults)
    }

    @Test
    fun retiredBulgarianPresetsAreGoneAndScraperShipsEnabled() {
        // The iptv-org BG/CY and Free-TV BG playlists were removed: the scraper is
        // the only Bulgarian source left.
        listOf("iptv_org_bg", "iptv_org_cy", "freetv_bg").forEach { id ->
            assertFalse("$id should no longer be a preset", id in VALID_BUILTIN_PLAYLIST_IDS)
            assertNull(BUILTIN_PLAYLIST_PRESETS.firstOrNull { it.id == id })
        }

        // The seirsanduk scraper is the only login-free source with BG-only channels, so
        // it ships enabled and is rendered as a toggle like any other preset.
        val seirsanduk = BUILTIN_PLAYLIST_PRESETS.firstOrNull { it.id == "bgtv_seirsanduk" }
        assertTrue(seirsanduk != null && seirsanduk.defaultEnabled)
        assertTrue("bgtv_seirsanduk" in VALID_BUILTIN_PLAYLIST_IDS)
        assertTrue("bgtv_seirsanduk" in DEFAULT_ENABLED_BUILTINS)

        val settings = ServerSettings(enabledBuiltinPlaylists = listOf("freetv_tr", "iptv_org_az"))
        val cfg = settings.toExtraSourcesConfig()
        assertTrue("iptv_org_az" in cfg.enabledBuiltins)
        assertFalse("bgtv_seirsanduk" in cfg.enabledBuiltins)

        // Fresh installs ship the seirsanduk source to the engine.
        val fresh = ServerSettings().toExtraSourcesConfig()
        assertTrue("bgtv_seirsanduk" in fresh.enabledBuiltins)
        // Unknown / stale ids are stripped instead of leaving an invisible source behind.
        val stale = ServerSettings(enabledBuiltinPlaylists = listOf("freetv_tr", "no_such_preset"))
        assertFalse("no_such_preset" in stale.toExtraSourcesConfig().enabledBuiltins)

        // Every persisted, renderable id survives the round trip.
        val legacy = ServerSettings(enabledBuiltinPlaylists = listOf("freetv_tr", "bgtv_seirsanduk"))
        assertTrue("bgtv_seirsanduk" in legacy.toExtraSourcesConfig().enabledBuiltins)
        assertTrue("freetv_tr" in legacy.toExtraSourcesConfig().enabledBuiltins)
    }

    @Test
    fun iptvCountryCatalogIsCompleteAndAddressable() {
        // ~200 countries are what the picker promises; a silently truncated list
        // would look like iptv-org simply has no channels for the missing ones.
        assertTrue(IPTV_COUNTRIES.size >= 190)
        assertEquals(IPTV_COUNTRIES.size, IPTV_COUNTRY_GROUPS.sumOf { it.countries.size })
        assertEquals(IPTV_COUNTRIES.size, IPTV_COUNTRY_PRESET_IDS.size)
        assertEquals(IPTV_COUNTRIES.size, IPTV_COUNTRY_BY_CODE.size)

        // Every code is the two-letter form the Go side accepts, and every
        // group is a real region we render as a section.
        val validGroupTitles = setOf("Avrupa", "Asya", "Afrika", "Amerika", "Okyanusya")
        IPTV_COUNTRY_GROUPS.forEach { group ->
            assertTrue("unexpected group ${group.title}", group.title in validGroupTitles)
            assertTrue(group.countries.isNotEmpty())
        }
        IPTV_COUNTRIES.forEach { c ->
            assertEquals(2, c.code.length)
            assertTrue(c.code.all { it in 'a'..'z' })
            assertEquals("iptv_" + c.code, c.presetId)
            assertTrue(c.name.isNotBlank())
            assertEquals(c, iptvCountryFromPresetId(c.presetId))
        }
        // Countries that used to be their own switches are still reachable here.
        listOf("bg", "cy", "tr", "az").forEach { code ->
            val c = IPTV_COUNTRY_BY_CODE[code]
            assertTrue("missing $code", c != null)
            assertTrue(c!!.presetId in IPTV_COUNTRY_PRESET_IDS)
        }
        // Nothing gets merged into the presets the FTA card renders.
        assertFalse(IPTV_COUNTRY_PRESET_IDS.any { it in VALID_BUILTIN_PLAYLIST_IDS })
        assertFalse(DEFAULT_ENABLED_BUILTINS.any { it in IPTV_COUNTRY_PRESET_IDS })
    }

    @Test
    fun iptvCountryPresetIdIsNotResolvedFromArbitraryIds() {
        assertNull(iptvCountryFromPresetId("iptv_zz"))
        assertNull(iptvCountryFromPresetId("bgtv_seirsanduk"))
        assertNull(iptvCountryFromPresetId("iptv_bg_extra"))
    }

    @Test
    fun qrMatrixGeneratesForEndpointUrlsAndRejectsBlank() {
        val m = generateQrMatrix("http://192.168.1.42:8085/live.m3u")
        assertTrue(m != null && m.size >= 21 && m.modules.size == m.size * m.size)
        // Top-left finder pattern corner is always filled in a standard QR code
        assertTrue(m!!.get(0, 0))
        assertNull(generateQrMatrix("   "))
    }

    @Test
    fun tier2ScheduleEpgPrefsAndBackupRoundTrip() {
        assertEquals(0, normalizeAutoRefreshHours(-1))
        assertEquals(0, normalizeAutoRefreshHours(0))
        assertEquals(6, normalizeAutoRefreshHours(4))
        assertEquals(12, normalizeAutoRefreshHours(12))
        assertEquals(24, normalizeAutoRefreshHours(48))

        val epg = AtlasJson.decodeFromString(
            EPGStatus.serializer(),
            """{"channels_matched":48,"total_programmes":1200,"active_regions":["tr","bg"],"custom_urls":["https://example.com/e.xml.gz"],"last_updated":1765000000,"refreshing":false}"""
        )
        assertEquals(48, epg.channelsMatched)
        assertEquals(listOf("tr", "bg"), epg.activeRegions)

        val sched = AtlasJson.decodeFromString(
            SchedulerStatus.serializer(),
            """{"enabled":true,"interval_hours":12,"auto_health_check":true,"running":false,"next_run_at":1765043200}"""
        )
        assertTrue(sched.enabled && sched.autoHealthCheck)
        assertEquals(12, sched.intervalHours)

        val prefs = AtlasJson.decodeFromString(
            ChannelPrefsSummary.serializer(),
            """{"total_overrides":5,"hidden_count":2,"favorite_count":3,"renamed_count":1,"regrouped_count":1}"""
        )
        assertEquals(5, prefs.totalOverrides)
        assertEquals(3, prefs.favoriteCount)

        val settings = ServerSettings(
            port = 9090,
            authEnabled = true,
            lanUsername = "admin",
            lanPassword = "secret-password",
            themeMode = "light",
            colorPalette = "ocean"
        )
        val goStub = """{"version":1,"app":"atlas-server","exported_at":1765000000,"extra_sources":{}}"""

        // Credentials stripped when includeCredentials = false
        val strippedBundle = attachAndroidSettingsToBackup(goStub, settings.toBackupSettings(includeCredentials = false))
        val extractedStripped = extractAndroidSettingsFromBackup(strippedBundle)
        assertTrue(extractedStripped != null && !extractedStripped.credentialsIncluded)
        assertEquals(9090, extractedStripped!!.port)
        assertEquals("", extractedStripped.lanPassword)
        assertFalse(extractedStripped.authEnabled)

        // Credentials retained when includeCredentials = true
        val fullBundle = attachAndroidSettingsToBackup(goStub, settings.toBackupSettings(includeCredentials = true))
        val extractedFull: AndroidBackupSettings? = extractAndroidSettingsFromBackup(fullBundle)
        assertTrue(extractedFull != null && extractedFull.credentialsIncluded)
        assertEquals("admin", extractedFull!!.lanUsername)
        assertEquals("secret-password", extractedFull.lanPassword)
        assertTrue(extractedFull.authEnabled)
    }

    @Test
    fun tier3IpAllowlistValidationPresetsAndLogFiltering() {
        assertNull(validateIpAllowlist(""))
        assertNull(validateIpAllowlist("  , \n "))
        assertNull(validateIpAllowlist("192.168.1.0/24, 100.64.0.5\nfd00::/8"))
        assertEquals("999.1.2.3", validateIpAllowlist("192.168.1.1, 999.1.2.3"))
        assertEquals("192.168.1.0/33", validateIpAllowlist("192.168.1.0/33"))
        assertEquals("example.com", validateIpAllowlist("example.com"))
        assertEquals("fd00::/129", validateIpAllowlist("fd00::/129"))

        val added = toggleAllowlistPreset("192.168.1.0/24", "100.64.0.0/10")
        assertEquals("192.168.1.0/24, 100.64.0.0/10", added)
        val removed = toggleAllowlistPreset(added, "100.64.0.0/10")
        assertEquals("192.168.1.0/24", removed)

        val sampleLogs = listOf(
            "[SERVICE] Server starting on 0.0.0.0:8085",
            "[AUTH] Blocked LAN request from 10.9.9.9",
            "[LIVE] Merged 42 extra channels",
            "[ERR] Failed to probe stream timeout",
            "[SCHED] Next refresh in 12h"
        ).joinToString("\n")

        assertEquals(5, filterServerLogLines(sampleLogs, "", LogFilterCategory.ALL).size)
        assertEquals(1, filterServerLogLines(sampleLogs, "", LogFilterCategory.ERROR).size)
        assertEquals(1, filterServerLogLines(sampleLogs, "", LogFilterCategory.LIVE).size)
        assertEquals(1, filterServerLogLines(sampleLogs, "", LogFilterCategory.AUTH).size)
        assertEquals(2, filterServerLogLines(sampleLogs, "", LogFilterCategory.SCHED).size)
        assertEquals(1, filterServerLogLines(sampleLogs, "10.9.9.9", LogFilterCategory.AUTH).size)
        assertEquals(0, filterServerLogLines(sampleLogs, "missing", LogFilterCategory.ALL).size)

        // Backup round-trip includes Tier 3 LAN IP allowlist & auth rate limit flag
        val settings = ServerSettings(
            lanIpAllowlist = "192.168.0.0/16, 100.64.0.0/10",
            authRateLimitEnabled = false
        )
        val stub = """{"version":1,"app":"atlas-server","exported_at":1765000000,"extra_sources":{}}"""
        val extracted = extractAndroidSettingsFromBackup(
            attachAndroidSettingsToBackup(stub, settings.toBackupSettings(includeCredentials = false))
        )
        assertEquals("192.168.0.0/16, 100.64.0.0/10", extracted?.lanIpAllowlist)
        assertFalse(extracted?.authRateLimitEnabled ?: true)
    }

    @Test
    fun tier4DeviceGuardAdminTokenMdnsMediaAndTlsHelpers() {
        // Battery-less TV boxes never trip low-battery guard
        assertEquals(
            GuardDecision.NONE,
            evaluateDeviceGuard(
                isRunning = true,
                currentPauseReason = null,
                hasBattery = false,
                batteryPercent = 0,
                isCharging = false,
                batteryTempC = 32f,
                thermalLevel = ThermalLevel.NORMAL,
                thermalGuardEnabled = true,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = true,
                minBatteryPercent = 20
            )
        )

        // Low battery pauses when unplugged and resumes only at charging or +5% hysteresis
        assertEquals(
            GuardDecision.PAUSE_LOW_BATTERY,
            evaluateDeviceGuard(
                isRunning = true,
                currentPauseReason = null,
                hasBattery = true,
                batteryPercent = 14,
                isCharging = false,
                batteryTempC = 30f,
                thermalLevel = ThermalLevel.NORMAL,
                thermalGuardEnabled = false,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = true,
                minBatteryPercent = 15
            )
        )
        assertEquals(
            GuardDecision.NONE,
            evaluateDeviceGuard(
                isRunning = false,
                currentPauseReason = GuardPauseReason.LOW_BATTERY,
                hasBattery = true,
                batteryPercent = 18,
                isCharging = false,
                batteryTempC = 30f,
                thermalLevel = ThermalLevel.NORMAL,
                thermalGuardEnabled = false,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = true,
                minBatteryPercent = 15
            )
        )
        assertEquals(
            GuardDecision.RESUME,
            evaluateDeviceGuard(
                isRunning = false,
                currentPauseReason = GuardPauseReason.LOW_BATTERY,
                hasBattery = true,
                batteryPercent = 14,
                isCharging = true,
                batteryTempC = 30f,
                thermalLevel = ThermalLevel.NORMAL,
                thermalGuardEnabled = false,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = true,
                minBatteryPercent = 15
            )
        )

        // Overheat pauses at maxTemp and requires -4C drop to resume
        assertEquals(
            GuardDecision.PAUSE_OVERHEAT,
            evaluateDeviceGuard(
                isRunning = true,
                currentPauseReason = null,
                hasBattery = true,
                batteryPercent = 80,
                isCharging = true,
                batteryTempC = 45.2f,
                thermalLevel = ThermalLevel.MODERATE,
                thermalGuardEnabled = true,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = false,
                minBatteryPercent = 15
            )
        )
        assertEquals(
            GuardDecision.NONE,
            evaluateDeviceGuard(
                isRunning = false,
                currentPauseReason = GuardPauseReason.OVERHEAT,
                hasBattery = true,
                batteryPercent = 80,
                isCharging = true,
                batteryTempC = 43.0f,
                thermalLevel = ThermalLevel.LIGHT,
                thermalGuardEnabled = true,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = false,
                minBatteryPercent = 15
            )
        )
        assertEquals(
            GuardDecision.RESUME,
            evaluateDeviceGuard(
                isRunning = false,
                currentPauseReason = GuardPauseReason.OVERHEAT,
                hasBattery = true,
                batteryPercent = 80,
                isCharging = true,
                batteryTempC = 40.5f,
                thermalLevel = ThermalLevel.LIGHT,
                thermalGuardEnabled = true,
                maxBatteryTempC = 45,
                lowBatteryGuardEnabled = false,
                minBatteryPercent = 15
            )
        )

        // Admin token validation & backup credential privacy
        assertFalse(isValidAdminToken("short"))
        assertFalse(isValidAdminToken("has space inside token"))
        assertTrue(isValidAdminToken("AtlasAdminToken_2026"))

        val s = ServerSettings(
            bindLan = true,
            adminTokenEnabled = true,
            adminToken = "AtlasAdminToken_2026",
            mdnsEnabled = true,
            mdnsServiceName = "Living Room.Box",
            tlsEnabled = true,
            thermalGuardEnabled = true,
            maxBatteryTempC = 42,
            lowBatteryGuardEnabled = true,
            minBatteryPercent = 20,
            extraMediaDir = "/sdcard/Music"
        )
        assertTrue(s.effectiveAdminTokenActive)
        val noCreds = s.toBackupSettings(includeCredentials = false)
        assertFalse(noCreds.adminTokenEnabled)
        assertEquals("", noCreds.adminToken)
        assertTrue(noCreds.tlsEnabled)
        assertEquals("Living Room Box", noCreds.mdnsServiceName)

        val withCreds = s.toBackupSettings(includeCredentials = true)
        assertTrue(withCreds.adminTokenEnabled)
        assertEquals("AtlasAdminToken_2026", withCreds.adminToken)

        // mDNS sanitization, media filenames, file size & HTTPS URL helper
        assertEquals("Atlas Server", sanitizeMdnsServiceName("   ...  "))
        assertTrue(isSupportedMediaFilename("album/track.FLAC"))
        assertFalse(isSupportedMediaFilename("script.sh"))
        assertEquals("song_1.mp3", sanitizeLocalMediaFilename("C:\\Music\\song:1.mp3"))
        assertEquals("1.5 MB", formatFileSize(1536L * 1024L))
        val addr = NetworkAddress("192.168.1.50", 8085, NetworkKind.WIFI)
        assertEquals("http://192.168.1.50:8085", addr.urlFor(false))
        assertEquals("https://192.168.1.50:8085", addr.urlFor(true))

        val cert = AtlasJson.decodeFromString(
            TlsCertInfo.serializer(),
            """{"exists":true,"custom":false,"fingerprint_sha256":"AA:BB","sans":["127.0.0.1","localhost"],"expired":false}"""
        )
        assertTrue(cert.exists && !cert.custom && cert.sans.size == 2)
    }
}
