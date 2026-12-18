package dev.jano.wake.ui.theme

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SystemBarsTest {

    @Test
    fun `only daylight asks for light system bars`() {
        assertTrue(systemBarsAreLight(WakeThemeId.DAYLIGHT.palette), "Daylight draws dark text on a pale page")
        for (theme in WakeThemeId.entries - WakeThemeId.DAYLIGHT) {
            assertFalse(systemBarsAreLight(theme.palette), "${theme.label} is a dark theme")
        }
    }

    @Test
    fun `exactly one theme is light today`() {
        assertEquals(
            listOf(WakeThemeId.DAYLIGHT),
            WakeThemeId.entries.filter { systemBarsAreLight(it.palette) },
            "adding a light theme means revisiting the system bar style in MainActivity",
        )
    }
}
