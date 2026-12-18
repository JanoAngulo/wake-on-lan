package dev.jano.wake.ui.theme

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver

/**
 * One theme's colours. Values come from docs/specs/2026-12-18-amoled-themes-design.md
 * section 7.2; the mockup at docs/design/amoled-themes.html shows them at device scale.
 *
 * Field names are PascalCase on purpose. [WakeColors] resolves to one of these through a
 * CompositionLocal, so `WakeColors.Background` reads the same at all 143 call sites as it
 * did when WakeColors was an object. Renaming these to Kotlin convention would rewrite
 * every one of them for nothing.
 */
@Immutable
data class WakePalette(
    val Background: Color,
    val Surface: Color,
    val Outline: Color,
    val OnSurface: Color,
    val OnSurfaceMuted: Color,
    val Success: Color,
    val SuccessText: Color,
    val Warning: Color,
    val Neutral: Color,
    val Danger: Color,
    val DangerContainer: Color,
    val DangerOutline: Color,
    val HeaderOffStart: Color,
    val HeaderOffEnd: Color,
    val HeaderOnStart: Color,
    val HeaderOnEnd: Color,
    /** Text and icons drawn on the dome. White on every theme but Daylight. */
    val OnDome: Color,
    val HeroDiscStart: Color,
    val HeroDiscEnd: Color,
    val HeroIcon: Color,
    val SnackbarAction: Color,
    /** How far the dome runs before it reaches the background, as a fraction of the header. */
    val DomeFraction: Float = 1.3f,
    val DomeCurved: Boolean = false,
    val DomeRamp: Boolean = true,
    val HeroHaloAlpha: Float = 0f,
    val HeroGlowAlpha: Float = 0.30f,
    val DomeGlowAlpha: Float = 0.26f,
    val IsLight: Boolean = false,
    private val noticeContainerOverride: Color? = null,
    private val noticeOutlineOverride: Color? = null,
    private val ringOverride: Color? = null,
    private val heroOnFillOverride: Color? = null,
    private val heroOnIconOverride: Color? = null,
) {
    /**
     * The lit power ring. The theme accent everywhere but Daylight, where the ring sits on
     * a white disc rather than a dark dome and needs its own value to stay above 3:1.
     */
    val Ring: Color get() = ringOverride ?: Success

    /** The lit disc behind the ring: a tint of the ring on dark themes, opaque on Daylight. */
    val HeroOnFill: Color get() = heroOnFillOverride ?: Ring.copy(alpha = 0.10f)

    val HeroOnIcon: Color get() = heroOnIconOverride ?: SuccessText


    /** Derived from Warning, except where a theme pins its own: Dusk must not shift hue. */
    val NoticeContainer: Color get() = noticeContainerOverride ?: Warning.copy(alpha = 0.12f).compositeOver(Surface)
    val NoticeOutline: Color get() = noticeOutlineOverride ?: Warning.copy(alpha = 0.28f).compositeOver(Surface)

    /** The snackbar sheet inverts the theme, so these are correct in dark and light alike. */
    val Snackbar: Color get() = OnSurface
    val SnackbarText: Color get() = Background

}

private val Dusk = WakePalette(
    Background = Color(0xFF0F1728), Surface = Color(0xFF18223A), Outline = Color(0xFF26345A),
    OnSurface = Color(0xFFE8EEFA), OnSurfaceMuted = Color(0xFFA3B1CC),
    Success = Color(0xFF5BD69A), SuccessText = Color(0xFF7BE3AE),
    Warning = Color(0xFFF5C26B), Neutral = Color(0xFFB9C6E0),
    Danger = Color(0xFFFF9A9A), DangerContainer = Color(0xFF33192A), DangerOutline = Color(0xFF55283B),
    HeaderOffStart = Color(0xFF111A31), HeaderOffEnd = Color(0xFF26385F),
    HeaderOnStart = Color(0xFF1C2C55), HeaderOnEnd = Color(0xFF3A62AE),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFD3DCF0), HeroDiscEnd = Color(0xFFD3DCF0), HeroIcon = Color(0xFF2A56B4),
    SnackbarAction = Color(0xFF1F4FB0),
    DomeFraction = 1.0f, DomeCurved = true, DomeRamp = false,
    noticeContainerOverride = Color(0xFF2B2617), noticeOutlineOverride = Color(0xFF4A3F1F),
)

