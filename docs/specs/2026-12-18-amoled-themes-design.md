# Themes — design

Date: 2026-12-18
Status: approved. No open questions.

## 1. Intent

Wake has one hard-coded theme, Dusk. It is navy, and it is the only option.

This change turns the single palette into a set of eight, and adds a picker in Settings.
Six of the new themes are true black, for the OLED panels that almost every Android phone
now uses, where a navy background lights every pixel it covers. One is a light theme, for
daylight. Dusk itself stays, unchanged, and stays the default.

The colours are approved. A preview at real device scale drove every decision:
`docs/design/amoled-themes.html`.

## 2. Goals

- Eight themes: Dusk, Daylight, and six on a `#000000` background.
- A gradient identity per theme, strongest at the top of the main screen.
- A picker in Settings that stores the choice and survives a restart.
- Dusk looks exactly as it does today. Nobody is moved off it.
- No regression in readability. Every theme meets WCAG AA for text.

## 3. Non-goals

- Following the system light/dark setting. Daylight is a manual choice like any other.
- Per-device themes. The choice is per app, not per PC.
- Material You / dynamic colour from the wallpaper.
- Animating between themes. A change applies at once.

## 4. Anti-goals

These make the work a failure even if it ships and runs.

- A theme where the lit power ring does not read as "the PC is on".
- A theme whose "on" colour can be mistaken for the warning amber.
- A gradient so bright that AMOLED saves nothing. The point is black pixels.
- A migration that resets anyone's paired devices. The stored JSON must keep loading.

## 5. Constraints

- `WakeColors` is an `object` read at 143 sites across 18 files. The change must not
  rewrite all 143.
- Two places read colour at class-load time, and several more read it at draw time rather
  than composition time. They break under a theme that changes at runtime. Section 8.2
  lists them.
- `AppSettings` is `@Serializable` and stored as one JSON string in DataStore. Any new
  field needs a default so stored JSON still parses.
- The app is edge-to-edge with transparent system bars. `android:windowBackground` is
  painted before Compose draws anything.
- `MainActivity` hard-codes dark system bars and `Header` hard-codes `Color.White`. Both
  assume a dark theme. Daylight breaks that assumption.

## 6. Approaches

**A. A palette type behind a `CompositionLocal`.** Turn `WakeColors` from an `object`
into a `data class`, and expose the current one through a `staticCompositionLocalOf`.
Re-declare the name `WakeColors` as a `@Composable` getter for that local, so existing
call sites keep their exact spelling.

**B. Pass a palette parameter down the tree.** Explicit, no hidden state, easy to test.
It also means touching the signature of nearly every composable in the app.

**C. Keep the `object` and swap its fields with `var`.** Smallest diff. Compose would not
recompose on the change, because plain `var` fields are not observable. It also makes the
palette global mutable state, which breaks previews showing two themes at once.

**Chosen: A.** It keeps about 140 of the 143 call sites untouched, recomposes correctly,
and lets a `@Preview` wrap any composable in any theme. B costs a large mechanical diff
for a benefit the app does not need. C does not actually work.

## 7. The palettes

### 7.1 Shared rules

- `Success` is the theme accent. There is no separate green. The power ring, its glow and
  every OK pill share one colour, so they can never disagree.
- `Warning` stays amber and `Neutral` stays grey. They carry meaning that must not move
  with decoration.
- Danger is a rose or red tuned per theme, and never the theme accent.
- Cards are a brush, not a flat fill: `linearGradient(176°, Surface → Background)`. This
  needs no extra token.
- `NoticeContainer` is `Warning` at 12% over `Surface`. `NoticeOutline` is `Warning` at
  28% over `Surface`. Derived, except in Dusk, which pins its shipped `#2B2617` and
  `#4A3F1F`: the derivation turns its warm olive into a cool blue-grey, and goal 4 says
  Dusk looks exactly as it does today.
- `Snackbar` is `OnSurface` and its text is `Background`. The sheet inverts the theme, so
  this is correct in both dark themes and Daylight without a special case.
- `SnackbarAction` cannot be derived. It sits on the inverted sheet, so a dark theme needs
  a dark accent and Daylight needs a light one. It is stored per theme.
- `Success` is also the app's brand colour, away from the main screen. Material `primary`
  is `Success` and `onPrimary` is `Background`. See 7.4.

### 7.2 Tokens

