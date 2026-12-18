package dev.jano.wake.ui.theme

/**
 * Whether the status and navigation bars should draw their icons dark, because the page
 * behind them is pale.
 *
 * Named rather than read inline, because `SystemBarStyle.light` and `.dark` are named for
 * the icon colour's background, not the icons, and the pair is easy to invert by accident.
 * The test is the record of which way round it goes.
 */
fun systemBarsAreLight(palette: WakePalette): Boolean = palette.IsLight
