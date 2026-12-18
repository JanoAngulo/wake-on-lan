package dev.jano.wake.ui.main

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import dev.jano.wake.status.PcState
import dev.jano.wake.ui.icons.WakeIcons
import dev.jano.wake.ui.theme.Motion
import dev.jano.wake.ui.theme.WakeColors
import dev.jano.wake.ui.theme.WakeShapes
import dev.jano.wake.ui.theme.WakeType

enum class HeroStyle { BUTTON, ERROR, INDICATOR, DIM }

fun heroStyleOf(pc: PcState): HeroStyle = when (pc) {
    is PcState.Off, is PcState.Waking -> HeroStyle.BUTTON
    is PcState.DidntWake -> HeroStyle.ERROR
    is PcState.On -> HeroStyle.INDICATOR
    is PcState.Stopping, is PcState.Away, PcState.Checking -> HeroStyle.DIM
}

/**
 * The header's content only. Its gradient is drawn by MainScreen, because at
 * DomeFraction 1.5 the gradient outgrows the header and has to reach over the cards.
 */
@Composable
fun Header(
    deviceName: String,
    showChevron: Boolean,
    pc: PcState,
    caption: String,
    heroDescription: String,
    reducedMotion: Boolean,
    haptics: Haptics,
    onWake: () -> Unit,
    onOpenSettings: () -> Unit,
    onSwitchDevice: () -> Unit,
    locked: Boolean = false,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth(),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Spacer(Modifier.windowInsetsTopHeight(WindowInsets.statusBars))
        Row(
            modifier = Modifier.fillMaxWidth().height(56.dp).padding(start = 12.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .then(if (showChevron) Modifier.clip(CircleShape).clickable(onClickLabel = "Switch device", onClick = onSwitchDevice) else Modifier)
                    .padding(horizontal = 12.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(deviceName, style = WakeType.DeviceName, color = WakeColors.OnDome, maxLines = 1)
                if (showChevron) Icon(WakeIcons.ChevronDown, null, tint = WakeColors.OnDome.copy(alpha = 0.8f), modifier = Modifier.size(18.dp))
            }
            Box(
                modifier = Modifier
                    .size(48.dp)
                    .clip(CircleShape)
                    .clickable(onClickLabel = "Open settings", role = Role.Button, onClick = onOpenSettings)
                    .semantics { contentDescription = "Settings" },
                contentAlignment = Alignment.Center,
            ) {
                Icon(WakeIcons.Gear, contentDescription = null, tint = WakeColors.OnDome, modifier = Modifier.size(22.dp))
            }
        }
        Spacer(Modifier.height(20.dp))
        Hero(pc, heroDescription, reducedMotion, haptics, onWake)
        Spacer(Modifier.height(22.dp))
        AnimatedContent(
            targetState = caption to locked,
            transitionSpec = { fadeIn(tween(Motion.CROSSFADE_MS)) togetherWith fadeOut(tween(Motion.CROSSFADE_MS)) },
            label = "caption",
        ) { (text, isLocked) ->
            Row(
                modifier = Modifier.padding(horizontal = 24.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (isLocked) LockedPill()
                Text(
                    text,
                    style = WakeType.HeroCaption,
                    color = WakeColors.OnDome,
                    textAlign = TextAlign.Center,
                    // Not a live region: the waking timer changes every second. MainScreen announces
                    // state changes once instead (Presentation.announcement).
                )
            }
        }
        Spacer(Modifier.height(52.dp))
    }
}

/** White-on-glass so it reads on the header gradient; the status pills below are for the dark surface. */
@Composable
private fun LockedPill() {
    Row(
        modifier = Modifier
            .heightIn(min = 30.dp)
            .background(WakeColors.Background.copy(alpha = 0.38f), WakeShapes.Pill)
            .border(1.dp, WakeColors.OnDome.copy(alpha = 0.28f), WakeShapes.Pill)
            .padding(horizontal = 12.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(WakeIcons.Lock, contentDescription = null, tint = WakeColors.OnDome, modifier = Modifier.size(16.dp))
        Text("Locked", style = WakeType.Pill, color = WakeColors.OnDome, maxLines = 1)
    }
}

@Composable
private fun Hero(pc: PcState, description: String, reducedMotion: Boolean, haptics: Haptics, onWake: () -> Unit) {
    val style = heroStyleOf(pc)
    val clickable = pc is PcState.Off || pc is PcState.DidntWake
    val lighting = style == HeroStyle.INDICATOR
    val spec = when {
        reducedMotion -> tween<Color>(Motion.REDUCED_MS)
        lighting -> tween(Motion.FOCAL_IN_MS, easing = Motion.EmphasizedDecelerate)
        else -> tween(Motion.FOCAL_OUT_MS, easing = Motion.EmphasizedAccelerate)
    }
    // The unlit disc is a two-stop gradient, and a brush cannot go through
    // animateColorAsState. Animate both stops on one spec so they stay in step and the
    // BUTTON-to-INDICATOR crossfade reads as it always has.
    val discStart by animateColorAsState(
        when (style) {
            HeroStyle.BUTTON, HeroStyle.ERROR -> WakeColors.HeroDiscStart
            HeroStyle.INDICATOR -> WakeColors.HeroOnFill
            HeroStyle.DIM -> Color.Transparent
        }, spec, label = "discStart",
    )
    val discEnd by animateColorAsState(
        when (style) {
            HeroStyle.BUTTON, HeroStyle.ERROR -> WakeColors.HeroDiscEnd
            HeroStyle.INDICATOR -> WakeColors.HeroOnFill
            HeroStyle.DIM -> Color.Transparent
        }, spec, label = "discEnd",
    )
    val border by animateColorAsState(
        when (style) {
            HeroStyle.INDICATOR -> WakeColors.Ring
            HeroStyle.DIM -> WakeColors.Neutral.copy(alpha = 0.45f)
            else -> Color.Transparent
        }, spec, label = "border",
    )
    val ring by animateColorAsState(
        when (style) {
            HeroStyle.BUTTON -> WakeColors.OnDome.copy(alpha = 0.12f)
            HeroStyle.ERROR -> WakeColors.Warning.copy(alpha = 0.30f)
            else -> Color.Transparent
        }, spec, label = "ring",
    )
    // On paper there is no glow to give, so a translucent ring outside stands in for one.
    val halo by animateColorAsState(
        if (lighting) WakeColors.Ring.copy(alpha = WakeColors.HeroHaloAlpha) else Color.Transparent,
        spec, label = "halo",
    )
    val iconTint by animateColorAsState(
        when (style) {
            HeroStyle.BUTTON, HeroStyle.ERROR -> WakeColors.HeroIcon
            HeroStyle.INDICATOR -> WakeColors.HeroOnIcon
            HeroStyle.DIM -> WakeColors.Neutral
        }, spec, label = "icon",
    )
    val glow by animateFloatAsState(if (lighting) 1f else 0f, tween(Motion.FOCAL_IN_MS), label = "heroGlow")

    val spinning = !reducedMotion && (pc is PcState.Waking || pc is PcState.Stopping)
    val spin = if (spinning) {
        rememberInfiniteTransition(label = "spin").animateFloat(
            0f, 360f, infiniteRepeatable(tween(Motion.SPIN_MS, easing = LinearEasing), RepeatMode.Restart), label = "angle",
        ).value
    } else null

    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val pressScale by animateFloatAsState(if (pressed && clickable && !reducedMotion) 0.96f else 1f, tween(Motion.PRESS_MS), label = "press")

    // drawBehind runs at draw time, where the composable getter cannot be read. Hoist.
    val c = WakeColors

    Box(
        modifier = Modifier
            .size(148.dp)
            .drawBehind {
                val radius = size.minDimension / 2
                if (glow > 0f) {
                    drawCircle(
                        Brush.radialGradient(
                            listOf(c.Ring.copy(alpha = c.HeroGlowAlpha), Color.Transparent),
                            radius = radius * 1.5f,
                        ),
                        radius = radius * 1.5f,
                        alpha = glow,
                    )
                }
                if (halo.alpha > 0f) drawCircle(halo, radius = radius + 7.dp.toPx(), style = Stroke(9.dp.toPx()))
                drawCircle(ring, radius = radius + 5.dp.toPx(), style = Stroke(10.dp.toPx()))
                if (spin != null) {
                    val arcRadius = radius + 11.dp.toPx()
                    val stroke = Stroke(4.dp.toPx(), cap = StrokeCap.Round)
                    drawCircle(c.OnDome.copy(alpha = 0.16f), radius = arcRadius, style = Stroke(4.dp.toPx()))
                    drawArc(
                        c.OnDome, spin, 94f, false,
                        topLeft = Offset(center.x - arcRadius, center.y - arcRadius),
                        size = Size(2 * arcRadius, 2 * arcRadius),
                        style = stroke,
                    )
                }
            }
            .scale(pressScale)
            .clip(CircleShape)
            .background(Brush.linearGradient(listOf(discStart, discEnd)))
            .border(3.dp, border, CircleShape)
            .then(
                if (clickable) {
                    Modifier.clickable(interaction, ripple(), role = Role.Button, onClickLabel = "Wake") {
                        haptics.press()
                        onWake()
                    }
                } else Modifier,
            )
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(WakeIcons.Power, contentDescription = null, tint = iconTint, modifier = Modifier.size(56.dp))
    }
}