| Token | Dusk | Daylight | Midnight | Carbon | Abyss | Nebula | Ember | Moss |
|---|---|---|---|---|---|---|---|---|
| Background | `#0F1728` | `#F4F6FB` | `#000000` | `#000000` | `#000000` | `#000000` | `#000000` | `#000000` |
| Surface | `#18223A` | `#FFFFFF` | `#080B16` | `#0A0A0C` | `#04100F` | `#0C0714` | `#120806` | `#060F07` |
| Outline | `#26345A` | `#DDE4F1` | `#1B2440` | `#23252C` | `#113632` | `#2B1B47` | `#3B1C14` | `#1B3719` |
| OnSurface | `#E8EEFA` | `#16203A` | `#E9EEFB` | `#F2F3F5` | `#E4F5F2` | `#F0E9FB` | `#FBEDE8` | `#ECF6E9` |
| OnSurfaceMuted | `#A3B1CC` | `#5D6B88` | `#929FBF` | `#9A9DA6` | `#86A9A4` | `#A396BE` | `#BE9B90` | `#93AC8E` |
| Success (accent) | `#5BD69A` | `#077A52` | `#8FABFF` | `#E9EEF7` | `#2FD4C4` | `#BE8FFF` | `#FF6F52` | `#A3E635` |
| SuccessText | `#7BE3AE` | `#066646` | `#B3C6FF` | `#F4F7FC` | `#6FE6DA` | `#D2B1FF` | `#FF9A85` | `#BFF06B` |
| Ring | = accent | `#0E9F6E` | = accent | = accent | = accent | = accent | = accent | = accent |
| Warning | `#F5C26B` | `#B45309` | `#F5C26B` | `#F0C475` | `#F2C46B` | `#F5C26B` | `#FFD166` | `#F5C26B` |
| Neutral | `#B9C6E0` | `#64748B` | `#B9C6E0` | `#B6B9C2` | `#A8C4C0` | `#C0B4D8` | `#D4B3A8` | `#B3C7AE` |
| Danger | `#FF9A9A` | `#C2253C` | `#FF8FA3` | `#FF9393` | `#FF8E9E` | `#FF8FB0` | `#FF9BB5` | `#FF8FA3` |
| DangerContainer | `#33192A` | `#FDECEF` | `#1B0A12` | `#160A0A` | `#180A10` | `#1B0912` | `#1C0711` | `#1A0A10` |
| DangerOutline | `#55283B` | `#F3C6CE` | `#3D1626` | `#3A1E1E` | `#3C1A24` | `#3F1728` | `#431927` | `#3D1724` |
| HeaderOffStart | `#111A31` | `#E8EEFB` | `#0B1130` | `#121318` | `#04161A` | `#110925` | `#1C0804` | `#08190A` |
| HeaderOffEnd | `#26385F` | `#C7D6F2` | `#1B2A6B` | `#393D47` | `#0B3E4A` | `#3A1268` | `#6B1F0D` | `#245420` |
| HeaderOnStart | `#1C2C55` | `#EDF3FE` | `#16255E` | `#24262E` | `#0A373F` | `#200C45` | `#3F0F07` | `#143A14` |
| HeaderOnEnd | `#3A62AE` | `#CFE0F9` | `#3F63C8` | `#6E7384` | `#1D8E9E` | `#6B2BAE` | `#A7451A` | `#46992F` |
| OnDome | `#FFFFFF` | `#16203A` | `#FFFFFF` | `#FFFFFF` | `#FFFFFF` | `#FFFFFF` | `#FFFFFF` | `#FFFFFF` |
| HeroDiscStart | `#D3DCF0` | `#2A56B4` | `#D7E0F7` | `#E8EAEF` | `#D2F1EC` | `#E6DAFB` | `#FBDED3` | `#E5F4D8` |
| HeroDiscEnd | `#D3DCF0` | `#1C3F8C` | `#9DB3EA` | `#A9AEB8` | `#8FD6CE` | `#B9A3EE` | `#EDB49E` | `#B6DC98` |
| HeroIcon | `#2A56B4` | `#FFFFFF` | `#1B2E73` | `#15161A` | `#042B28` | `#2B1060` | `#5A1B0A` | `#14330F` |
| SnackbarAction | `#1F4FB0` | `#45C98D` | `#2A4BB8` | `#3A3F4A` | `#0A6B61` | `#5B21B6` | `#B23A17` | `#3F6212` |

Shape and behaviour, also per palette:

