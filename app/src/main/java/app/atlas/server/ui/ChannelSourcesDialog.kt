package app.atlas.server.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.atlas.server.R
import app.atlas.server.data.ChannelSourceChoice
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.SmallIconButton
import app.atlas.server.ui.components.StatusBadge
import app.atlas.server.ui.theme.AtlasShapes
import app.atlas.server.ui.theme.AtlasThemeTokens

/**
 * Per-channel source picker.
 *
 * The server hands /live/stream a single URL per channel, chosen either by the
 * resolver or by the pin set here. This screen is where that pin is set: it lists
 * every URL the channel carries (official, backups, playlist mirrors) and the
 * chosen one becomes what any player — VLC, TiviMate, the Atlas app — receives.
 */
@Composable
internal fun ChannelSourcesDialog(
    channelName: String,
    sources: List<ChannelSourceChoice>,
    loading: Boolean,
    onSelect: (String) -> Unit,
    onClear: () -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val pinned = sources.firstOrNull { it.pinned }
    val title = channelName.ifBlank { stringResource(R.string.sources_title) }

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
                            text = title,
                            color = colors.textPrimary,
                            fontSize = 17.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                        Text(
                            text = stringResource(R.string.sources_subtitle),
                            color = colors.textSecondary,
                            fontSize = 12.sp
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

                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    StatusBadge(
                        label = if (pinned != null) stringResource(R.string.sources_badge_pinned)
                            else stringResource(R.string.sources_badge_auto),
                        tint = if (pinned != null) colors.success else colors.textSecondary,
                        dot = pinned != null
                    )
                    StatusBadge(
                        label = stringResource(R.string.sources_count, sources.size),
                        tint = colors.textSecondary
                    )
                }

                Spacer(modifier = Modifier.height(10.dp))

                if (loading) {
                    Text(
                        text = stringResource(R.string.sources_loading),
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        modifier = Modifier.padding(vertical = 16.dp)
                    )
                } else if (sources.isEmpty()) {
                    Text(
                        text = stringResource(R.string.sources_empty),
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.sp,
                        modifier = Modifier.padding(vertical = 16.dp)
                    )
                } else {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 420.dp)
                            .verticalScroll(rememberScrollState())
                    ) {
                        sources.forEach { src ->
                            SourceRow(
                                source = src,
                                selected = src.pinned,
                                onClick = { onSelect(src.url) }
                            )
                            HorizontalDivider(
                                color = colors.cardBorder.copy(alpha = 0.35f),
                                thickness = 0.5.dp
                            )
                        }
                    }
                }

                Spacer(modifier = Modifier.height(12.dp))

                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    ActionPillButton(
                        text = stringResource(R.string.sources_auto_button),
                        variant = ButtonVariant.SECONDARY,
                        enabled = pinned != null,
                        onClick = onClear
                    )
                    ActionPillButton(
                        text = stringResource(R.string.sources_close),
                        variant = ButtonVariant.PRIMARY,
                        onClick = onDismiss
                    )
                }
            }
        }
    }
}

@Composable
private fun SourceRow(
    source: ChannelSourceChoice,
    selected: Boolean,
    onClick: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val fallbackLabel = stringResource(R.string.sources_fallback_label)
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
            color = if (selected) colors.accent else colors.surfaceVariant,
            border = BorderStroke(1.dp, if (selected) colors.accent else colors.cardBorder),
            modifier = Modifier.size(22.dp)
        ) {
            if (selected) {
                Icon(
                    imageVector = Icons.Rounded.Check,
                    contentDescription = null,
                    tint = colors.onAccent,
                    modifier = Modifier.padding(3.dp)
                )
            } else {
                Icon(
                    imageVector = Icons.Rounded.Link,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.padding(4.dp)
                )
            }
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = source.label.ifBlank { fallbackLabel },
                color = colors.textPrimary,
                fontSize = 13.5.sp,
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Text(
                text = hostOf(source.url),
                color = colors.textSecondary,
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

/** Just the host of a stream URL, so the list stays readable. */
private fun hostOf(url: String): String = runCatching {
    val u = java.net.URI(url.trim())
    buildString {
        append(u.host ?: url)
        val path = u.path.orEmpty()
        if (path.isNotEmpty() && path != "/") append(path)
    }
}.getOrDefault(url)
