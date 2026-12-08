package app.atlas.server.service

import android.content.ComponentName
import android.content.Context
import android.graphics.drawable.Icon
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import app.atlas.server.R
import app.atlas.server.data.ServerPhase
import java.net.URI

/**
 * Android Quick Settings tile for one-tap start/stop of the embedded Atlas server on phones/tablets.
 * Requires unlock before toggling when the device lock screen is active.
 */
class AtlasTileService : TileService() {

    override fun onTileAdded() {
        super.onTileAdded()
        updateTileState()
    }

    override fun onStartListening() {
        super.onStartListening()
        updateTileState()
    }

    override fun onClick() {
        super.onClick()
        val toggle = {
            val status = AtlasServerService.state.value
            val running = status.isRunning || status.phase == ServerPhase.STARTING ||
                AtlasServerService.isEngineRunning()
            if (running) {
                AtlasServerService.stop(applicationContext)
            } else {
                AtlasServerService.start(applicationContext)
            }
            updateTileState()
        }
        if (isLocked) {
            unlockAndRun { toggle() }
        } else {
            toggle()
        }
    }

    private fun updateTileState() {
        val tile = qsTile ?: return
        val status = AtlasServerService.state.value
        val engineRunning = AtlasServerService.isEngineRunning()

        tile.icon = Icon.createWithResource(this, R.drawable.ic_notification)
        tile.label = getString(R.string.qs_tile_label)

        val subtitleText: String
        when {
            status.phase == ServerPhase.RUNNING || (engineRunning && status.phase == ServerPhase.STOPPED) -> {
                tile.state = Tile.STATE_ACTIVE
                val hostLabel = extractHostPort(status.lanUrl.ifBlank { status.baseUrl })
                subtitleText = hostLabel.ifBlank { ":${status.port}" }
            }
            status.phase == ServerPhase.PAUSED -> {
                tile.state = Tile.STATE_INACTIVE
                subtitleText = getString(R.string.status_paused)
            }
            status.phase == ServerPhase.STARTING -> {
                tile.state = Tile.STATE_UNAVAILABLE
                subtitleText = getString(R.string.status_starting)
            }
            status.phase == ServerPhase.STOPPING -> {
                tile.state = Tile.STATE_UNAVAILABLE
                subtitleText = getString(R.string.status_stopping)
            }
            status.phase == ServerPhase.ERROR -> {
                tile.state = Tile.STATE_INACTIVE
                subtitleText = getString(R.string.status_error)
            }
            else -> {
                tile.state = Tile.STATE_INACTIVE
                subtitleText = getString(R.string.qs_tile_stopped)
            }
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = subtitleText
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            tile.stateDescription = subtitleText
        }
        tile.contentDescription = "${tile.label}: $subtitleText"
        tile.updateTile()
    }

    private fun extractHostPort(rawUrl: String): String {
        if (rawUrl.isBlank()) return ""
        return runCatching {
            val uri = URI(rawUrl)
            val host = uri.host ?: return@runCatching ""
            if (uri.port > 0) "$host:${uri.port}" else host
        }.getOrDefault("")
    }

    companion object {
        fun requestSync(context: Context) {
            runCatching {
                requestListeningState(
                    context.applicationContext,
                    ComponentName(context.applicationContext, AtlasTileService::class.java)
                )
            }
        }
    }
}
