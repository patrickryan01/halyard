package ai.embernet.halyard

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

// Halyard's teal and the desktop's surfaces (ui/web/tokens.css)
val Teal = Color(0xFF0F766E)
val TealSoft = Color(0xFFD1EDE9)
private val light = lightColorScheme(
    primary = Teal, onPrimary = Color.White, primaryContainer = TealSoft, onPrimaryContainer = Color(0xFF06211E),
    background = Color(0xFFF4F6FA), surface = Color.White, surfaceVariant = Color(0xFFECEFF5), onSurface = Color(0xFF1C2230),
    onSurfaceVariant = Color(0xFF5B6578), outline = Color(0xFFE1E5EE),
)
private val dark = darkColorScheme(
    primary = Color(0xFF5FD0C3), onPrimary = Color(0xFF06211E), primaryContainer = Color(0xFF1F4640), onPrimaryContainer = Color(0xFFD1EDE9),
    background = Color(0xFF12151B), surface = Color(0xFF1B1F27), surfaceVariant = Color(0xFF262B35), onSurface = Color(0xFFE8EBF2),
    onSurfaceVariant = Color(0xFF98A2B5), outline = Color(0xFF2D3340),
)

@Composable
fun HalyardTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = if (isSystemInDarkTheme()) dark else light, content = content)
}