private val Daylight = WakePalette(
    Background = Color(0xFFF4F6FB), Surface = Color(0xFFFFFFFF), Outline = Color(0xFFDDE4F1),
    OnSurface = Color(0xFF16203A), OnSurfaceMuted = Color(0xFF5D6B88),
    Success = Color(0xFF077A52), SuccessText = Color(0xFF066646),
    Warning = Color(0xFFB45309), Neutral = Color(0xFF64748B),
    Danger = Color(0xFFC2253C), DangerContainer = Color(0xFFFDECEF), DangerOutline = Color(0xFFF3C6CE),
    HeaderOffStart = Color(0xFFE8EEFB), HeaderOffEnd = Color(0xFFC7D6F2),
    HeaderOnStart = Color(0xFFEDF3FE), HeaderOnEnd = Color(0xFFCFE0F9),
    OnDome = Color(0xFF16203A),
    HeroDiscStart = Color(0xFF2A56B4), HeroDiscEnd = Color(0xFF1C3F8C), HeroIcon = Color.White,
    SnackbarAction = Color(0xFF45C98D),
    DomeFraction = 1.0f, DomeCurved = true, DomeRamp = true,
    HeroHaloAlpha = 0.12f, HeroGlowAlpha = 0.10f, DomeGlowAlpha = 0.05f, IsLight = true,
    ringOverride = Color(0xFF0E9F6E),
    heroOnFillOverride = Color.White,
    heroOnIconOverride = Color(0xFF0E9F6E),
)

private val Midnight = WakePalette(
    Background = Color.Black, Surface = Color(0xFF080B16), Outline = Color(0xFF1B2440),
    OnSurface = Color(0xFFE9EEFB), OnSurfaceMuted = Color(0xFF929FBF),
    Success = Color(0xFF8FABFF), SuccessText = Color(0xFFB3C6FF),
    Warning = Color(0xFFF5C26B), Neutral = Color(0xFFB9C6E0),
    Danger = Color(0xFFFF8FA3), DangerContainer = Color(0xFF1B0A12), DangerOutline = Color(0xFF3D1626),
    HeaderOffStart = Color(0xFF0B1130), HeaderOffEnd = Color(0xFF1B2A6B),
    HeaderOnStart = Color(0xFF16255E), HeaderOnEnd = Color(0xFF3F63C8),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFD7E0F7), HeroDiscEnd = Color(0xFF9DB3EA), HeroIcon = Color(0xFF1B2E73),
    SnackbarAction = Color(0xFF2A4BB8),
)

private val Carbon = WakePalette(
    Background = Color.Black, Surface = Color(0xFF0A0A0C), Outline = Color(0xFF23252C),
    OnSurface = Color(0xFFF2F3F5), OnSurfaceMuted = Color(0xFF9A9DA6),
    Success = Color(0xFFE9EEF7), SuccessText = Color(0xFFF4F7FC),
    Warning = Color(0xFFF0C475), Neutral = Color(0xFFB6B9C2),
    Danger = Color(0xFFFF9393), DangerContainer = Color(0xFF160A0A), DangerOutline = Color(0xFF3A1E1E),
    HeaderOffStart = Color(0xFF121318), HeaderOffEnd = Color(0xFF393D47),
    HeaderOnStart = Color(0xFF24262E), HeaderOnEnd = Color(0xFF6E7384),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFE8EAEF), HeroDiscEnd = Color(0xFFA9AEB8), HeroIcon = Color(0xFF15161A),
    SnackbarAction = Color(0xFF3A3F4A),
)

private val Abyss = WakePalette(
    Background = Color.Black, Surface = Color(0xFF04100F), Outline = Color(0xFF113632),
    OnSurface = Color(0xFFE4F5F2), OnSurfaceMuted = Color(0xFF86A9A4),
    Success = Color(0xFF2FD4C4), SuccessText = Color(0xFF6FE6DA),
    Warning = Color(0xFFF2C46B), Neutral = Color(0xFFA8C4C0),
    Danger = Color(0xFFFF8E9E), DangerContainer = Color(0xFF180A10), DangerOutline = Color(0xFF3C1A24),
    HeaderOffStart = Color(0xFF04161A), HeaderOffEnd = Color(0xFF0B3E4A),
    HeaderOnStart = Color(0xFF0A373F), HeaderOnEnd = Color(0xFF1D8E9E),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFD2F1EC), HeroDiscEnd = Color(0xFF8FD6CE), HeroIcon = Color(0xFF042B28),
    SnackbarAction = Color(0xFF0A6B61),
)