| Property | Dusk | Daylight | The six AMOLED |
|---|---|---|---|
| `domeFraction` | 1.0 | 1.0 | 1.3 |
| `domeCurved` | true | true | false |
| `domeRamp` | false | true | true |
| `heroOnFill` | `Ring` @ 10% | `#FFFFFF` opaque | `Ring` @ 10% |
| `heroOnIcon` | `SuccessText` | `#0E9F6E` | `SuccessText` |
| `heroHaloAlpha` | 0 | 0.12 | 0 |
| `heroGlowAlpha` | 0.30 | 0.10 | 0.30 |
| `domeGlowAlpha` | 0.26 | 0.05 | 0.26 |
| `isLight` | false | true | false |

Daylight is the odd one in that table, and 7.3 says why.

### 7.3 Three accents were adjusted

Carbon's accent was `#C7CCD6`. At 5% chroma it read as the grey dim state, which the app
already uses for Away, Checking and Stopping. It is now `#E9EEF7`. A near-white ring reads
as powered and keeps Carbon free of hue.

Ember's accent was `#FF7A59`, 30° from the warning amber. It is now `#FF6F52`, at 32°.
This is the narrowest margin in the set. It is acceptable because every pill in the app
pairs its colour with a word, so colour never carries meaning alone.

Daylight needs a separate `Ring`, and a different hero entirely.

On a light background there is no glow to give. A glow is emission against darkness, so a
lighter ring on paper only loses contrast. "On" has to be carried by saturation and fill.

Three things were wrong at first. The dome carried a green radial wash at 26%, and green
over pale blue reads as grey-green, which is what made the whole header look muddy. The
ring had to be dark to hold a 3:1 edge against that pale dome, so it looked heavy. And the
disc was a faint tint, leaving the ring as a lone outline.

The fix:

1. `domeGlowAlpha` drops to 0.05. This was the largest single improvement.
2. The lit disc becomes **opaque white**. That gives the ring a clean, bright backdrop
   instead of pale blue.
3. The ring brightens to a vivid emerald `#0E9F6E`, which clears 3.4:1 against white. It
   only clears it because of step 2 — the same colour against the pale dome is 2.8:1 and
   fails.
4. A translucent green halo at 12% sits outside the ring, standing in for the glow.

Every other theme sets `Ring` to its accent and keeps a tinted disc.

### 7.4 The brand colour away from the main screen

`HeroDisc` is read at 17 sites, and only one is the power disc. The other 16 use it as a
flat brand colour: the pairing text field's border, label and cursor, the filled Pair and
Unlock buttons, the setup guide's numbered circles, the icon chips in Privacy and PC setup
help, the "Wake all" button, and Material `primary`.

**Those 16 now use `Success`, the theme accent.** Decided 2026-12-18. Ember's text field
focus ring is coral, Moss's is lime. The alternative was `HeroDiscStart`, a pale tint of
each theme, which was quieter but left setup and settings feeling detached from the chosen
theme.

`HeroDiscStart` and `HeroDiscEnd` keep their one remaining job: the unlit power disc.

One caveat. In Ember the coral accent sits close to the rose danger colour, so a focused
text field reads a little warmer than ideal. Ember is the only theme affected, and the
field carries a label, so nothing depends on colour alone.

## 8. The how

### 8.1 The palette type and the local

In `ui/theme/Color.kt`:

- `data class WakePalette(...)` with one field per token and property above.
- Eight `val`s, one per theme.
- `enum class WakeThemeId(val id: String, val label: String, val palette: WakePalette)`.
  The `id` is stored, so it must stay stable. The `label` is what Settings shows.
- `val LocalWakePalette = staticCompositionLocalOf { Dusk }`.
- `val WakeColors: WakePalette @Composable @ReadOnlyComposable get() = LocalWakePalette.current`.

That last line is the trick that keeps the call sites. `WakeColors.Background` still
compiles and now resolves per theme.

`WakeTheme` takes the chosen `WakeThemeId`, builds `darkColorScheme` or `lightColorScheme`
from `palette.isLight` inside the composable instead of at the top level, and provides the
local.

### 8.2 Every place that reads colour outside composition

A `@Composable` getter cannot be read from a non-composable scope. These must change.

1. `ui/main/Pill.kt` — `enum class PillKind(val color: Color)` captures colour when the
   class loads. Drop the constructor parameter. `PillKind` becomes a plain `OK / WARN /
   NEUTRAL`, and `Pill` resolves the colour from the palette in a `when`.
2. `ui/main/ActionButtons.kt:77` — `private val DangerFill = WakeColors.Danger.copy(...)`.
   Move it inside the composable that uses it.
