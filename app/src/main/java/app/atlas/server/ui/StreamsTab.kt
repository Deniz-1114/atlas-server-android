package app.atlas.server.ui

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.NetworkCheck
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.atlas.server.R
import app.atlas.server.data.AUTO_REFRESH_OPTIONS
import app.atlas.server.data.BUILTIN_PLAYLIST_PRESETS
import app.atlas.server.data.CatalogStats
import app.atlas.server.data.ChannelPrefsSummary
import app.atlas.server.data.CREDENTIAL_PRESET_IDS
import app.atlas.server.data.CustomM3USource
import app.atlas.server.data.NeterraAuthResult
import app.atlas.server.data.EPGStatus
import app.atlas.server.data.SchedulerStatus
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.SourceMergeResult
import app.atlas.server.data.StreamHealthSummary
import app.atlas.server.data.deriveSourceNameFromUrl
import app.atlas.server.data.isValidHttpUrl
import app.atlas.server.service.AtlasServerService
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.MetricTile
import app.atlas.server.ui.components.SelectableChip
import app.atlas.server.ui.components.ServerCard
import app.atlas.server.ui.components.SettingToggleRow
import app.atlas.server.ui.components.SmallIconButton
import app.atlas.server.ui.components.StatusBadge
import app.atlas.server.ui.theme.AtlasThemeTokens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.File
import java.text.DateFormat
import java.util.Date
import java.util.UUID

