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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.atlas.server.R
import app.atlas.server.data.BUILTIN_PLAYLIST_PRESETS
import app.atlas.server.data.CatalogStats
import app.atlas.server.data.CustomM3USource
import app.atlas.server.data.ServerSettings
import app.atlas.server.data.SourceMergeResult
import app.atlas.server.data.StreamHealthSummary
import app.atlas.server.data.deriveSourceNameFromUrl
import app.atlas.server.data.isValidHttpUrl
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.MetricTile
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
import java.util.UUID

private const val MAX_IMPORT_M3U_BYTES = 6 * 1024 * 1024

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun StreamsTabContent(
    settings: ServerSettings,
    catalogStats: CatalogStats?,
    healthSummary: StreamHealthSummary?,
    reloading: Boolean,
    onRefreshCatalog: () -> Unit,
    onStartHealthCheck: () -> Unit,
    onToggleIncludeNew: (Boolean) -> Unit,
    onToggleBuiltin: (String, Boolean) -> Unit,
    onAddCustomSource: (CustomM3USource) -> Unit,
    onToggleCustomSource: (String, Boolean) -> Unit,
    onRemoveCustomSource: (CustomM3USource) -> Unit,
    onNotify: (String) -> Unit
) {
    val context = LocalContext.current
    val colors = AtlasThemeTokens.colors
    val scope = rememberCoroutineScope()

    var nameInput by remember { mutableStateOf("") }
    var urlInput by remember { mutableStateOf("") }
    var importing by remember { mutableStateOf(false) }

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
                    SettingToggleRow(
                        title = preset.title,
                        description = preset.subtitle,
                        checked = isEnabled,
                        enabled = !reloading,
                        onCheckedChange = { checked -> onToggleBuiltin(preset.id, checked) }
                    )
                    if (isEnabled && result != null) {
                        SourceResultBadges(
                            result = result,
                            modifier = Modifier.padding(start = 4.dp, bottom = 4.dp)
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
