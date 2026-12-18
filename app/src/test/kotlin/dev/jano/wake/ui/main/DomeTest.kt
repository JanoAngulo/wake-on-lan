package dev.jano.wake.ui.main

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class DomeTest {

    @Test
    fun `dome height scales with the measured header`() {
        assertEquals(540f, domeHeightPx(360f, 1.5f))
        assertEquals(360f, domeHeightPx(360f, 1f))
        // A wrapped caption at a large font scale grows the header; the dome grows with it,
        // so the ramp keeps landing below the hero instead of across it.
        assertEquals(645f, domeHeightPx(430f, 1.5f))
    }

    @Test
    fun `the ramp holds clear then reaches opaque at the bottom`() {
        assertEquals(0f, rampAlphaAt(0f))
        assertEquals(0f, rampAlphaAt(0.24f))
        assertEquals(0.45f, rampAlphaAt(0.58f), 0.001f)
        assertEquals(0.85f, rampAlphaAt(0.84f), 0.001f)
        assertEquals(1f, rampAlphaAt(1f))
    }

    @Test
    fun `the ramp interpolates linearly between its stops`() {
        // midway between the 0.24 and 0.58 stops, so midway between 0 and 0.45
        assertEquals(0.225f, rampAlphaAt(0.41f), 0.01f)
    }

    @Test
    fun `the ramp clamps outside its range`() {
        assertEquals(0f, rampAlphaAt(-1f))
        assertEquals(1f, rampAlphaAt(2f))
    }

    @Test
    fun `the ramp never goes backwards`() {
        var previous = -1f
        for (step in 0..100) {
            val alpha = rampAlphaAt(step / 100f)
            assertTrue(alpha >= previous, "ramp dipped at ${step / 100f}: $alpha after $previous")
            previous = alpha
        }
    }
}
