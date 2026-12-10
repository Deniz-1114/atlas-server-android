package app.atlas.server.ui

import androidx.compose.foundation.BorderStroke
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.AudioFile
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.QrCode2
import androidx.compose.material.icons.rounded.Radio
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Save
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material.icons.rounded.VideoFile
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.atlas.server.R
import app.atlas.server.data.LocalMediaItem
import app.atlas.server.data.RadioStationItem
import app.atlas.server.data.formatFileSize
import app.atlas.server.data.isValidHttpUrl
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.ServerCard
import app.atlas.server.ui.components.SmallIconButton
import app.atlas.server.ui.theme.AtlasShapes
import app.atlas.server.ui.theme.AtlasThemeTokens
import java.net.URLEncoder

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MediaRadioTabContent(
    activeBaseUrl: String,
    extraMediaDir: String,
    localMedia: List<LocalMediaItem>,
    radioStations: List<RadioStationItem>,
    importingMedia: Boolean,
    onRefresh: () -> Unit,
    onImportMediaFiles: () -> Unit,
    onDeleteLocalMedia: (LocalMediaItem) -> Unit,
    onSaveExtraMediaDir: (String) -> Unit,
    onAddRadioStation: (name: String, url: String, genre: String, country: String) -> Unit,
    onToggleRadioStation: (id: String, enabled: Boolean) -> Unit,
    onDeleteRadioStation: (RadioStationItem) -> Unit,
    radioCountry: String = "TR",
    onRadioCountryChange: (String) -> Unit = {},
    onRefreshRadioCatalog: () -> Unit = {},
    refreshRadioCatalogBusy: Boolean = false,
    radioDiscoverResults: List<RadioStationItem> = emptyList(),
    radioDiscoverBusy: Boolean = false,
    onSearchRadioDiscover: (query: String) -> Unit = {},
    onImportRadioStation: (RadioStationItem) -> Unit = {},
    onCopy: (label: String, value: String) -> Unit,
    onShowQr: (title: String, desc: String, url: String) -> Unit
) {
    val colors = AtlasThemeTokens.colors

    var extraDirInput by remember(extraMediaDir) { mutableStateOf(extraMediaDir) }
    var stationName by remember { mutableStateOf("") }
    var stationUrl by remember { mutableStateOf("") }
    var stationGenre by remember { mutableStateOf("") }
    var stationCountry by remember { mutableStateOf("") }
    var countryInput by remember(radioCountry) { mutableStateOf(radioCountry) }
    var discoverQuery by remember { mutableStateOf("") }

    val extraDirDirty = extraDirInput.trim() != extraMediaDir.trim()
    val urlValid = stationUrl.isBlank() || isValidHttpUrl(stationUrl)
    val canAddStation = stationName.trim().isNotEmpty() && isValidHttpUrl(stationUrl)

    val audioCount = remember(localMedia) { localMedia.count { it.kind == "audio" } }
    val videoCount = remember(localMedia) { localMedia.count { it.kind == "video" } }
    val totalBytes = remember(localMedia) { localMedia.sumOf { it.sizeBytes } }
    val enabledRadioCount = remember(radioStations) { radioStations.count { it.enabled } }

    val mediaM3uUrl = "$activeBaseUrl/media.m3u"
    val radioM3uUrl = "$activeBaseUrl/radio.m3u"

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
        // 1. Local Media & Music Server Card
        ServerCard {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.media_card_title),
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Text(
                        text = stringResource(
                            R.string.media_stats_line,
                            audioCount,
                            videoCount,
                            formatFileSize(totalBytes)
                        ),
                        color = colors.textSecondary,
                        fontSize = 12.sp
                    )
                }
                val epMediaTitle = stringResource(R.string.ep_media_playlist)
                val epMediaDesc = stringResource(R.string.ep_media_desc)
                SmallIconButton(
                    icon = Icons.Rounded.QrCode2,
                    contentDescription = stringResource(R.string.action_show_qr),
                    onClick = { onShowQr(epMediaTitle, epMediaDesc, mediaM3uUrl) },
                    size = 32.dp
                )
                Spacer(modifier = Modifier.size(6.dp))
                SmallIconButton(
                    icon = Icons.Rounded.ContentCopy,
                    contentDescription = stringResource(R.string.action_copy),
                    onClick = { onCopy(epMediaTitle, mediaM3uUrl) },
                    size = 32.dp
                )
                Spacer(modifier = Modifier.size(6.dp))
                SmallIconButton(
                    icon = Icons.Rounded.Refresh,
                    contentDescription = stringResource(R.string.action_refresh),
                    onClick = onRefresh,
                    size = 32.dp
                )
            }

            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = stringResource(R.string.media_card_subtitle),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 17.sp
            )

            Spacer(modifier = Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ActionPillButton(
                    text = stringResource(
                        if (importingMedia) R.string.media_importing else R.string.media_import_action
                    ),
                    icon = Icons.Rounded.UploadFile,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !importingMedia,
                    onClick = onImportMediaFiles
                )
                if (importingMedia) {
                    CircularProgressIndicator(
                        color = colors.accent,
                        strokeWidth = 2.dp,
                        modifier = Modifier
                            .size(18.dp)
                            .align(Alignment.CenterVertically)
                    )
                }
            }

            Spacer(modifier = Modifier.height(12.dp))
            OutlinedTextField(
                value = extraDirInput,
                onValueChange = { extraDirInput = it },
                label = { Text(stringResource(R.string.media_extra_dir_label)) },
                placeholder = { Text("/sdcard/Music") },
                singleLine = true,
                colors = fieldColors,
                textStyle = androidx.compose.ui.text.TextStyle(
                    fontFamily = FontFamily.Monospace,
                    fontSize = 12.sp
                ),
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(6.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Text(
                    text = stringResource(R.string.media_extra_dir_hint),
                    color = colors.textSecondary,
                    fontSize = 11.sp,
                    modifier = Modifier.weight(1f)
                )
                ActionPillButton(
                    text = stringResource(R.string.media_extra_dir_save),
                    icon = Icons.Rounded.Save,
                    variant = if (extraDirDirty) ButtonVariant.PRIMARY else ButtonVariant.SECONDARY,
                    enabled = extraDirDirty,
                    onClick = { onSaveExtraMediaDir(extraDirInput.trim()) }
                )
            }

            Spacer(modifier = Modifier.height(12.dp))
            HorizontalDivider(color = colors.cardBorder.copy(alpha = 0.5f), thickness = 0.75.dp)
            Spacer(modifier = Modifier.height(10.dp))

            if (localMedia.isEmpty()) {
                Text(
                    text = stringResource(R.string.media_empty),
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 17.sp
                )
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    localMedia.forEach { item ->
                        val encodedName = runCatching {
                            URLEncoder.encode(item.name, "UTF-8").replace("+", "%20")
                        }.getOrDefault(item.name)
                        val fileUrl = "$activeBaseUrl/media/file/${item.id}/$encodedName"
                        Surface(
                            shape = AtlasShapes.Control,
                            color = colors.surfaceVariant.copy(alpha = 0.45f),
                            border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.6f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp)
                            ) {
                                Icon(
                                    imageVector = if (item.kind == "video") Icons.Rounded.VideoFile else Icons.Rounded.AudioFile,
                                    contentDescription = null,
                                    tint = if (item.kind == "video") colors.sky else colors.accent,
                                    modifier = Modifier.size(20.dp)
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = item.name,
                                        color = colors.textPrimary,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    Text(
                                        text = "${item.folder} • ${formatFileSize(item.sizeBytes)}",
                                        color = colors.textSecondary,
                                        fontSize = 11.sp
                                    )
                                }
                                SmallIconButton(
                                    icon = Icons.Rounded.ContentCopy,
                                    contentDescription = stringResource(R.string.action_copy),
                                    onClick = { onCopy(item.name, fileUrl) },
                                    size = 30.dp
                                )
                                if (item.deletable) {
                                    SmallIconButton(
                                        icon = Icons.Rounded.DeleteOutline,
                                        contentDescription = stringResource(R.string.action_delete),
                                        onClick = { onDeleteLocalMedia(item) },
                                        size = 30.dp
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        // 2. Internet Radio Card
        ServerCard {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.radio_card_title),
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Text(
                        text = stringResource(
                            R.string.radio_stats_line,
                            enabledRadioCount,
                            radioStations.size
                        ),
                        color = colors.textSecondary,
                        fontSize = 12.sp
                    )
                }
                val epRadioTitle = stringResource(R.string.ep_radio_playlist)
                val epRadioDesc = stringResource(R.string.ep_radio_desc)
                SmallIconButton(
                    icon = Icons.Rounded.QrCode2,
                    contentDescription = stringResource(R.string.action_show_qr),
                    onClick = { onShowQr(epRadioTitle, epRadioDesc, radioM3uUrl) },
                    size = 32.dp
                )
                Spacer(modifier = Modifier.size(6.dp))
                SmallIconButton(
                    icon = Icons.Rounded.ContentCopy,
                    contentDescription = stringResource(R.string.action_copy),
                    onClick = { onCopy(epRadioTitle, radioM3uUrl) },
                    size = 32.dp
                )
            }

            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = stringResource(R.string.radio_card_subtitle),
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 17.sp
            )

            Spacer(modifier = Modifier.height(10.dp))
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                OutlinedTextField(
                    value = countryInput,
                    onValueChange = { countryInput = it.uppercase().take(5) },
                    label = { Text(stringResource(R.string.radio_catalog_country_label)) },
                    placeholder = { Text(stringResource(R.string.radio_catalog_country_hint)) },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.weight(1f)
                )
                ActionPillButton(
                    text = stringResource(R.string.radio_catalog_apply),
                    icon = Icons.Rounded.Save,
                    variant = ButtonVariant.SECONDARY,
                    enabled = countryInput.trim().isNotEmpty() &&
                        countryInput.trim().uppercase() != radioCountry.uppercase(),
                    onClick = { onRadioCountryChange(countryInput.trim().uppercase()) }
                )
            }
            Spacer(modifier = Modifier.height(8.dp))
            if (refreshRadioCatalogBusy) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(16.dp),
                        strokeWidth = 2.dp,
                        color = colors.accent
                    )
                    Text(
                        text = stringResource(R.string.radio_catalog_refreshing),
                        color = colors.textSecondary,
                        fontSize = 12.sp
                    )
                }
            } else {
                ActionPillButton(
                    text = stringResource(R.string.action_refresh),
                    icon = Icons.Rounded.Refresh,
                    variant = ButtonVariant.SECONDARY,
                    onClick = onRefreshRadioCatalog
                )
            }

            Spacer(modifier = Modifier.height(10.dp))
            OutlinedTextField(
                value = stationName,
                onValueChange = { stationName = it },
                label = { Text(stringResource(R.string.radio_name_label)) },
                singleLine = true,
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(8.dp))
            OutlinedTextField(
                value = stationUrl,
                onValueChange = { stationUrl = it },
                label = { Text(stringResource(R.string.radio_url_label)) },
                placeholder = { Text("https://.../stream.mp3") },
                singleLine = true,
                isError = !urlValid,
                colors = fieldColors,
                textStyle = androidx.compose.ui.text.TextStyle(
                    fontFamily = FontFamily.Monospace,
                    fontSize = 12.sp
                ),
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(8.dp))
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                OutlinedTextField(
                    value = stationGenre,
                    onValueChange = { stationGenre = it },
                    label = { Text(stringResource(R.string.radio_genre_label)) },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.weight(1.4f)
                )
                OutlinedTextField(
                    value = stationCountry,
                    onValueChange = { stationCountry = it.take(6).uppercase() },
                    label = { Text(stringResource(R.string.radio_country_label)) },
                    placeholder = { Text("TR / BG") },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.weight(0.8f)
                )
            }
            Spacer(modifier = Modifier.height(8.dp))
            ActionPillButton(
                text = stringResource(R.string.radio_add_action),
                icon = Icons.Rounded.Add,
                variant = if (canAddStation) ButtonVariant.PRIMARY else ButtonVariant.SECONDARY,
                enabled = canAddStation,
                onClick = {
                    onAddRadioStation(
                        stationName.trim(),
                        stationUrl.trim(),
                        stationGenre.trim(),
                        stationCountry.trim()
                    )
                    stationName = ""
                    stationUrl = ""
                    stationGenre = ""
                    stationCountry = ""
                }
            )

            Spacer(modifier = Modifier.height(12.dp))
            HorizontalDivider(color = colors.cardBorder.copy(alpha = 0.5f), thickness = 0.75.dp)
            Spacer(modifier = Modifier.height(10.dp))

            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                radioStations.forEach { st ->
                    Surface(
                        shape = AtlasShapes.Control,
                        color = colors.surfaceVariant.copy(alpha = if (st.enabled) 0.5f else 0.25f),
                        border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.55f)),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.Radio,
                                contentDescription = null,
                                tint = if (st.enabled) colors.accent else colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = if (st.country.isNotBlank()) "${st.name} • ${st.country}" else st.name,
                                    color = colors.textPrimary,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                Text(
                                    text = listOf(
                                        st.genre.ifBlank { st.url },
                                        st.subtitle
                                    ).filter { it.isNotBlank() }.joinToString(" · "),
                                    color = colors.textSecondary,
                                    fontSize = 11.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            SmallIconButton(
                                icon = Icons.Rounded.ContentCopy,
                                contentDescription = stringResource(R.string.action_copy),
                                onClick = { onCopy(st.name, st.url) },
                                size = 28.dp
                            )
                            if (!st.builtin) {
                                SmallIconButton(
                                    icon = Icons.Rounded.DeleteOutline,
                                    contentDescription = stringResource(R.string.action_delete),
                                    onClick = { onDeleteRadioStation(st) },
                                    size = 28.dp
                                )
                            }
                            Switch(
                                checked = st.enabled,
                                onCheckedChange = { onToggleRadioStation(st.id, it) },
                                colors = SwitchDefaults.colors(
                                    checkedThumbColor = colors.background,
                                    checkedTrackColor = colors.accent
                                )
                            )
                        }
                    }
                }
            }

            Spacer(modifier = Modifier.height(12.dp))
            HorizontalDivider(color = colors.cardBorder.copy(alpha = 0.5f), thickness = 0.75.dp)
            Spacer(modifier = Modifier.height(10.dp))

            Text(
                text = stringResource(R.string.radio_discover_title),
                color = colors.textPrimary,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(modifier = Modifier.height(6.dp))
            OutlinedTextField(
                value = discoverQuery,
                onValueChange = { discoverQuery = it },
                label = { Text(stringResource(R.string.radio_discover_hint)) },
                singleLine = true,
                colors = fieldColors,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(8.dp))
            if (radioDiscoverBusy) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(16.dp),
                        strokeWidth = 2.dp,
                        color = colors.accent
                    )
                }
            } else {
                ActionPillButton(
                    text = stringResource(R.string.radio_discover_search),
                    icon = Icons.Rounded.Search,
                    variant = ButtonVariant.SECONDARY,
                    enabled = discoverQuery.trim().length >= 2,
                    onClick = { onSearchRadioDiscover(discoverQuery.trim()) }
                )
            }

            if (radioDiscoverResults.isNotEmpty()) {
                Spacer(modifier = Modifier.height(8.dp))
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    radioDiscoverResults.forEach { st ->
                        Surface(
                            shape = AtlasShapes.Control,
                            color = colors.surfaceVariant.copy(alpha = 0.35f),
                            border = BorderStroke(1.dp, colors.cardBorder.copy(alpha = 0.45f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp)
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = if (st.country.isNotBlank()) "${st.name} • ${st.country}" else st.name,
                                        color = colors.textPrimary,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    Text(
                                        text = listOf(st.genre, st.subtitle)
                                            .filter { it.isNotBlank() }
                                            .joinToString(" · "),
                                        color = colors.textSecondary,
                                        fontSize = 11.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                SmallIconButton(
                                    icon = Icons.Rounded.Add,
                                    contentDescription = stringResource(R.string.radio_discover_import),
                                    onClick = { onImportRadioStation(st) },
                                    size = 28.dp
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}
