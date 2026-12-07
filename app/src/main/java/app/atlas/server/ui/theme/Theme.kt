package app.atlas.server.ui.theme

import android.app.UiModeManager
import android.content.Context
import android.content.res.Configuration
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Immutable
data class AtlasPalette(
    val isDark: Boolean,
    val background: Color,
    val surface: Color,
    val surfaceVariant: Color,
    val cardBorder: Color,
    val accent: Color,
    val onAccent: Color,
    val blue: Color,
    val sky: Color,
    val gold: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val success: Color,
    val error: Color,
    val terminalBackground: Color,
    val terminalBorder: Color
)

private fun buildPalette(dark: Boolean, colorPalette: String): AtlasPalette {
    val accent = when (colorPalette) {
        "ocean" -> if (dark) Color(0xFF73B7FF) else Color(0xFF1769AA)
        "forest" -> if (dark) Color(0xFF72D6A0) else Color(0xFF18764A)
        "violet" -> if (dark) Color(0xFFC2A0FF) else Color(0xFF7043B5)
        else -> if (dark) Color(0xFFF59879) else Color(0xFFB84D32)
    }
    return if (dark) {
        AtlasPalette(
            isDark = true,
            background = Color(0xFF0A101D),
            surface = Color(0xFF10192B),
            surfaceVariant = Color(0xFF1A263B),
            cardBorder = Color(0xFF2B3B55),
            accent = accent,
            onAccent = Color(0xFF17120F),
            blue = if (colorPalette == "ocean") accent else Color(0xFF3B82F6),
            sky = Color(0xFF7DD3FC),
            gold = Color(0xFFF8B477),
            textPrimary = Color(0xFFF8FAFC),
            textSecondary = Color(0xFF9FB0C4),
            success = Color(0xFF34D399),
            error = Color(0xFFEF6B6B),
            terminalBackground = Color(0xFF070C16),
            terminalBorder = Color(0xFF23324A)
        )
    } else {
        AtlasPalette(
            isDark = false,
            background = Color(0xFFF3F6FA),
            surface = Color(0xFFFFFFFF),
            surfaceVariant = Color(0xFFE7EDF5),
            cardBorder = Color(0xFFCFD8E4),
            accent = accent,
            onAccent = Color.White,
            blue = if (colorPalette == "ocean") accent else Color(0xFF2D66B8),
            sky = Color(0xFF1D6B96),
            gold = Color(0xFFA15D00),
            textPrimary = Color(0xFF131E2E),
            textSecondary = Color(0xFF526275),
            success = Color(0xFF147A4B),
            error = Color(0xFFC22D25),
            terminalBackground = Color(0xFF0E1726),
            terminalBorder = Color(0xFF25354E)
        )
    }
}

private val DefaultDarkPalette = buildPalette(dark = true, colorPalette = "coral")

val LocalAtlasPalette = staticCompositionLocalOf { DefaultDarkPalette }

object AtlasThemeTokens {
    val colors: AtlasPalette
        @Composable
        @ReadOnlyComposable
        get() = LocalAtlasPalette.current
}

object AtlasShapes {
    val Card = RoundedCornerShape(18.dp)
    val Control = RoundedCornerShape(12.dp)
    val Tile = RoundedCornerShape(14.dp)
    val Pill = RoundedCornerShape(999.dp)
}

@Composable
fun AtlasServerTheme(
    themeMode: String = "dark",
    colorPalette: String = "coral",
    content: @Composable () -> Unit
) {
    val isDark = themeMode != "light"
    val palette = buildPalette(dark = isDark, colorPalette = colorPalette)

    val scheme = if (isDark) {
        darkColorScheme(
            primary = palette.accent,
            onPrimary = palette.onAccent,
            secondary = palette.blue,
            onSecondary = Color.White,
            background = palette.background,
            onBackground = palette.textPrimary,
            surface = palette.surface,
            onSurface = palette.textPrimary,
            surfaceVariant = palette.surfaceVariant,
            onSurfaceVariant = palette.textSecondary,
            outline = palette.cardBorder,
            error = palette.error
        )
    } else {
        lightColorScheme(
            primary = palette.accent,
            onPrimary = palette.onAccent,
            secondary = palette.blue,
            onSecondary = Color.White,
            background = palette.background,
            onBackground = palette.textPrimary,
            surface = palette.surface,
            onSurface = palette.textPrimary,
            surfaceVariant = palette.surfaceVariant,
            onSurfaceVariant = palette.textSecondary,
            outline = palette.cardBorder,
            error = palette.error
        )
    }

    val typography = Typography(
        headlineMedium = TextStyle(fontSize = 22.sp, fontWeight = FontWeight.Bold, color = palette.textPrimary),
        titleLarge = TextStyle(fontSize = 18.sp, fontWeight = FontWeight.SemiBold, color = palette.textPrimary),
        titleMedium = TextStyle(fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = palette.textPrimary),
        bodyLarge = TextStyle(fontSize = 14.sp, color = palette.textPrimary),
        bodyMedium = TextStyle(fontSize = 13.sp, color = palette.textSecondary),
        labelMedium = TextStyle(fontSize = 12.sp, fontWeight = FontWeight.Medium, color = palette.textSecondary)
    )

    val shapes = Shapes(
        extraSmall = AtlasShapes.Control,
        small = AtlasShapes.Control,
        medium = AtlasShapes.Card,
        large = AtlasShapes.Card,
        extraLarge = AtlasShapes.Card
    )

    CompositionLocalProvider(LocalAtlasPalette provides palette) {
        MaterialTheme(
            colorScheme = scheme,
            typography = typography,
            shapes = shapes,
            content = content
        )
    }
}

fun isTvDevice(context: Context): Boolean {
    val uiModeManager = context.getSystemService(Context.UI_MODE_SERVICE) as? UiModeManager
    return uiModeManager?.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION
}
