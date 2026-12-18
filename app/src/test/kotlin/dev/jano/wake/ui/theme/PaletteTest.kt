package dev.jano.wake.ui.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.lerp
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * The gates from the design spec, section 9. Every palette must clear all of them.
 *
 * Ratios are WCAG relative luminance. Chroma and hue are HSL, NOT OKLCH — an OKLCH
 * reading fails five of the six approved AMOLED accents, so the colour space here is
 * load-bearing, not incidental.
 */
class PaletteTest {

    private fun channel(v: Float): Double {
        val c = v.toDouble()
        return if (c <= 0.03928) c / 12.92 else ((c + 0.055) / 1.055).pow(2.4)
    }

    private fun luminance(c: Color): Double =
        0.2126 * channel(c.red) + 0.7152 * channel(c.green) + 0.0722 * channel(c.blue)

    private fun ratio(a: Color, b: Color): Double {
        val la = luminance(a)
        val lb = luminance(b)
        return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
    }

    private fun over(fg: Color, alpha: Float, bg: Color): Color = fg.copy(alpha = alpha).compositeOver(bg)

    /** Chroma, not HSL saturation: saturation runs to 1 near white and would call a near-white vivid. */
    private fun chroma(c: Color): Double =
        (max(c.red, max(c.green, c.blue)) - min(c.red, min(c.green, c.blue))).toDouble()

    private fun hueDeg(c: Color): Double {
        val mx = max(c.red, max(c.green, c.blue))
        val mn = min(c.red, min(c.green, c.blue))
        val d = mx - mn
        if (d == 0f) return 0.0
        val h = when (mx) {
            c.red -> ((c.green - c.blue) / d) + (if (c.green < c.blue) 6f else 0f)
            c.green -> ((c.blue - c.red) / d) + 2f
            else -> ((c.red - c.green) / d) + 4f
        }
        return (h * 60f).toDouble()
    }

    private fun hueGap(a: Color, b: Color): Double {
        val d = abs(hueDeg(a) - hueDeg(b)) % 360.0
        return min(d, 360.0 - d)
    }

    /** What the ring's inner edge sits on: the lit disc fill, composited over the lit dome. */
    private fun litDiscBackdrop(p: WakePalette): Color =
        p.HeroOnFill.compositeOver(lerp(p.HeaderOnStart, p.HeaderOnEnd, 0.5f))

    private fun eachTheme(min: Double, name: String, of: (WakePalette) -> Double) {
        for (theme in WakeThemeId.entries) {
            val got = of(theme.palette)
            assertTrue(got >= min, "${theme.label}: $name was $got, needs at least $min")
        }
    }

    @Test
    fun `body text clears 4_5 on its card`() =
        eachTheme(4.5, "body text on card") { ratio(it.OnSurface, it.Surface) }

    @Test
    fun `muted text clears 4_5 on its card`() =
        eachTheme(4.5, "muted text on card") { ratio(it.OnSurfaceMuted, it.Surface) }

    @Test
    fun `ok pill text clears 4_5 on its fill`() =
        eachTheme(4.5, "pill text on its fill") { ratio(it.SuccessText, over(it.SuccessText, 0.13f, it.Surface)) }

    @Test
    fun `danger clears 4_5 on its container`() =
        eachTheme(4.5, "danger on its container") { ratio(it.Danger, it.DangerContainer) }

    @Test
    fun `snackbar action clears 4_5 on the sheet`() =
        eachTheme(4.5, "snackbar action on the sheet") { ratio(it.SnackbarAction, it.Snackbar) }

    @Test
    fun `filled button text clears 4_5`() =
        eachTheme(4.5, "filled button text") { ratio(it.Background, it.Success) }

    @Test
    fun `ring clears 3 on the lit disc fill`() =
        eachTheme(3.0, "ring on the lit disc fill") { ratio(it.Ring, litDiscBackdrop(it)) }

    @Test
    fun `hero icon clears 3 on the lit disc fill`() =
        eachTheme(3.0, "hero icon on the lit disc fill") { ratio(it.HeroOnIcon, litDiscBackdrop(it)) }

    @Test
    fun `ring stays 30 degrees from warning`() =
        eachTheme(30.0, "hue gap from warning") { hueGap(it.Ring, it.Warning) }

    @Test
    fun `ring reads as lit`() {
        for (theme in WakeThemeId.entries) {
            val p = theme.palette
            val lit = chroma(p.Ring) >= 0.25 || ratio(p.Ring, p.Neutral) >= 1.35
            assertTrue(
                lit,
                "${theme.label}: ring is neither saturated (chroma ${chroma(p.Ring)}) " +
                    "nor brighter than the dim grey (${ratio(p.Ring, p.Neutral)}x), so it reads as the dim state",
            )
        }
    }

    @Test
    fun `every theme id is unique and stable`() {
        val ids = WakeThemeId.entries.map { it.id }
        assertEquals(
            listOf("dusk", "daylight", "midnight", "carbon", "abyss", "nebula", "ember", "moss"),
            ids,
            "theme ids are persisted in AppSettings, so renaming or reordering one strands stored data",
        )
        assertEquals(ids.size, ids.toSet().size, "duplicate theme id")
    }

    @Test
    fun `dusk keeps the exact notice colours it shipped with`() {
        // Spec goal 4: Dusk looks exactly as it does today. Deriving the notice tint from
        // Warning turns its warm olive into a cool blue-grey, so Dusk pins the originals.
        val dusk = WakeThemeId.DUSK.palette
        assertEquals(Color(0xFF2B2617), dusk.NoticeContainer, "Dusk notice container")
        assertEquals(Color(0xFF4A3F1F), dusk.NoticeOutline, "Dusk notice outline")
    }

    @Test
    fun `the dome runs as far as the spec says`() {
        // Dusk and Daylight stop at the header and keep their curved edge. The AMOLED six
        // dissolve past it; 1.3 was set after seeing 1.5 on a real device, where a header
        // taller than the mockup's assumed 360dp carried the gradient further than intended.
        for (theme in WakeThemeId.entries) {
            val expected = if (theme.palette.DomeCurved) 1.0f else 1.3f
            assertEquals(expected, theme.palette.DomeFraction, "${theme.label}: dome fraction")
        }
    }

    @Test
    fun `an unknown or missing id falls back to dusk`() {
        assertEquals(WakeThemeId.DUSK, themeIdOrDefault("chartreuse"))
        assertEquals(WakeThemeId.DUSK, themeIdOrDefault(null))
        assertEquals(WakeThemeId.MOSS, themeIdOrDefault("moss"))
    }
}
