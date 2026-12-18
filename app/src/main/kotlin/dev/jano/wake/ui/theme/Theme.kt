package dev.jano.wake.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember

/**
 * Material's own slots, filled from the palette. Only the handful the app actually shows
 * through are set: dialogs, switches, text fields and ripples read these, everything else
 * reads [WakeColors] directly.
 */
private fun schemeOf(p: WakePalette): ColorScheme {
    val base = if (p.IsLight) lightColorScheme() else darkColorScheme()
    return base.copy(
        primary = p.Success,
        onPrimary = p.Background,
        primaryContainer = p.Surface,
        onPrimaryContainer = p.OnSurface,
        secondary = p.Success,
        onSecondary = p.Background,
        background = p.Background,
        onBackground = p.OnSurface,
        surface = p.Surface,
        onSurface = p.OnSurface,
        surfaceVariant = p.Surface,
        onSurfaceVariant = p.OnSurfaceMuted,
        surfaceContainer = p.Surface,
        surfaceContainerHigh = p.Surface,
        surfaceContainerHighest = p.Outline,
        surfaceTint = p.Success,
        inverseSurface = p.OnSurface,
        inverseOnSurface = p.Background,
        error = p.Danger,
        onError = p.Background,
        errorContainer = p.DangerContainer,
        onErrorContainer = p.Danger,
        outline = p.Outline,
        outlineVariant = p.Outline,
    )
}

private val typography = Typography(
    titleLarge = WakeType.Title,
    titleMedium = WakeType.Section,
    bodyLarge = WakeType.RowValue,
    bodyMedium = WakeType.Body,
    labelLarge = WakeType.Button,
    labelMedium = WakeType.RowLabel,
)

@Composable
fun WakeTheme(themeId: WakeThemeId = WakeThemeId.DUSK, content: @Composable () -> Unit) {
    val palette = themeId.palette
    val scheme = remember(themeId) { schemeOf(palette) }
    CompositionLocalProvider(LocalWakePalette provides palette) {
        MaterialTheme(colorScheme = scheme, typography = typography, content = content)
    }
}
