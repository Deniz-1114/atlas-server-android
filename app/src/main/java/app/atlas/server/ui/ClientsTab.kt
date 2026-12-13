package app.atlas.server.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Tv
import androidx.compose.material3.Icon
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
import app.atlas.server.R
import app.atlas.server.data.ClientSession
import app.atlas.server.data.ClientsSnapshot
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.ServerCard
import app.atlas.server.ui.components.StatusBadge
import app.atlas.server.ui.theme.AtlasThemeTokens
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * "Bağlı istemciler" — which players are talking to the server, and what they are
 * playing. The server keeps a short log, so a player that just disconnected is
 * still listed (greyed) for a while; that is what makes the screen answer "what
 * was that stream playing in".
 */
@Composable
internal fun ClientsTabContent(
    snapshot: ClientsSnapshot?,
    refreshing: Boolean,
    onRefresh: () -> Unit,
    onClear: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    val clients = snapshot?.clients.orEmpty()
    val active = clients.filter { it.active }
    val recent = clients.filterNot { it.active }

    Column(
        verticalArrangement = Arrangement.spacedBy(14.dp),
        modifier = Modifier
            .fillMaxWidth()
            .padding(bottom = 20.dp)
    ) {
        ServerCard {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.clients_title),
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Text(
                        text = stringResource(R.string.clients_subtitle),
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    )
                }
                Icon(
                    imageVector = Icons.Rounded.Tv,
                    contentDescription = null,
                    tint = colors.accent
                )
            }
            Spacer(modifier = Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                StatusBadge(
                    label = stringResource(R.string.clients_active_count, active.size),
                    tint = if (active.isEmpty()) colors.textSecondary else colors.success,
                    dot = active.isNotEmpty()
                )
                StatusBadge(label = stringResource(R.string.clients_log_count, clients.size), tint = colors.textSecondary)
                if (snapshot != null && snapshot.updatedAt > 0L) {
                    StatusBadge(
                        label = stringResource(R.string.clients_updated, timeOf(snapshot.updatedAt)),
                        tint = colors.textSecondary
                    )
                }
            }
            Spacer(modifier = Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                ActionPillButton(
                    text = if (refreshing) stringResource(R.string.clients_refreshing)
                    else stringResource(R.string.clients_refresh),
                    icon = Icons.Rounded.Refresh,
                    variant = ButtonVariant.PRIMARY,
                    enabled = !refreshing,
                    onClick = onRefresh
                )
                ActionPillButton(
                    text = stringResource(R.string.clients_clear),
                    variant = ButtonVariant.SECONDARY,
                    enabled = clients.isNotEmpty(),
                    onClick = onClear
                )
            }
        }

        if (clients.isEmpty()) {
            ServerCard {
                Text(
                    text = stringResource(R.string.clients_empty_title),
                    color = colors.textPrimary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium
                )
                Spacer(modifier = Modifier.height(4.dp))
                Text(
                    text = stringResource(R.string.clients_empty_body),
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 16.sp
                )
            }
        } else {
            if (active.isNotEmpty()) {
                ClientSection(title = stringResource(R.string.clients_section_active), clients = active)
            }
            if (recent.isNotEmpty()) {
                ClientSection(title = stringResource(R.string.clients_section_recent), clients = recent)
            }
        }
    }
}

@Composable
private fun ClientSection(title: String, clients: List<ClientSession>) {
    ServerCard {
        Text(
            text = "$title (${clients.size})",
            color = AtlasThemeTokens.colors.textPrimary,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold
        )
        Spacer(modifier = Modifier.height(6.dp))
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            clients.forEach { client -> ClientRow(client) }
        }
    }
}

@Composable
private fun ClientRow(client: ClientSession) {
    val colors = AtlasThemeTokens.colors
    // Hoisted: stringResource is composable, and ifBlank's lambda is not.
    val unknownClient = stringResource(R.string.clients_unknown)
    Column(modifier = Modifier.fillMaxWidth()) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = listOfNotNull(
                        client.client.ifBlank { unknownClient },
                        client.platform.takeIf { it.isNotBlank() }
                    ).joinToString(" · "),
                    color = if (client.active) colors.textPrimary else colors.textSecondary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = client.ip,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp,
                    fontFamily = FontFamily.Monospace
                )
            }
            StatusBadge(
                label = if (client.active) stringResource(R.string.clients_state_active)
                else stringResource(R.string.clients_state_left),
                tint = if (client.active) colors.success else colors.textSecondary,
                dot = client.active
            )
        }
        Spacer(modifier = Modifier.height(4.dp))
        Text(
            text = when {
                client.channelName.isNotBlank() -> stringResource(
                    R.string.clients_last_channel,
                    timeOf(client.lastSeen),
                    client.channelName
                )
                client.lastPath.isNotBlank() -> stringResource(
                    R.string.clients_last_seen,
                    timeOf(client.lastSeen)
                ) + " · " + client.lastPath
                else -> stringResource(R.string.clients_last_seen, timeOf(client.lastSeen))
            },
            color = colors.textSecondary,
            fontSize = 12.sp,
            lineHeight = 16.sp
        )
        Text(
            text = stringResource(R.string.clients_requests, client.requestCount) +
                if (client.bytesStreamed > 0) " · " + formatBytes(client.bytesStreamed) else "",
            color = colors.textSecondary,
            fontSize = 11.sp
        )
    }
}

private fun timeOf(unixSeconds: Long): String {
    if (unixSeconds <= 0L) return "—"
    val fmt = SimpleDateFormat("HH:mm:ss", Locale.getDefault())
    return fmt.format(Date(unixSeconds * 1000L))
}

private fun formatBytes(bytes: Long): String {
    if (bytes < 1024) return "$bytes B"
    val kb = bytes / 1024.0
    if (kb < 1024) return String.format(Locale.getDefault(), "%.0f KB", kb)
    val mb = kb / 1024.0
    if (mb < 1024) return String.format(Locale.getDefault(), "%.1f MB", mb)
    return String.format(Locale.getDefault(), "%.2f GB", mb / 1024.0)
}
