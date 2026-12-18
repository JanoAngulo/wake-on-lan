package dev.jano.wake.ui.main

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import dev.jano.wake.status.PcState
import dev.jano.wake.ui.theme.WakePalette

/**
 * The header gradient. It is drawn by MainScreen rather than Header, because at
 * DomeFraction 1.5 it is taller than the header and has to reach over the cards.
 *
 * The geometry is pure so the two things that can go wrong — a dome sized from a guess
 * rather than the measured header, and a ramp that lands across the hero — are provable
 * without a device.
 */

/** How tall the dome panel is, given the header it was measured against. */
fun domeHeightPx(headerHeightPx: Float, fraction: Float): Float = headerHeightPx * fraction

/**
 * Where the hero's centre sits, measured from the top of the header: the 56 dp top bar,
 * a 20 dp spacer and half of the 148 dp hero, under the status bar inset.
 *
 * It deliberately takes no header height. Everything that grows the header — a caption
 * wrapping at a large font scale — grows it *below* the hero, so a fraction of the header
 * walks the glow off the ring while the ring stays put.
 */
fun heroCentreYPx(statusBarInsetPx: Float, oneDpPx: Float): Float = statusBarInsetPx + 150f * oneDpPx

private val RAMP = listOf(
    0f to 0f,
    0.24f to 0f,
    0.58f to 0.45f,
    0.84f to 0.85f,
    1f to 1f,
)

/** Where the dissolve into the background sits at [y], measured 0..1 down the panel. */
fun rampAlphaAt(y: Float): Float {
    if (y <= RAMP.first().first) return RAMP.first().second
    if (y >= RAMP.last().first) return RAMP.last().second
    for (i in 1 until RAMP.size) {
        val (toY, toA) = RAMP[i]
        if (y > toY) continue
        val (fromY, fromA) = RAMP[i - 1]
        val span = toY - fromY
        return if (span == 0f) toA else fromA + (toA - fromA) * ((y - fromY) / span)
    }
    return RAMP.last().second
}

/** 0 = off header, 1 = fully lit; in-between states sit part way. */
fun onnessOf(pc: PcState): Float = when (pc) {
    is PcState.On -> 1f
    is PcState.Waking, is PcState.Stopping -> 0.45f
    else -> 0f
}

/** The bottom edge Dusk and Daylight keep. Above ~105% the ramp has already reached the
 *  background there, so the curve would only show as a notch at the corners. */
private val CURVE_RADIUS: Dp = 40.dp

private fun DrawScope.curvedPath(width: Float, height: Float): Path {
    val r = CURVE_RADIUS.toPx()
    return Path().apply {
        moveTo(0f, 0f)
        lineTo(width, 0f)
        lineTo(width, height - r)
        arcTo(Rect(0f, height - 2 * r, width, height), 0f, 180f, false)
        close()
    }
}

/**
 * @param heightPx the panel's height, from [domeHeightPx]
 * @param onness 0..1, how lit the header is
 * @param glow 0..1, the radial bloom behind the hero
 * @param heroCentreY where the hero sits, so the bloom follows it rather than a constant
 */
fun DrawScope.drawDome(
    p: WakePalette,
    heightPx: Float,
    onness: Float,
    glow: Float,
    heroCentreY: Float,
) {
    if (heightPx <= 0f) return
    val w = size.width

    fun paint() {
        val start = Offset(w * 0.35f, 0f)
        val end = Offset(w * 0.65f, heightPx)
        drawRect(
            Brush.linearGradient(listOf(p.HeaderOffStart, p.HeaderOffEnd), start, end),
            size = Size(w, heightPx),
        )
        if (onness > 0f) {
            drawRect(
                Brush.linearGradient(listOf(p.HeaderOnStart, p.HeaderOnEnd), start, end),
                size = Size(w, heightPx),
                alpha = onness,
            )
        }
        if (p.DomeRamp) {
            drawRect(
                Brush.linearGradient(
                    colorStops = RAMP.map { (at, alpha) -> at to p.Background.copy(alpha = alpha) }.toTypedArray(),
                    start = Offset(0f, 0f),
                    end = Offset(0f, heightPx),
                ),
                size = Size(w, heightPx),
            )
        }
        if (glow > 0f) {
            drawRect(
                Brush.radialGradient(
                    listOf(p.Ring.copy(alpha = p.DomeGlowAlpha), Color.Transparent),
                    center = Offset(w / 2, heroCentreY),
                    radius = w * 0.6f,
                ),
                size = Size(w, heightPx),
                alpha = glow,
            )
        }
    }

    if (p.DomeCurved) clipPath(curvedPath(w, heightPx)) { paint() } else paint()
}
