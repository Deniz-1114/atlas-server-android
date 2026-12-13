package app.atlas.server.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.atlas.server.R
import app.atlas.server.data.ChannelPickerEntry
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.SmallIconButton
import app.atlas.server.ui.components.StatusBadge
import app.atlas.server.ui.theme.AtlasShapes
import app.atlas.server.ui.theme.AtlasThemeTokens
import kotlinx.coroutines.delay

/**
 * Channel search for the source picker.
 *
 * Asking a person to type "78TV.bg" was the wrong shape for this: they know the
 * channel as "78 TV", not as a catalogue id. So the picker starts here — a
 * searchable list of the channels the server actually has, showing only the ones
 * with more than one stream URL unless the person asks for all of them. Picking a
 * row opens [ChannelSourcesDialog] for that channel.
 */
@Composable
internal fun ChannelPickerDialog(
    entries: List<ChannelPickerEntry>,
    query: String,
    loading: Boolean,
    showAll: Boolean,
    catalogTotal: Int,
    onQueryChange: (String) -> Unit,
    onToggleShowAll: () -> Unit,
    onPick: (String) -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = colors.accent,
        unfocusedBorderColor = colors.cardBorder,
        focusedContainerColor = colors.surfaceVariant,
        unfocusedContainerColor = colors.surfaceVariant,
        focusedTextColor = colors.textPrimary,
        unfocusedTextColor = colors.textPrimary,
        cursorColor = colors.accent,
        focusedLabelColor = colors.accent,
        unfocusedLabelColor = colors.textSecondary
    )
    var localQuery by remember { mutableStateOf(query) }

    // Typing should not fire a catalog scan per keystroke.
    LaunchedEffect(localQuery) {
        if (localQuery == query) return@LaunchedEffect
        delay(220L)
        onQueryChange(localQuery)
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Surface(
            shape = AtlasShapes.Card,
            color = colors.surface,
            border = BorderStroke(1.dp, colors.cardBorder),
            tonalElevation = 8.dp,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 24.dp)
        ) {
            Column(modifier = Modifier.padding(16.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = stringResource(R.string.channel_picker_title),
                            color = colors.textPrimary,
                            fontSize = 17.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        Text(
                            text = stringResource(R.string.channel_picker_subtitle),
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            lineHeight = 16.sp
                        )
                    }
                    SmallIconButton(
                        icon = Icons.Rounded.Close,
                        contentDescription = stringResource(R.string.sources_close),
                        onClick = onDismiss,
                        size = 34.dp
                    )
                }

                Spacer(modifier = Modifier.height(10.dp))

                OutlinedTextField(
                    value = localQuery,
                    onValueChange = { localQuery = it.take(60) },
                    label = { Text(stringResource(R.string.channel_picker_search_label)) },
                    placeholder = { Text(stringResource(R.string.channel_picker_search_hint)) },
                    leadingIcon = { Icon(Icons.Rounded.Search, contentDescription = null) },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.fillMaxWidth()
                )

                Spacer(modifier = Modifier.height(8.dp))

                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    StatusBadge(
                        label = if (loading) stringResource(R.string.channel_picker_searching)
                        else stringResource(R.string.channel_picker_count, entries.size),
                        tint = colors.textSecondary
                    )
                    ActionPillButton(
                        text = if (showAll) stringResource(R.string.channel_picker_only_multi)
                        else stringResource(R.string.channel_picker_show_all),
                        variant = ButtonVariant.SECONDARY,
                        onClick = onToggleShowAll
                    )
                }

                Spacer(modifier = Modifier.height(8.dp))

                if (!loading && entries.isEmpty()) {
                    Text(
                        text = if (showAll) {
                            stringResource(R.string.channel_picker_empty)
                        } else {
                            stringResource(R.string.channel_picker_empty_multi)
                        },
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.sp,
                        modifier = Modifier.padding(vertical = 12.dp)
                    )
                    if (catalogTotal > 0) {
                        Text(
                            text = stringResource(R.string.channel_picker_catalog_note, catalogTotal),
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            lineHeight = 15.sp
                        )
                    }
                } else {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 400.dp)
                            .verticalScroll(rememberScrollState())
                    ) {
                        entries.forEach { entry ->
                            ChannelPickerRow(entry = entry, onClick = { onPick(entry.id) })
                        }
                    }
                }

                Spacer(modifier = Modifier.height(12.dp))

                ActionPillButton(
                    text = stringResource(R.string.sources_close),
                    variant = ButtonVariant.PRIMARY,
                    onClick = onDismiss
                )
            }
        }
    }
}

@Composable
private fun ChannelPickerRow(entry: ChannelPickerEntry, onClick: () -> Unit) {
    val colors = AtlasThemeTokens.colors
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(vertical = 8.dp, horizontal = 2.dp)
    ) {
        Surface(
            shape = CircleShape,
            color = colors.surfaceVariant,
            border = BorderStroke(1.dp, colors.cardBorder),
            modifier = Modifier.size(26.dp)
        ) {
            if (entry.favorite) {
                Icon(
                    imageVector = Icons.Rounded.Star,
                    contentDescription = null,
                    tint = colors.gold,
                    modifier = Modifier.padding(5.dp)
                )
            }
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = entry.name.ifBlank { entry.id },
                color = colors.textPrimary,
                fontSize = 13.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Text(
                text = buildString {
                    if (entry.group.isNotBlank()) append(entry.group)
                    if (entry.group.isNotBlank() && entry.lang.isNotBlank()) append(" · ")
                    if (entry.lang.isNotBlank()) append(entry.lang.uppercase())
                },
                color = colors.textSecondary,
                fontSize = 11.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
        StatusBadge(
            label = if (entry.pinned) {
                stringResource(R.string.channel_picker_pinned, entry.sources)
            } else {
                stringResource(R.string.channel_picker_source_count, entry.sources)
            },
            tint = if (entry.pinned) colors.success else colors.textSecondary,
            dot = entry.pinned
        )
    }
}
