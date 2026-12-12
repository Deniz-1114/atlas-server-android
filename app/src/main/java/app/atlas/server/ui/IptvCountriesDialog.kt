package app.atlas.server.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.KeyboardArrowUp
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
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.atlas.server.data.IptvCountry
import app.atlas.server.data.IPTV_COUNTRY_GROUPS
import app.atlas.server.data.IPTV_COUNTRIES
import app.atlas.server.ui.components.ServerCard
import app.atlas.server.ui.components.SmallIconButton
import app.atlas.server.ui.components.StatusBadge
import app.atlas.server.ui.theme.AtlasShapes
import app.atlas.server.ui.theme.AtlasThemeTokens

/**
 * "Uluslararası kanallar" — the iptv-org country picker.
 *
 * Kept as a screen of its own rather than 200 more switches inside the FTA card:
 * the card stays readable and this list can be searched and collapsed by region.
 * Each country is one toggle that maps to a single preset id ("iptv_<code>"),
 * so the rest of the app keeps treating them like every other built-in source.
 */
@Composable
internal fun IptvCountriesDialog(
    enabledBuiltinIds: Set<String>,
    enabled: Boolean,
    onToggleCountry: (String, Boolean) -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    var query by rememberSaveable { mutableStateOf("") }
    // Every region starts collapsed except the one that holds the most enabled
    // countries, so an existing setup opens showing what it is using.
    var expanded by rememberSaveable {
        mutableStateOf(
            IPTV_COUNTRY_GROUPS
                .maxByOrNull { g -> g.countries.count { it.presetId in enabledBuiltinIds } }
                ?.title
                ?: ""
        )
    }

    val needle = query.trim().lowercase()
    val groups = remember(needle) {
        if (needle.isEmpty()) {
            IPTV_COUNTRY_GROUPS
        } else {
            IPTV_COUNTRY_GROUPS.mapNotNull { g ->
                val hits = g.countries.filter {
                    it.name.lowercase().contains(needle) ||
                        it.code.contains(needle) ||
                        it.flag.contains(needle)
                }
                if (hits.isEmpty()) null else g.copy(countries = hits)
            }
        }
    }
    val enabledCount = IPTV_COUNTRIES.count { it.presetId in enabledBuiltinIds }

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
                            text = "Uluslararası kanallar",
                            color = colors.textPrimary,
                            fontSize = 17.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        Text(
                            text = "iptv-org · ülke başına bir liste",
                            color = colors.textSecondary,
                            fontSize = 12.sp
                        )
                    }
                    SmallIconButton(
                        icon = Icons.Rounded.Close,
                        contentDescription = "Kapat",
                        onClick = onDismiss,
                        size = 34.dp
                    )
                }

                Spacer(modifier = Modifier.height(10.dp))

                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    StatusBadge(
                        label = if (enabledCount == 0) "Ülke seçilmedi" else "$enabledCount ülke açık",
                        tint = if (enabledCount == 0) colors.textSecondary else colors.success,
                        dot = enabledCount > 0
                    )
                    if (enabled) {
                        StatusBadge(label = "Listeler yenileniyor", tint = colors.accent, dot = true)
                    }
                }

                Spacer(modifier = Modifier.height(10.dp))

                OutlinedTextField(
                    value = query,
                    onValueChange = { query = it.take(40) },
                    label = { Text("Ülke ara") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedBorderColor = colors.accent,
                        unfocusedBorderColor = colors.cardBorder,
                        focusedLabelColor = colors.accent,
                        unfocusedLabelColor = colors.textSecondary,
                        focusedTextColor = colors.textPrimary,
                        unfocusedTextColor = colors.textPrimary,
                        cursorColor = colors.accent
                    ),
                    modifier = Modifier.fillMaxWidth()
                )

                Spacer(modifier = Modifier.height(10.dp))

                if (groups.isEmpty()) {
                    Text(
                        text = "Bu aramaya uyan ülke yok.",
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        modifier = Modifier.padding(vertical = 18.dp)
                    )
                } else {
                    LazyColumn(
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 460.dp)
                    ) {
                        groups.forEach { group ->
                            val isOpen = needle.isNotEmpty() || expanded == group.title
                            val openCount = group.countries.count { it.presetId in enabledBuiltinIds }
                            item(key = "h-" + group.title) {
                                RegionHeader(
                                    title = group.title,
                                    openCount = openCount,
                                    total = group.countries.size,
                                    expanded = isOpen,
                                    onClick = {
                                        if (needle.isEmpty()) {
                                            expanded = if (expanded == group.title) "" else group.title
                                        }
                                    }
                                )
                            }
                            if (isOpen) {
                                items(group.countries, key = { it.presetId }) { country ->
                                    CountryRow(
                                        country = country,
                                        checked = country.presetId in enabledBuiltinIds,
                                        enabled = enabled,
                                        onCheckedChange = { c -> onToggleCountry(country.presetId, c) }
                                    )
                                }
                            }
                        }
                        item(key = "footer") {
                            Text(
                                text = "Kaynak: github.com/iptv-org/iptv · kaynaklar Ayarlar → Akışlar üzerinden" +
                                    " tek tek açılıp kapatılabilir.",
                                color = colors.textSecondary,
                                fontSize = 11.sp,
                                lineHeight = 15.sp,
                                modifier = Modifier.padding(top = 10.dp, bottom = 2.dp)
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RegionHeader(
    title: String,
    openCount: Int,
    total: Int,
    expanded: Boolean,
    onClick: () -> Unit
) {
    val colors = AtlasThemeTokens.colors
    ServerCard(
        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 10.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = title,
                    color = colors.textPrimary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold
                )
                Text(
                    text = if (openCount > 0) "$openCount / $total açık" else "$total ülke",
                    color = colors.textSecondary,
                    fontSize = 11.5.sp
                )
            }
            Icon(
                imageVector = if (expanded) Icons.Rounded.KeyboardArrowUp else Icons.Rounded.KeyboardArrowDown,
                contentDescription = if (expanded) "Daralt" else "Genişlet",
                tint = colors.textSecondary
            )
        }
    }
}

@Composable
private fun CountryRow(
    country: IptvCountry,
    checked: Boolean,
    enabled: Boolean,
    onCheckedChange: (Boolean) -> Unit
) {
    val colors = AtlasThemeTokens.colors
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled) { onCheckedChange(!checked) }
            .padding(horizontal = 4.dp, vertical = 6.dp)
    ) {
        Text(text = country.flag, fontSize = 17.sp)
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = country.name,
                color = if (enabled) colors.textPrimary else colors.textSecondary,
                fontSize = 13.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Text(
                text = "iptv_" + country.code,
                color = colors.textSecondary,
                fontSize = 10.5.sp
            )
        }
        Switch(
            checked = checked,
            onCheckedChange = null,
            enabled = enabled,
            colors = SwitchDefaults.colors(
                checkedThumbColor = colors.onAccent,
                checkedTrackColor = colors.accent,
                uncheckedThumbColor = colors.textSecondary,
                uncheckedTrackColor = colors.surfaceVariant,
                uncheckedBorderColor = colors.cardBorder
            )
        )
    }
    HorizontalDivider(color = colors.cardBorder.copy(alpha = 0.35f), thickness = 0.5.dp)
    Spacer(modifier = Modifier.height(2.dp))
}