private val Nebula = WakePalette(
    Background = Color.Black, Surface = Color(0xFF0C0714), Outline = Color(0xFF2B1B47),
    OnSurface = Color(0xFFF0E9FB), OnSurfaceMuted = Color(0xFFA396BE),
    Success = Color(0xFFBE8FFF), SuccessText = Color(0xFFD2B1FF),
    Warning = Color(0xFFF5C26B), Neutral = Color(0xFFC0B4D8),
    Danger = Color(0xFFFF8FB0), DangerContainer = Color(0xFF1B0912), DangerOutline = Color(0xFF3F1728),
    HeaderOffStart = Color(0xFF110925), HeaderOffEnd = Color(0xFF3A1268),
    HeaderOnStart = Color(0xFF200C45), HeaderOnEnd = Color(0xFF6B2BAE),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFE6DAFB), HeroDiscEnd = Color(0xFFB9A3EE), HeroIcon = Color(0xFF2B1060),
    SnackbarAction = Color(0xFF5B21B6),
)

private val Ember = WakePalette(
    Background = Color.Black, Surface = Color(0xFF120806), Outline = Color(0xFF3B1C14),
    OnSurface = Color(0xFFFBEDE8), OnSurfaceMuted = Color(0xFFBE9B90),
    Success = Color(0xFFFF6F52), SuccessText = Color(0xFFFF9A85),
    Warning = Color(0xFFFFD166), Neutral = Color(0xFFD4B3A8),
    Danger = Color(0xFFFF9BB5), DangerContainer = Color(0xFF1C0711), DangerOutline = Color(0xFF431927),
    HeaderOffStart = Color(0xFF1C0804), HeaderOffEnd = Color(0xFF6B1F0D),
    HeaderOnStart = Color(0xFF3F0F07), HeaderOnEnd = Color(0xFFA7451A),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFFBDED3), HeroDiscEnd = Color(0xFFEDB49E), HeroIcon = Color(0xFF5A1B0A),
    SnackbarAction = Color(0xFFB23A17),
)

private val Moss = WakePalette(
    Background = Color.Black, Surface = Color(0xFF060F07), Outline = Color(0xFF1B3719),
    OnSurface = Color(0xFFECF6E9), OnSurfaceMuted = Color(0xFF93AC8E),
    Success = Color(0xFFA3E635), SuccessText = Color(0xFFBFF06B),
    Warning = Color(0xFFF5C26B), Neutral = Color(0xFFB3C7AE),
    Danger = Color(0xFFFF8FA3), DangerContainer = Color(0xFF1A0A10), DangerOutline = Color(0xFF3D1724),
    HeaderOffStart = Color(0xFF08190A), HeaderOffEnd = Color(0xFF245420),
    HeaderOnStart = Color(0xFF143A14), HeaderOnEnd = Color(0xFF46992F),
    OnDome = Color.White,
    HeroDiscStart = Color(0xFFE5F4D8), HeroDiscEnd = Color(0xFFB6DC98), HeroIcon = Color(0xFF14330F),
    SnackbarAction = Color(0xFF3F6212),
)

/** [id] is persisted in AppSettings. Never change one; stored data points at it. */
enum class WakeThemeId(val id: String, val label: String, val group: String, val palette: WakePalette) {
    DUSK("dusk", "Dusk", "Default", Dusk),
    DAYLIGHT("daylight", "Daylight", "Light", Daylight),
    MIDNIGHT("midnight", "Midnight", "AMOLED", Midnight),
    CARBON("carbon", "Carbon", "AMOLED", Carbon),
    ABYSS("abyss", "Abyss", "AMOLED", Abyss),
    NEBULA("nebula", "Nebula", "AMOLED", Nebula),
    EMBER("ember", "Ember", "AMOLED", Ember),
    MOSS("moss", "Moss", "AMOLED", Moss),
}

/** Falls back rather than throwing, so a renamed or dropped theme cannot brick the app. */
fun themeIdOrDefault(id: String?): WakeThemeId =
    WakeThemeId.entries.firstOrNull { it.id == id } ?: WakeThemeId.DUSK