private const val MAX_IMPORT_M3U_BYTES = 6 * 1024 * 1024

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun StreamsTabContent(
    settings: ServerSettings,
    catalogStats: CatalogStats?,
    healthSummary: StreamHealthSummary?,
    epgStatus: EPGStatus?,
    schedulerStatus: SchedulerStatus?,
    prefsSummary: ChannelPrefsSummary?,
    reloading: Boolean,
    refreshingEpg: Boolean,
    onRefreshCatalog: () -> Unit,
    onStartHealthCheck: () -> Unit,
    onRefreshEpg: () -> Unit,
    onToggleIncludeNew: (Boolean) -> Unit,
    onToggleBuiltin: (String, Boolean) -> Unit,
    onAddCustomSource: (CustomM3USource) -> Unit,
    onToggleCustomSource: (String, Boolean) -> Unit,
    onRemoveCustomSource: (CustomM3USource) -> Unit,
    onSelectAutoRefreshHours: (Int) -> Unit,
    onToggleAutoHealthCheck: (Boolean) -> Unit,
    onToggleEpgRegion: (String) -> Unit,
    onAddCustomEpgUrl: (String) -> Unit,
    onRemoveCustomEpgUrl: (String) -> Unit,
    onPersistNeterraUsername: (String) -> Unit,
    onNotify: (String) -> Unit
) {
    val context = LocalContext.current
    val colors = AtlasThemeTokens.colors
    val scope = rememberCoroutineScope()

    var nameInput by remember { mutableStateOf("") }
    var urlInput by remember { mutableStateOf("") }
    var importing by remember { mutableStateOf(false) }

    // Neterra.TV account state. The password lives only in this composition
    // (and, after a successful sign-in, as a session cookie inside the Go
    // engine). It is cleared from the field as soon as it has been used.
    var neterraUser by remember { mutableStateOf("") }
    var neterraPass by remember { mutableStateOf("") }
    var neterraBusy by remember { mutableStateOf(false) }
    var neterraResult by remember { mutableStateOf<NeterraAuthResult?>(null) }
    var neterraStatus by remember { mutableStateOf<NeterraAuthResult?>(null) }

    LaunchedEffect(Unit) {
        neterraStatus = withContext(Dispatchers.IO) {
            AtlasServerService.getNeterraStatus()
        }
    }

    // Pre-fill the account field once the stored settings arrive, unless the
    // user has already typed something.
    LaunchedEffect(settings.neterraUsername) {
        if (settings.neterraUsername.isNotBlank() && neterraUser.isBlank()) {
            neterraUser = settings.neterraUsername
        }
    }

    val resultsById = remember(catalogStats) {
        catalogStats?.sources.orEmpty().associateBy { it.id }
    }

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = colors.accent,
        unfocusedBorderColor = colors.cardBorder,
        focusedLabelColor = colors.accent,
        unfocusedLabelColor = colors.textSecondary,
        focusedTextColor = colors.textPrimary,
        unfocusedTextColor = colors.textPrimary,
        cursorColor = colors.accent
    )

    val importLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            importing = true
            val outcome = withContext(Dispatchers.IO) {
                importM3UFromUri(context, uri, nameInput.trim())
            }
            importing = false
            outcome.onSuccess { source ->
                nameInput = ""
                onAddCustomSource(source)
            }.onFailure { err ->
                val msg = when (err.message) {
                    "TOO_LARGE" -> context.getString(R.string.streams_import_too_large)
                    "INVALID_M3U" -> context.getString(R.string.streams_import_invalid)
                    else -> context.getString(R.string.streams_import_failed, err.message ?: "error")
                }
                onNotify(msg)
            }
        }
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(14.dp),
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(bottom = 20.dp)
    ) {
        // 1. Overview & Refresh Card
        ServerCard {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.streams_overview_title),
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Spacer(modifier = Modifier.height(2.dp))
                    Text(
                        text = stringResource(R.string.streams_overview_desc),
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    )
                }
            }

            Spacer(modifier = Modifier.height(12.dp))

            Row(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                MetricTile(
                    label = stringResource(R.string.streams_stat_base),
                    value = catalogStats?.takeIf { it.totalChannels > 0 }?.baseChannels?.toString() ?: "—",
                    accent = colors.textPrimary,
                    modifier = Modifier.weight(1f)
                )
                MetricTile(
                    label = stringResource(R.string.streams_stat_mirrors),
                    value = catalogStats?.takeIf { it.totalChannels > 0 }?.let { "+${it.extraBackups}" } ?: "—",
                    accent = colors.accent,
                    modifier = Modifier.weight(1f)
                )
                MetricTile(
                    label = stringResource(R.string.streams_stat_extra),
                    value = catalogStats?.takeIf { it.totalChannels > 0 }?.let { "+${it.extraChannels}" } ?: "—",
                    accent = colors.success,
                    modifier = Modifier.weight(1f)
                )
            }

            Spacer(modifier = Modifier.height(12.dp))

            SettingToggleRow(
                title = stringResource(R.string.streams_include_new_title),
                description = stringResource(R.string.streams_include_new_desc),
                checked = settings.includeNewExtraChannels,
                enabled = !reloading,
                onCheckedChange = onToggleIncludeNew
            )

            Spacer(modifier = Modifier.height(10.dp))

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(if (reloading) R.string.streams_refreshing else R.string.streams_refresh),
                    icon = Icons.Rounded.Refresh,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !reloading,
                    onClick = onRefreshCatalog
                )
                val hs = healthSummary
                val scanning = hs?.running == true
                val healthLabel = when {
                    scanning && hs != null && hs.total > 0 ->
                        stringResource(R.string.streams_health_checking, hs.checked, hs.total)
                    scanning ->
                        stringResource(R.string.streams_health_preparing)
                    else ->
                        stringResource(R.string.streams_health_check)
                }
                ActionPillButton(
                    text = healthLabel,
                    icon = Icons.Rounded.NetworkCheck,
                    variant = ButtonVariant.SECONDARY,
                    enabled = !reloading && !scanning,
                    onClick = onStartHealthCheck
                )
                if (reloading || scanning) {
                    CircularProgressIndicator(
                        color = colors.accent,
                        strokeWidth = 2.dp,
                        modifier = Modifier
                            .size(18.dp)
                            .align(Alignment.CenterVertically)
                    )
                }
            }

            if (healthSummary != null && healthSummary.hasResults) {
                Spacer(modifier = Modifier.height(10.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    StatusBadge(
                        label = stringResource(R.string.streams_health_ok, healthSummary.okCount),
                        tint = colors.success,
                        dot = true
                    )
                    if (healthSummary.geoCount > 0) {
                        StatusBadge(
                            label = stringResource(R.string.streams_health_geo, healthSummary.geoCount),
                            tint = colors.gold
                        )
                    }
                    if (healthSummary.deadCount > 0) {
                        StatusBadge(
                            label = stringResource(R.string.streams_health_dead, healthSummary.deadCount),
                            tint = colors.error
                        )
                    }
                }
                Spacer(modifier = Modifier.height(4.dp))
                Text(
                    text = stringResource(R.string.streams_health_hint),
                    color = colors.textSecondary,
                    fontSize = 11.sp,
                    lineHeight = 15.sp
                )
            }
        }

        // 2. Built-in Public Free-to-Air Playlists
        ServerCard {
            Text(
                text = stringResource(R.string.streams_builtins_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = stringResource(R.string.streams_builtins_desc),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 16.sp
            )

            Spacer(modifier = Modifier.height(10.dp))

            BUILTIN_PLAYLIST_PRESETS.forEachIndexed { index, preset ->
                if (index > 0) {
                    HorizontalDivider(
                        color = colors.cardBorder.copy(alpha = 0.45f),
                        thickness = 0.75.dp,
                        modifier = Modifier.padding(vertical = 4.dp)
                    )
                }
                val isEnabled = preset.id in settings.enabledBuiltinPlaylists
                val result = resultsById[preset.id]
                Column(modifier = Modifier.fillMaxWidth()) {
                    val needsCredentials = preset.id in CREDENTIAL_PRESET_IDS
                    val configured = neterraStatus?.configured == true &&
                        neterraStatus?.sessionValid == true
                    SettingToggleRow(
                        title = preset.title,
                        description = preset.subtitle,
                        checked = isEnabled,
                        // A credentialed preset cannot be switched on before a
                        // session exists; the credentials form does that itself.
                        enabled = !reloading && (!needsCredentials || configured),
                        onCheckedChange = { checked -> onToggleBuiltin(preset.id, checked) }
                    )
                    if (isEnabled && result != null) {
                        SourceResultBadges(
                            result = result,
                            modifier = Modifier.padding(start = 4.dp, bottom = 4.dp)
                        )
                    }
                    if (needsCredentials) {
                        NeterraCredentialsBlock(
                            username = neterraUser,
                            password = neterraPass,
                            busy = neterraBusy,
                            result = neterraResult ?: neterraStatus,
                            fieldColors = fieldColors,
                            onUsernameChange = { neterraUser = it.take(128) },
                            onPasswordChange = { neterraPass = it },
                            onConnect = {
                                scope.launch {
                                    neterraBusy = true
                                    val result = withContext(Dispatchers.IO) {
                                        AtlasServerService.setNeterraCredentials(
                                            context,
                                            neterraUser.trim(),
                                            neterraPass
                                        )
                                    }
                                    neterraBusy = false
                                    neterraResult = result
                                    if (result.status == "ok") {
                                        // The password has done its job.
                                        neterraPass = ""
                                        val user = neterraUser.trim()
                                        onPersistNeterraUsername(user)
                                        neterraStatus = withContext(Dispatchers.IO) {
                                            AtlasServerService.getNeterraStatus()
                                        }
                                        onToggleBuiltin(preset.id, true)
                                        onNotify(
                                            "Neterra: ${result.channels} channels connected"
                                        )
                                    }
                                }
                            },
                            onDisconnect = {
                                scope.launch {
                                    neterraBusy = true
                                    withContext(Dispatchers.IO) {
                                        AtlasServerService.clearNeterraCredentials()
                                    }
                                    neterraBusy = false
                                    neterraPass = ""
                                    neterraResult = null
                                    neterraStatus = withContext(Dispatchers.IO) {
                                        AtlasServerService.getNeterraStatus()
                                    }
                                    onPersistNeterraUsername("")
                                    onToggleBuiltin(preset.id, false)
                                    onNotify("Neterra: disconnected")
                                }
                            }
                        )
                    }
                }
            }
        }

        // 3. Custom M3U Playlists (URL & Local File Import)
        ServerCard {
            Text(
                text = stringResource(R.string.streams_custom_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = stringResource(R.string.streams_custom_desc),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 16.sp
            )

            Spacer(modifier = Modifier.height(10.dp))

            OutlinedTextField(
                value = nameInput,
                onValueChange = { nameInput = it.take(48) },
                label = { Text(stringResource(R.string.streams_name_label)) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(8.dp))

            OutlinedTextField(
                value = urlInput,
                onValueChange = { urlInput = it.take(512) },
                label = { Text(stringResource(R.string.streams_url_label)) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Uri,
                    imeAction = ImeAction.Done
                ),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(10.dp))

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(R.string.streams_add_url),
                    icon = Icons.Rounded.Add,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !reloading && !importing && urlInput.isNotBlank(),
                    onClick = {
                        val trimmedUrl = urlInput.trim()
                        if (!isValidHttpUrl(trimmedUrl)) {
                            onNotify(context.getString(R.string.streams_url_invalid))
                            return@ActionPillButton
                        }
                        if (settings.customM3USources.any { it.kind == "url" && it.url.equals(trimmedUrl, ignoreCase = true) }) {
                            onNotify(context.getString(R.string.streams_url_duplicate))
                            return@ActionPillButton
                        }
                        val label = nameInput.trim().ifBlank { deriveSourceNameFromUrl(trimmedUrl) }
                        val id = "url_" + UUID.randomUUID().toString().replace("-", "").take(10)
                        nameInput = ""
                        urlInput = ""
                        onAddCustomSource(
                            CustomM3USource(
                                id = id,
                                name = label,
                                kind = "url",
                                url = trimmedUrl,
                                enabled = true
                            )
                        )
                    }
                )
                ActionPillButton(
                    text = stringResource(R.string.streams_import_file),
                    icon = Icons.Rounded.UploadFile,
                    variant = ButtonVariant.SECONDARY,
                    enabled = !reloading && !importing,
                    onClick = { importLauncher.launch(arrayOf("*/*")) }
                )
            }

            Spacer(modifier = Modifier.height(14.dp))

            if (settings.customM3USources.isEmpty()) {
                Text(
                    text = stringResource(R.string.streams_empty_custom),
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
            } else {
                settings.customM3USources.forEachIndexed { index, src ->
                    if (index > 0) {
                        HorizontalDivider(
                            color = colors.cardBorder.copy(alpha = 0.45f),
                            thickness = 0.75.dp,
                            modifier = Modifier.padding(vertical = 8.dp)
                        )
                    }
                    val result = resultsById[src.id]
                    Column(modifier = Modifier.fillMaxWidth()) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Icon(
                                imageVector = if (src.kind == "file") Icons.Rounded.Description else Icons.Rounded.Link,
                                contentDescription = null,
                                tint = colors.sky,
                                modifier = Modifier.size(18.dp)
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = src.name,
                                    color = colors.textPrimary,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                Text(
                                    text = if (src.kind == "file") {
                                        stringResource(R.string.streams_kind_file, src.fileName)
                                    } else {
                                        src.url
                                    },
                                    color = colors.textSecondary,
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            Switch(
                                checked = src.enabled,
                                enabled = !reloading,
                                onCheckedChange = { checked -> onToggleCustomSource(src.id, checked) },
                                colors = SwitchDefaults.colors(
                                    checkedThumbColor = colors.onAccent,
                                    checkedTrackColor = colors.accent,
                                    uncheckedThumbColor = colors.textSecondary,
                                    uncheckedTrackColor = colors.surfaceVariant,
                                    uncheckedBorderColor = colors.cardBorder
                                )
                            )
                            Spacer(modifier = Modifier.width(2.dp))
                            SmallIconButton(
                                icon = Icons.Rounded.DeleteOutline,
                                contentDescription = stringResource(R.string.streams_remove_cd),
                                tint = colors.error,
                                enabled = !reloading,
                                onClick = { onRemoveCustomSource(src) },
                                size = 34.dp
                            )
                        }
                        if (src.enabled && result != null) {
                            Spacer(modifier = Modifier.height(6.dp))
                            SourceResultBadges(result = result, modifier = Modifier.padding(start = 26.dp))
                        }
                    }
                }
            }

            Spacer(modifier = Modifier.height(12.dp))
            Text(
                text = stringResource(R.string.streams_note),
                color = colors.textSecondary,
                fontSize = 11.sp,
                lineHeight = 16.sp
            )

            if (prefsSummary != null && prefsSummary.totalOverrides > 0) {
                Spacer(modifier = Modifier.height(8.dp))
                StatusBadge(
                    label = stringResource(
                        R.string.streams_prefs_summary,
                        prefsSummary.favoriteCount,
                        prefsSummary.hiddenCount,
                        prefsSummary.renamedCount
                    ),
                    tint = colors.gold
                )
            }
        }

        // 4. Auto-Refresh Schedule
        ServerCard {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Rounded.Schedule,
                    contentDescription = null,
                    tint = colors.accent,
                    modifier = Modifier.size(18.dp)
                )
                Text(
                    text = stringResource(R.string.streams_schedule_title),
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = stringResource(R.string.streams_schedule_subtitle),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 17.sp
            )
            Spacer(modifier = Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                AUTO_REFRESH_OPTIONS.forEach { hours ->
                    val label = if (hours == 0) {
                        stringResource(R.string.streams_schedule_off)
                    } else {
                        stringResource(R.string.streams_schedule_hours, hours)
                    }
                    SelectableChip(
                        label = label,
                        selected = settings.autoRefreshHours == hours,
                        onClick = { onSelectAutoRefreshHours(hours) }
                    )
                }
            }
            Spacer(modifier = Modifier.height(10.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                Text(
                    text = stringResource(R.string.streams_schedule_auto_health),
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    modifier = Modifier.weight(1f)
                )
                Switch(
                    checked = settings.autoHealthCheck,
                    enabled = settings.autoRefreshHours > 0 && !reloading,
                    onCheckedChange = onToggleAutoHealthCheck,
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = colors.onAccent,
                        checkedTrackColor = colors.accent
                    )
                )
            }
            val nextUnix = schedulerStatus?.nextRunAt ?: 0L
            val schedNote = if (settings.autoRefreshHours <= 0) {
                stringResource(R.string.streams_schedule_disabled)
            } else if (nextUnix > 0L) {
                val formatted = remember(nextUnix) {
                    DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT)
                        .format(Date(nextUnix * 1000L))
                }
                stringResource(R.string.streams_schedule_next, formatted)
            } else {
                ""
            }
            if (schedNote.isNotBlank()) {
                Spacer(modifier = Modifier.height(4.dp))
                Text(
                    text = schedNote,
                    color = colors.textSecondary,
                    fontSize = 11.sp
                )
            }
        }

        // 5. Regional & Custom TV Guide (EPG) Sources
        var epgUrlInput by remember { mutableStateOf("") }
        val autoAz = "freetv_az" in settings.enabledBuiltinPlaylists || "iptv_org_az" in settings.enabledBuiltinPlaylists
        val autoBg = "freetv_bg" in settings.enabledBuiltinPlaylists ||
            "iptv_org_bg" in settings.enabledBuiltinPlaylists ||
            "bgtv_seirsanduk" in settings.enabledBuiltinPlaylists
        val autoCy = "iptv_org_cy" in settings.enabledBuiltinPlaylists

        ServerCard {
            Text(
                text = stringResource(R.string.streams_epg_title),
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = stringResource(R.string.streams_epg_subtitle),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 17.sp
            )
            Spacer(modifier = Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                StatusBadge(
                    label = if ((epgStatus?.channelsMatched ?: 0) > 0) {
                        stringResource(
                            R.string.streams_epg_stats,
                            epgStatus?.channelsMatched ?: 0,
                            epgStatus?.totalProgrammes ?: 0
                        )
                    } else {
                        stringResource(R.string.streams_epg_empty)
                    },
                    tint = if ((epgStatus?.channelsMatched ?: 0) > 0) colors.success else colors.textSecondary,
                    dot = (epgStatus?.channelsMatched ?: 0) > 0
                )
            }
            Spacer(modifier = Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                StatusBadge(
                    label = stringResource(R.string.streams_epg_tr_always),
                    tint = colors.success
                )
                listOf(
                    Triple("az", "AZ", autoAz),
                    Triple("bg", "BG", autoBg),
                    Triple("cy", "CY", autoCy)
                ).forEach { (code, tag, isAuto) ->
                    val manual = code in settings.enabledEpgRegions
                    SelectableChip(
                        label = if (isAuto) stringResource(R.string.streams_epg_region_auto, tag) else tag,
                        selected = isAuto || manual,
                        onClick = { onToggleEpgRegion(code) }
                    )
                }
            }
            Spacer(modifier = Modifier.height(10.dp))
            OutlinedTextField(
                value = epgUrlInput,
                onValueChange = { epgUrlInput = it.take(512) },
                label = { Text(stringResource(R.string.streams_epg_url_label)) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Uri,
                    imeAction = ImeAction.Done
                ),
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(8.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(R.string.streams_epg_add),
                    icon = Icons.Rounded.Add,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !reloading && epgUrlInput.isNotBlank(),
                    onClick = {
                        val trimmed = epgUrlInput.trim()
                        if (!isValidHttpUrl(trimmed)) {
                            onNotify(context.getString(R.string.streams_url_invalid))
                            return@ActionPillButton
                        }
                        if (settings.customEpgUrls.any { it.equals(trimmed, ignoreCase = true) }) {
                            onNotify(context.getString(R.string.streams_epg_duplicate))
                            return@ActionPillButton
                        }
                        epgUrlInput = ""
                        onAddCustomEpgUrl(trimmed)
                    }
                )
                ActionPillButton(
                    text = stringResource(if (refreshingEpg) R.string.streams_epg_refreshing else R.string.streams_epg_refresh),
                    icon = Icons.Rounded.Refresh,
                    variant = ButtonVariant.SECONDARY,
                    enabled = !refreshingEpg && !reloading,
                    onClick = onRefreshEpg
                )
                if (refreshingEpg) {
                    CircularProgressIndicator(
                        color = colors.accent,
                        strokeWidth = 2.dp,
                        modifier = Modifier
                            .size(18.dp)
                            .align(Alignment.CenterVertically)
                    )
                }
            }
            if (settings.customEpgUrls.isNotEmpty()) {
                Spacer(modifier = Modifier.height(10.dp))
                settings.customEpgUrls.forEachIndexed { idx, url ->
                    if (idx > 0) {
                        HorizontalDivider(color = colors.cardBorder.copy(alpha = 0.45f))
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 6.dp)
                    ) {
                        Text(
                            text = url,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontFamily = FontFamily.Monospace,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        SmallIconButton(
                            icon = Icons.Rounded.DeleteOutline,
                            contentDescription = stringResource(R.string.streams_remove_cd),
                            tint = colors.error,
                            enabled = !reloading,
                            onClick = { onRemoveCustomEpgUrl(url) },
                            size = 32.dp
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SourceResultBadges(
    result: SourceMergeResult,
    modifier: Modifier = Modifier
) {
    val colors = AtlasThemeTokens.colors
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
        modifier = modifier
    ) {
        if (result.error.isNotBlank()) {
            StatusBadge(
                label = stringResource(R.string.streams_result_error, result.error),
                tint = colors.error
            )
        } else if (result.updatedAt > 0L) {
            StatusBadge(
                label = stringResource(R.string.streams_result_ok, result.backupsAdded, result.channelsAdded),
                tint = if (result.backupsAdded > 0 || result.channelsAdded > 0) colors.success else colors.sky
            )
            if (result.fromCache) {
                StatusBadge(
                    label = stringResource(R.string.streams_result_cached),
                    tint = colors.gold
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NeterraCredentialsBlock(
    username: String,
    password: String,
    busy: Boolean,
    result: NeterraAuthResult?,
    fieldColors: androidx.compose.material3.TextFieldColors,
    onUsernameChange: (String) -> Unit,
    onPasswordChange: (String) -> Unit,
    onConnect: () -> Unit,
    onDisconnect: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val connected = result?.status == "ok"

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 4.dp, top = 6.dp, bottom = 8.dp)
    ) {
        val statusLabel: String
        val statusTint: androidx.compose.ui.graphics.Color
        when (result?.status) {
            "no_subscription" -> {
                statusLabel = "Subscription not active on this account"
                statusTint = colors.gold
            }
            "bad_credentials" -> {
                statusLabel = "Wrong username or password"
                statusTint = colors.error
            }
            "unreachable" -> {
                statusLabel = "neterra.tv unreachable"
                statusTint = colors.error
            }
            "ok" -> {
                statusLabel = if (result.channels > 0) {
                    "Connected · ${result.channels} channels"
                } else {
                    "Connected"
                }
                statusTint = colors.success
            }
            else -> {
                statusLabel = "Not connected"
                statusTint = colors.textSecondary
            }
        }
        StatusBadge(label = statusLabel, tint = statusTint, dot = true)

        // "unreachable" covers several failures (no network, a changed sign-in
        // page, an HTTP error), so the underlying reason is shown rather than
        // left to guesswork.
        if (!connected && !result?.error.isNullOrBlank()) {
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = result!!.error,
                color = colors.textSecondary,
                fontSize = 11.sp,
                lineHeight = 15.sp,
                fontFamily = FontFamily.Monospace
            )
        }

        if (connected && result != null && result.expiresIn > 0) {
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = "Session renews in ${result.expiresIn / 60} min",
                color = colors.textSecondary,
                fontSize = 11.sp
            )
        }

        Spacer(modifier = Modifier.height(8.dp))

        OutlinedTextField(
            value = username,
            onValueChange = onUsernameChange,
            label = { Text("Username") },
            singleLine = true,
            enabled = !busy,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
            colors = fieldColors,
            modifier = Modifier.fillMaxWidth()
        )

        Spacer(modifier = Modifier.height(8.dp))

        OutlinedTextField(
            value = password,
            onValueChange = onPasswordChange,
            label = { Text("Password") },
            singleLine = true,
            enabled = !busy,
            visualTransformation = PasswordVisualTransformation(),
            keyboardOptions = KeyboardOptions(
                keyboardType = KeyboardType.Password,
                imeAction = ImeAction.Done
            ),
            colors = fieldColors,
            modifier = Modifier.fillMaxWidth()
        )

        Spacer(modifier = Modifier.height(10.dp))

        if (busy) {
            CircularProgressIndicator(
                modifier = Modifier.size(20.dp),
                color = colors.accent,
                strokeWidth = 2.dp
            )
        } else {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = if (connected) "Reconnect" else "Connect",
                    icon = Icons.Rounded.NetworkCheck,
                    enabled = username.isNotBlank() && password.isNotBlank(),
                    onClick = onConnect
                )
                if (connected || result?.configured == true) {
                    ActionPillButton(
                        text = "Disconnect",
                        onClick = onDisconnect,
                        icon = Icons.Rounded.DeleteOutline,
                        variant = ButtonVariant.SECONDARY
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(6.dp))
        Text(
            text = "Your subscription is used from this device only. " +
                "The password is never stored — only the resulting session.",
            color = colors.textSecondary,
            fontSize = 10.sp,
            lineHeight = 14.sp
        )
    }
}

private fun importM3UFromUri(
    context: Context,
    uri: Uri,
    customLabel: String
): Result<CustomM3USource> = runCatching {
    val displayName = resolveDisplayName(context, uri) ?: "imported.m3u"
    val bytes = context.contentResolver.openInputStream(uri)?.use { input ->
        val buffer = ByteArray(16 * 1024)
        val out = ByteArrayOutputStream()
        var total = 0
        while (true) {
            val n = input.read(buffer)
            if (n <= 0) break
            total += n
            if (total > MAX_IMPORT_M3U_BYTES) error("TOO_LARGE")
            out.write(buffer, 0, n)
        }
        out.toByteArray()
    } ?: error("Could not read file")

    val text = bytes.toString(Charsets.UTF_8)
    if (!text.contains("#EXTINF", ignoreCase = true)) {
        error("INVALID_M3U")
    }

    val id = "file_" + UUID.randomUUID().toString().replace("-", "").take(10)
    val safeFileName = "$id.m3u"
    val m3uDir = File(context.filesDir, "m3u").apply { mkdirs() }
    File(m3uDir, safeFileName).writeBytes(bytes)

    val label = customLabel.ifBlank {
        displayName.removeSuffix(".m3u8").removeSuffix(".m3u").trim().ifBlank { "Local M3U" }
    }
    CustomM3USource(
        id = id,
        name = label,
        kind = "file",
        fileName = safeFileName,
        enabled = true
    )
}

private fun resolveDisplayName(context: Context, uri: Uri): String? = runCatching {
    context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
        if (cursor.moveToFirst()) {
            val idx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
            if (idx >= 0) cursor.getString(idx) else null
        } else null
    }
}.getOrNull()