3. `ui/main/Header.kt` and `ui/main/ActionButtons.kt` — `drawBehind` and `Canvas` lambdas
   run at draw time. Read `val c = WakeColors` into a local above the modifier chain and
   use `c.X` inside the lambda.
4. `ui/theme/Theme.kt` — the top-level `private val scheme = darkColorScheme(...)`. Build
   it inside `WakeTheme` from the palette.

### 8.3 The dome

The gradient dissolves into the page over `domeFraction` of the header. For the AMOLED six
that is 130%, so the panel is a third again as tall as the header and the cards sit on its
tail. For Dusk and Daylight it is 100%, with the curved bottom edge kept.
AMOLED six that is 150%, so the panel is half again as tall as the header and the cards
sit on its tail. For Dusk and Daylight it is 100%, with the curved bottom edge kept.

Measure the header, do not assume a height. The preview hard-codes 360 dp from a 40 dp
status bar, but the real header is a status-bar inset plus 56 + 20 + 148 + 22 + caption +
52 dp. A gesture-nav phone, a punch-hole device and a caption that wraps at a large font
scale all move it. Report the header's measured height with `onSizeChanged` and size the
dome from that. If the fade stays constant while the header grows, the ramp lands part way
up the hero.

At 150% the dome is taller than the header, so it can no longer be a background on the
header `Column`. It moves to `MainScreen`, drawn behind the scrolling content, inside the
scrolling `Column` so that it scrolls with the page. Verify that `Modifier.drawBehind`
applied after `verticalScroll` draws in scrolled coordinates. If it does not, use a `Box`
with an explicit gradient as the first child instead.

Layers, bottom to top:

1. `linearGradient(160°)` from `HeaderOffStart` to `HeaderOffEnd`.
2. The same from `HeaderOnStart` to `HeaderOnEnd`, at the existing `onness` alpha.
3. When `domeRamp`, a ramp to `Background`: transparent to 24%, 45% at 58%, 85% at 84%,
   opaque at 100%. Dusk and Daylight set `domeRamp = false`, because a solid band clipped
   by the curve is what Dusk does today.
4. When on, a radial `Ring` glow at `domeGlowAlpha`, 250 dp radius, centred on the hero.

### 8.4 The hero disc

`HeroDisc` becomes a two-stop gradient. `Hero` currently animates it with a single
`animateColorAsState` and `.background(disc)`, and a brush cannot go through that.

Animate both stops with two `animateColorAsState` calls sharing one `AnimationSpec`, then
build the brush from the animated pair. They stay in step, and the BUTTON to INDICATOR
crossfade reads as it does now. Dusk keeps a flat disc by setting both stops to `#D3DCF0`.

`heroOnFill` is a colour, not a brush, so the lit disc animates with a single
`animateColorAsState` as it does today. Daylight's opaque white is just another value
there — no special case beyond the palette.

### 8.5 Light mode

Daylight is the only `isLight` palette, and it is the reason for four changes that no dark
theme needs.

1. `MainActivity` calls `enableEdgeToEdge` with `SystemBarStyle.dark(...)` hard-coded, so
   bar icons stay light. It must choose `dark` or `light` from the palette, which means
   the stored theme has to be known before the call, or the call has to be repeated when
   the theme changes.
2. `ui/main/Header.kt` hard-codes `Color.White` for the device name, the chevron, the gear,
   the caption, the Locked pill and the spinner arc. All become `OnDome`.
3. `WakeTheme` must build `lightColorScheme()` for it. This changes `Switch`, `AlertDialog`,
   `OutlinedTextField` and the ripple.
4. `android:windowBackground` can no longer be a single static colour. See 8.7.

### 8.6 Storing the choice

- `AppSettings` gains `val themeId: String = WakeThemeId.DUSK.id`. The default keeps old
  stored JSON parsing without a migration, and keeps existing users on Dusk.
- An unknown stored id falls back to the default rather than throwing.
- `SettingsViewModel` gains `onTheme(id: String)`, following the existing `onHaptics`
  pattern.

### 8.7 First frame

DataStore answers asynchronously, and `onCreate` runs again on every rotation, process
death and system dark-mode toggle. Holding the window blank until the store answers would
show the XML background each time — navy, under a Daylight or AMOLED theme.

So the chosen id is mirrored into `SharedPreferences`, which `onCreate` can read at once.
`MainActivity` resolves that mirror first, sets the bar style and `window` background from
it, and seeds the composition with it, then follows DataStore once it answers. DataStore
stays the source of truth; the mirror only decides frame zero. `android:windowBackground`
stays Dusk navy for the very first launch of a fresh install, which starts on Dusk anyway.

