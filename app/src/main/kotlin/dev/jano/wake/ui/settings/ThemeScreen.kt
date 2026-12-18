package dev.jano.wake.ui.settings

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import dev.jano.wake.data.Store
import dev.jano.wake.ui.common.BodyText
import dev.jano.wake.ui.common.ListRow
import dev.jano.wake.ui.common.ScreenScaffold
import dev.jano.wake.ui.common.SectionLabel
import dev.jano.wake.ui.main.KeyValueCard
import dev.jano.wake.ui.main.Pill
import dev.jano.wake.ui.main.PillKind
import dev.jano.wake.ui.main.RowDivider
import dev.jano.wake.ui.theme.WakeColors
import dev.jano.wake.ui.theme.WakeThemeId
import dev.jano.wake.ui.theme.themeIdOrDefault

@Composable
fun ThemeScreen(store: Store, onTheme: (String) -> Unit, onBack: () -> Unit) {
    val current = themeIdOrDefault(store.settings.themeId)
    ScreenScaffold("Appearance", onBack) {
        for ((group, themes) in WakeThemeId.entries.groupBy { it.group }) {
            SectionLabel(group)
            KeyValueCard(inset = 0.dp) {
                themes.forEachIndexed { i, theme ->
                    if (i > 0) RowDivider()
                    ListRow(
                        title = theme.label,
                        onClick = { onTheme(theme.id) },
                        trailing = {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                Swatches(theme)
                                if (theme == current) Pill("Selected", PillKind.OK)
                            }
                        },
                    )
                }
            }
        }
        BodyText(
            "The six AMOLED themes sit on pure black, so an OLED screen switches those pixels off.",
            Modifier.padding(horizontal = 8.dp),
        )
    }
}

/** Enough of a theme to choose by, without applying it: lit dome, accent, card. */
@Composable
private fun Swatches(theme: WakeThemeId) {
    val p = theme.palette
    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        for (colour in listOf(p.HeaderOnEnd, p.Success, p.Surface)) {
            Dot(colour)
        }
    }
}

@Composable
private fun Dot(colour: Color) = Row(
    Modifier
        .size(14.dp)
        .background(colour, CircleShape)
        .border(1.dp, WakeColors.Outline, CircleShape),
) {}
