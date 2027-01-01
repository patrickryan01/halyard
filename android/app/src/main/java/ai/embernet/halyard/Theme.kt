package ai.embernet.halyard

import ai.embernet.design.EmberDark
import ai.embernet.design.EmberLight
import ai.embernet.design.EmberPalette
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.graphics.Color

// Halyard teal, the accent the desktop keeps until the family accent is picked; every surface, ink and line comes from the
// shared EmberNet tokens (android/ember-ui, vendored from embernet-ui), the same ones the desktop window takes.
val Teal = Color(0xFF0F766E)
val TealSoft = Color(0xFFD1EDE9)
private val TealDark = Color(0xFF5FD0C3)
private val TealSoftDark = Color(0xFF1F4640)

private fun scheme(p: EmberPalette, dark: Boolean) = if (dark) darkColorScheme(
    primary = TealDark, onPrimary = Color(0xFF06211E), primaryContainer = TealSoftDark, onPrimaryContainer = TealSoft,
    secondary = TealDark, onSecondary = Color(0xFF06211E), secondaryContainer = TealSoftDark, onSecondaryContainer = TealSoft,
    tertiary = p.teal600, surfaceTint = TealDark,
    background = p.surface, onBackground = p.ink, surface = p.card, onSurface = p.ink,
    surfaceVariant = p.raise, onSurfaceVariant = p.inkSoft, outline = p.border, outlineVariant = p.line,
    surfaceBright = p.card, surfaceDim = p.surface, surfaceContainerLowest = p.card, surfaceContainerLow = p.surface,
    surfaceContainer = p.raise, surfaceContainerHigh = p.raise, surfaceContainerHighest = p.hover,
    error = p.crit, onError = p.onEmber, scrim = p.scrim,
) else lightColorScheme(
    primary = Teal, onPrimary = Color.White, primaryContainer = TealSoft, onPrimaryContainer = Color(0xFF06211E),
    secondary = Teal, onSecondary = Color.White, secondaryContainer = TealSoft, onSecondaryContainer = Color(0xFF06211E),
    tertiary = p.teal600, surfaceTint = Teal,
    background = p.surface, onBackground = p.ink, surface = p.card, onSurface = p.ink,
    surfaceVariant = p.raise, onSurfaceVariant = p.inkSoft, outline = p.border, outlineVariant = p.line,
    surfaceBright = p.card, surfaceDim = p.surface, surfaceContainerLowest = p.card, surfaceContainerLow = p.surface,
    surfaceContainer = p.raise, surfaceContainerHigh = p.raise, surfaceContainerHighest = p.hover,
    error = p.crit, onError = p.onEmber, scrim = p.scrim,
)

@Composable
fun HalyardTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    // the system bars follow the theme the moment it changes, so the clock and battery never sit dark on a dark screen
    val view = LocalView.current
    if (!view.isInEditMode) SideEffect {
        val w = (view.context as? android.app.Activity)?.window ?: return@SideEffect
        val c = androidx.core.view.WindowCompat.getInsetsController(w, view)
        c.isAppearanceLightStatusBars = !dark
        c.isAppearanceLightNavigationBars = !dark
    }
    MaterialTheme(colorScheme = scheme(if (dark) EmberDark else EmberLight, dark), content = content)
}
