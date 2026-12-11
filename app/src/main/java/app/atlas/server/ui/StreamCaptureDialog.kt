package app.atlas.server.ui

import android.annotation.SuppressLint
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import android.graphics.Bitmap
import android.view.ViewGroup
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import app.atlas.server.R
import app.atlas.server.ui.components.ActionPillButton
import app.atlas.server.ui.components.ButtonVariant
import app.atlas.server.ui.components.ServerCard
import app.atlas.server.ui.theme.AtlasThemeTokens
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONObject

/**
 * Runs a channel's player in the app's own WebView and saves the stream it loads.
 *
 * Why inside the app: the player lives behind a CDN that answers a plain HTTP
 * request with a bot/ad-block wall (a ~200 KB page with no manifest in it). A real
 * WebView passes that check the same way the person's browser does — it *is* a
 * browser. So instead of trying to defeat the gate server-side, the app opens the
 * player, watches every request the page makes, and hands the first .m3u8 back to
 * the server, which keeps it for that channel until it expires.
 *
 * This is the fallback for exactly those channels: everything else resolves
 * server-side without ever showing this screen.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
internal fun StreamCaptureDialog(
    serverBase: String,
    channelId: String,
    onDismiss: () -> Unit,
    onSaved: (String) -> Unit,
) {
    val context = LocalContext.current
    val colors = AtlasThemeTokens.colors
    val scope = rememberCoroutineScope()

    var found by remember { mutableStateOf<String?>(null) }
    var status by remember { mutableStateOf(context.getString(R.string.capture_status_opening)) }
    var saving by remember { mutableStateOf(false) }

    val playerUrl = remember(channelId) { capturePlayerUrl(channelId) }
    val startUrl = remember(serverBase, playerUrl) {
        // Served through the server so the page is ours to inspect and same-origin
        // rules do not block the frame.
        playerUrl?.let { "$serverBase/api/live/capture/proxy?u=" + android.net.Uri.encode(it) }
            ?: ""
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
                Text(
                    text = stringResource(R.string.capture_title),
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold
                )
                Text(
                    text = if (found == null) stringResource(R.string.capture_hint)
                    else stringResource(R.string.capture_hint_found),
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
                if (playerUrl == null || startUrl.isEmpty()) {
                    Text(
                        text = stringResource(R.string.capture_no_player),
                        color = colors.error,
                        fontSize = 13.sp
                    )
                } else {
                    ServerCard {
                        AndroidView(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(420.dp),
                            factory = { ctx ->
                                WebView(ctx).apply {
                                    layoutParams = ViewGroup.LayoutParams(
                                        ViewGroup.LayoutParams.MATCH_PARENT,
                                        ViewGroup.LayoutParams.MATCH_PARENT
                                    )
                                    settings.javaScriptEnabled = true
                                    settings.domStorageEnabled = true
                                    settings.mediaPlaybackRequiresUserGesture = false
                                    // Present a plain browser UA: the CDN's gate reacts to
                                    // the "; wv" WebView marker.
                                    settings.userAgentString = settings.userAgentString
                                        .replace("; wv", "")
                                        .replace("Version/4.0 ", "")
                                    webViewClient = object : WebViewClient() {
                                        override fun onPageStarted(view: WebView, url: String?, favicon: Bitmap?) {
                                            status = context.getString(R.string.capture_status_opening)
                                        }

                                        override fun shouldInterceptRequest(
                                            view: WebView,
                                            request: WebResourceRequest
                                        ): android.webkit.WebResourceResponse? {
                                            val url = request.url?.toString().orEmpty()
                                            if (looksLikeManifest(url)) {
                                                view.post {
                                                    found = url
                                                    status = context.getString(R.string.capture_status_found)
                                                }
                                            }
                                            return null
                                        }
                                    }
                                    loadUrl(startUrl)
                                }
                            }
                        )
                    }
                }

                val captured = found
                if (captured != null) {
                    Text(
                        text = captured,
                        color = colors.textSecondary,
                        fontSize = 10.sp,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                } else {
                    Text(text = status, color = colors.textSecondary, fontSize = 11.sp)
                }

                Spacer(modifier = Modifier.height(2.dp))
                Row(
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    ActionPillButton(
                        text = stringResource(if (saving) R.string.capture_saving else R.string.capture_save),
                        variant = ButtonVariant.PRIMARY,
                        enabled = found != null && !saving,
                        onClick = {
                            val stream = found ?: return@ActionPillButton
                            saving = true
                            scope.launch {
                                val ok = withContext(Dispatchers.IO) {
                                    postCapture(serverBase, channelId, playerUrl.orEmpty(), stream)
                                }
                                saving = false
                                if (ok) {
                                    onSaved(stream)
                                } else {
                                    status = context.getString(R.string.capture_save_failed)
                                }
                            }
                        }
                    )
                    ActionPillButton(
                        text = stringResource(R.string.capture_close),
                        variant = ButtonVariant.SECONDARY,
                        onClick = onDismiss
                    )
                }
        }
    }
}

/**
 * A manifest is the stream; a variant playlist or a segment is not. The player
 * fetches both, and saving a segment would produce a broken channel.
 */
private fun looksLikeManifest(url: String): Boolean {
    if (!url.contains(".m3u8")) return false
    val path = url.substringBefore('?').lowercase()
    val file = path.substringAfterLast('/')
    val isVariant = Regex("^(v\\d+|\\d{3,4}p|chunklist).*\\.m3u8$").matches(file)
    val isSegment = file.endsWith(".ts")
    return !isVariant && !isSegment
}

private fun capturePlayerUrl(channelId: String): String? {
    val siteChannel = channelId.removePrefix("tv:").substringAfter('_', "")
    if (siteChannel.isEmpty()) return null
    // "60-nova-tv" -> the player is embed.php?my=nova-tv (the id is the site's
    // own row id, not part of the player key).
    val slug = if (siteChannel.firstOrNull()?.isDigit() == true) siteChannel.substringAfter('-', siteChannel) else siteChannel
    return "https://cdn.gledaitv.live/embed.php?my=" + slug
}

private fun postCapture(serverBase: String, channelId: String, player: String, stream: String): Boolean = runCatching {
    val conn = (URL("$serverBase/api/live/capture").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        connectTimeout = 8000
        readTimeout = 8000
        doOutput = true
        setRequestProperty("Content-Type", "application/json")
    }
    val body = JSONObject()
        .put("channel", channelId)
        .put("player", player)
        .put("stream", stream)
        .toString()
    OutputStreamWriter(conn.outputStream).use { it.write(body) }
    val code = conn.responseCode
    conn.disconnect()
    code in 200..299
}.getOrDefault(false)
