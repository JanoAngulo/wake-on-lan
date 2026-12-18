package dev.jano.wake.ui.theme

import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf

/** The palette the tree below [WakeTheme] draws with. Dusk until a theme is provided. */
val LocalWakePalette = staticCompositionLocalOf { WakeThemeId.DUSK.palette }

/**
 * The current theme's colours.
 *
 * This was an `object` until themes arrived. Re-declaring the same name as a composable
 * getter over [LocalWakePalette] means every `WakeColors.Background` in the app kept
 * working and now resolves per theme.
 *
 * It can only be read from composition. In a `drawBehind`, `Canvas` or other lambda that
 * runs at draw time, hoist it first: `val c = WakeColors` above the modifier chain, then
 * `c.Background` inside.
 */
val WakeColors: WakePalette
    @Composable @ReadOnlyComposable get() = LocalWakePalette.current
