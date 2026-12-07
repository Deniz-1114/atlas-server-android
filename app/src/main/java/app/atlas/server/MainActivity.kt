package app.atlas.server

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.lifecycle.lifecycleScope
import app.atlas.server.data.ServerSettings
import app.atlas.server.service.AtlasServerService
import app.atlas.server.ui.AtlasServerScreen
import app.atlas.server.ui.theme.AtlasServerTheme
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { _ -> }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }

        if (savedInstanceState == null) {
            lifecycleScope.launch {
                val settings = AtlasServerApp.instance.settings.getSettings()
                if (settings.autoStartOnLaunch &&
                    !AtlasServerService.state.value.isRunning &&
                    !AtlasServerService.state.value.isBusy
                ) {
                    AtlasServerService.start(applicationContext)
                }
            }
        }

        setContent {
            val settings by AtlasServerApp.instance.settings.settingsFlow
                .collectAsState(initial = ServerSettings())
            val isLight = settings.themeMode == "light"

            SideEffect {
                val controller = WindowCompat.getInsetsController(window, window.decorView)
                controller.isAppearanceLightStatusBars = isLight
                controller.isAppearanceLightNavigationBars = isLight
            }

            AtlasServerTheme(
                themeMode = settings.themeMode,
                colorPalette = settings.colorPalette
            ) {
                AtlasServerScreen()
            }
        }
    }
}