### 8.8 Settings UI

- A new row in `SettingsScreen`: "Appearance", subtitle "Theme and colours".
- A new `ThemeScreen`, following the shape of `AdvancedScreen`'s poll-interval list: one
  `KeyValueCard`, one `ListRow` per theme, a `Pill("Selected", PillKind.OK)` on the current
  one. Group the rows under `SectionLabel`s: Default, Light, AMOLED.
- Each row shows a small swatch strip so the choice is visible without applying it. Three
  circles is enough: the lit dome end, the accent and the surface.
- A new route in `ui/Nav.kt`.

## 9. Testing

A unit test over all eight palettes, asserting what the preview checks. **All ratios are
WCAG relative luminance. Chroma and hue are HSL, not OKLCH** — chroma is
`(max(r,g,b) - min(r,g,b)) / 255` and hue is the HSL hue angle. An OKLCH reading fails five
of the six approved AMOLED accents, so the colour space is not optional.

- `OnSurface` on `Surface` is at least 4.5:1.
- `OnSurfaceMuted` on `Surface` is at least 4.5:1.
- `SuccessText` on an OK pill fill is at least 4.5:1.
- `Danger` on `DangerContainer` is at least 4.5:1.
- `SnackbarAction` on `Snackbar` is at least 4.5:1.
- `Ring` has chroma of at least 0.25, or is at least 1.35× `Neutral` by relative
  luminance. The second clause is what lets Carbon's near-white ring pass.
- `Ring` is at least 30° of hue from `Warning`.
- `Ring` against **the lit disc fill composited over the midpoint of `HeaderOnStart` and
  `HeaderOnEnd`** is at least 3:1, and `heroOnIcon` against the same backdrop is at least
  3:1. One rule for every theme, opaque fill or tint.

  Measure against the composited fill, not the bare dome. The ring's inner edge sits on
  the fill, and for a tinted fill that colour is pulled towards the ring, which cuts the
  separation. The looser reading passed Ember at 3.06 when the true figure was 2.71.
  Catching that is why `HeaderOnStart` and `HeaderOnEnd` were darkened 15% for Ember and
  5% for Abyss.
- `Background` on `Success` is at least 4.5:1, because that pair is the filled Pair and
  Unlock buttons.

Also:

- A round-trip test that `AppSettings` JSON written before this change still parses, and
  yields Dusk.
- Existing tests must keep passing. None of them assert on colour today.

## 10. Left to the builder

- The icon for the Appearance row. `WakeIcons` has no palette or brush glyph yet.
- The exact swatch shape in the theme rows.
- Whether `WakePalette` is one flat `data class` or is split into nested groups. Flat
  matches the current `WakeColors` and keeps the call sites identical, which is the
  recommendation.
- A `@Preview` per theme. Useful, and cheap once the local exists.

## 11. Decisions taken

All settled on 2026-12-18, each against a mockup at real device scale.

| Decision | Outcome |
|---|---|
| Dome shape | The gradient dissolves into the page rather than ending at a curve. |
| Fade distance | 130% of the header, for the AMOLED six. Set to 150% from the mockup, lowered after seeing it on a real device, whose header is taller than the mockup assumed. |
| "On" colour | The theme accent, shared by the ring, its glow and every OK pill. |
| Does Dusk survive | Yes, unchanged, and it stays the default. Nobody is moved off it. |
| A light theme | Yes — Daylight, one theme, pale header. |
| Daylight's hero | Opaque white disc, vivid emerald ring, soft halo. |
| Brand colour on other screens | The theme accent, at all 16 sites. See 7.4. |

The files that record these: this document, and the mockup at
`docs/design/amoled-themes.html`, which carries every palette and runs the checks in
section 9 in the browser.

### Where the sites in 7.4 are

- `ui/main/ActionButtons.kt:309-310` — the filled Unlock button
- `ui/common/Components.kt:205,207,209` and `ui/setup/SetupScreens.kt:89-91` — text field
  focus border, focus label, cursor
- `ui/common/Components.kt:105` — active toggle background
- `ui/settings/DevicePickerSheet.kt:36` — the "Wake all" text button
- `ui/settings/SetupGuideScreen.kt:102,105` — numbered step circles
- `ui/settings/PcSetupHelpScreen.kt:117,120` and `ui/settings/PrivacyScreen.kt:87,90` —
  icon chips
- `ui/theme/Theme.kt:9` — Material `primary`
