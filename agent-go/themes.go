package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Phone themes, verbatim from app Palette.kt (see spec-themes.md sections
// 2.1-2.8). The unchanged APK never transmits its theme (no theme field exists
// in the wire protocol); the agent keeps its own local selection with the
// same ids/hexes, defaulting to dusk. An optional themeId accepted in agent
// config / UI (and leniently in pairing bodies) is the documented sync point
// for a future phone change.

const DefaultThemeID = "dusk"

// Palette mirrors WakePalette (Palette.kt:17-72): 21 stored color fields,
// 7 non-color fields, plus the private overrides only some themes set.
type Palette struct {
	ID    string
	Label string
	Group string

	Background      string
	Surface         string
	Outline         string
	OnSurface       string
	OnSurfaceMuted  string
	Success         string
	SuccessText     string
	Warning         string
	Neutral         string
	Danger          string
	DangerContainer string
	DangerOutline   string
	HeaderOffStart  string
	HeaderOffEnd    string
	HeaderOnStart   string
	HeaderOnEnd     string
	OnDome          string
	HeroDiscStart   string
	HeroDiscEnd     string
	HeroIcon        string
	SnackbarAction  string

	DomeFraction  float64
	DomeCurved    bool
	DomeRamp      bool
	HeroHaloAlpha float64
	HeroGlowAlpha float64
	DomeGlowAlpha float64
	IsLight       bool

	// Private overrides (empty = not set by this theme).
	RingOverride            string
	HeroOnFillOverride      string
	HeroOnIconOverride      string
	NoticeContainerOverride string
	NoticeOutlineOverride   string
}

// Derived colors reproduce Palette.kt:54-71 rules instead of storing copies.

func (p Palette) Ring() string {
	if p.RingOverride != "" {
		return p.RingOverride
	}
	return p.Success
}

func (p Palette) HeroOnIcon() string {
	if p.HeroOnIconOverride != "" {
		return p.HeroOnIconOverride
	}
	return p.SuccessText
}

// HeroOnFill: opaque override if set, else Ring at alpha 0.10 composited
// over Surface (CSS has no lone-alpha hex; the phone draws alpha color).
func (p Palette) HeroOnFill() string {
	if p.HeroOnFillOverride != "" {
		return p.HeroOnFillOverride
	}
	return blendOver(p.Ring(), 0.10, p.Surface)
}

func (p Palette) NoticeContainer() string {
	if p.NoticeContainerOverride != "" {
		return p.NoticeContainerOverride
	}
	return blendOver(p.Warning, 0.12, p.Surface)
}

func (p Palette) NoticeOutline() string {
	if p.NoticeOutlineOverride != "" {
		return p.NoticeOutlineOverride
	}
	return blendOver(p.Warning, 0.28, p.Surface)
}

// Snackbar = OnSurface; SnackbarText = Background (Palette.kt:70-71).
func (p Palette) Snackbar() string     { return p.OnSurface }
func (p Palette) SnackbarText() string { return p.Background }

func blendOver(fg string, alpha float64, bg string) string {
	fr, fgG, fb := hexRGB(fg)
	br, bgG, bb := hexRGB(bg)
	r := int(float64(fr)*alpha + float64(br)*(1-alpha) + 0.5)
	g := int(float64(fgG)*alpha + float64(bgG)*(1-alpha) + 0.5)
	b := int(float64(fb)*alpha + float64(bb)*(1-alpha) + 0.5)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func hexRGB(hex string) (int, int, int) {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0, 0, 0
	}
	r, _ := strconv.ParseInt(hex[0:2], 16, 32)
	g, _ := strconv.ParseInt(hex[2:4], 16, 32)
	b, _ := strconv.ParseInt(hex[4:6], 16, 32)
	return int(r), int(g), int(b)
}

// ThemeIDs in enum order (Palette.kt:188-197).
var ThemeIDs = []string{"dusk", "daylight", "midnight", "carbon", "abyss", "nebula", "ember", "moss"}

var themesByID = map[string]Palette{}

func init() {
	for _, p := range allPalettes() {
		themesByID[p.ID] = p
	}
}

// ThemeByID resolves an id like themeIdOrDefault: unknown/empty -> dusk.
func ThemeByID(id string) Palette {
	if p, ok := themesByID[id]; ok {
		return p
	}
	return themesByID[DefaultThemeID]
}

func ValidThemeID(id string) bool {
	_, ok := themesByID[id]
	return ok
}

func AllThemes() []Palette {
	out := make([]Palette, 0, len(ThemeIDs))
	for _, id := range ThemeIDs {
		out = append(out, themesByID[id])
	}
	return out
}

func allPalettes() []Palette {
	// Non-color defaults (Palette.kt:40-47) unless a theme overrides:
	// DomeFraction 1.3, DomeCurved false, DomeRamp true, HeroHaloAlpha 0,
	// HeroGlowAlpha 0.30, DomeGlowAlpha 0.26, IsLight false.
	return []Palette{
		{
			// dusk (Dusk, Default) - Palette.kt:76-89 - THE DEFAULT
			ID: "dusk", Label: "Dusk", Group: "Default",
			Background: "#0F1728", Surface: "#18223A", Outline: "#26345A",
			OnSurface: "#E8EEFA", OnSurfaceMuted: "#A3B1CC",
			Success: "#5BD69A", SuccessText: "#7BE3AE",
			Warning: "#F5C26B", Neutral: "#B9C6E0",
			Danger: "#FF9A9A", DangerContainer: "#33192A", DangerOutline: "#55283B",
			HeaderOffStart: "#111A31", HeaderOffEnd: "#26385F",
			HeaderOnStart: "#1C2C55", HeaderOnEnd: "#3A62AE",
			OnDome: "#FFFFFF", HeroDiscStart: "#D3DCF0", HeroDiscEnd: "#D3DCF0",
			HeroIcon: "#2A56B4", SnackbarAction: "#1F4FB0",
			DomeFraction: 1.0, DomeCurved: true, DomeRamp: false,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
			NoticeContainerOverride: "#2B2617", NoticeOutlineOverride: "#4A3F1F",
		},
		{
			// daylight (Daylight, Light) - Palette.kt:91-107 - only light theme
			ID: "daylight", Label: "Daylight", Group: "Light",
			Background: "#F4F6FB", Surface: "#FFFFFF", Outline: "#DDE4F1",
			OnSurface: "#16203A", OnSurfaceMuted: "#5D6B88",
			Success: "#077A52", SuccessText: "#066646",
			Warning: "#B45309", Neutral: "#64748B",
			Danger: "#C2253C", DangerContainer: "#FDECEF", DangerOutline: "#F3C6CE",
			HeaderOffStart: "#E8EEFB", HeaderOffEnd: "#C7D6F2",
			HeaderOnStart: "#EDF3FE", HeaderOnEnd: "#CFE0F9",
			OnDome: "#16203A", HeroDiscStart: "#2A56B4", HeroDiscEnd: "#1C3F8C",
			HeroIcon: "#FFFFFF", SnackbarAction: "#45C98D",
			DomeFraction: 1.0, DomeCurved: true, DomeRamp: true,
			HeroHaloAlpha: 0.12, HeroGlowAlpha: 0.10, DomeGlowAlpha: 0.05, IsLight: true,
			RingOverride: "#0E9F6E", HeroOnFillOverride: "#FFFFFF", HeroOnIconOverride: "#0E9F6E",
		},
		{
			// midnight (Midnight, AMOLED) - Palette.kt:109-120
			ID: "midnight", Label: "Midnight", Group: "AMOLED",
			Background: "#000000", Surface: "#080B16", Outline: "#1B2440",
			OnSurface: "#E9EEFB", OnSurfaceMuted: "#929FBF",
			Success: "#8FABFF", SuccessText: "#B3C6FF",
			Warning: "#F5C26B", Neutral: "#B9C6E0",
			Danger: "#FF8FA3", DangerContainer: "#1B0A12", DangerOutline: "#3D1626",
			HeaderOffStart: "#0B1130", HeaderOffEnd: "#1B2A6B",
			HeaderOnStart: "#16255E", HeaderOnEnd: "#3F63C8",
			OnDome: "#FFFFFF", HeroDiscStart: "#D7E0F7", HeroDiscEnd: "#9DB3EA",
			HeroIcon: "#1B2E73", SnackbarAction: "#2A4BB8",
			DomeFraction: 1.3, DomeCurved: false, DomeRamp: true,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
		},
		{
			// carbon (Carbon, AMOLED) - Palette.kt:122-133
			ID: "carbon", Label: "Carbon", Group: "AMOLED",
			Background: "#000000", Surface: "#0A0A0C", Outline: "#23252C",
			OnSurface: "#F2F3F5", OnSurfaceMuted: "#9A9DA6",
			Success: "#E9EEF7", SuccessText: "#F4F7FC",
			Warning: "#F0C475", Neutral: "#B6B9C2",
			Danger: "#FF9393", DangerContainer: "#160A0A", DangerOutline: "#3A1E1E",
			HeaderOffStart: "#121318", HeaderOffEnd: "#393D47",
			HeaderOnStart: "#24262E", HeaderOnEnd: "#6E7384",
			OnDome: "#FFFFFF", HeroDiscStart: "#E8EAEF", HeroDiscEnd: "#A9AEB8",
			HeroIcon: "#15161A", SnackbarAction: "#3A3F4A",
			DomeFraction: 1.3, DomeCurved: false, DomeRamp: true,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
		},
		{
			// abyss (Abyss, AMOLED) - Palette.kt:135-146
			ID: "abyss", Label: "Abyss", Group: "AMOLED",
			Background: "#000000", Surface: "#04100F", Outline: "#113632",
			OnSurface: "#E4F5F2", OnSurfaceMuted: "#86A9A4",
			Success: "#2FD4C4", SuccessText: "#6FE6DA",
			Warning: "#F2C46B", Neutral: "#A8C4C0",
			Danger: "#FF8E9E", DangerContainer: "#180A10", DangerOutline: "#3C1A24",
			HeaderOffStart: "#04161A", HeaderOffEnd: "#0B3E4A",
			HeaderOnStart: "#0A373F", HeaderOnEnd: "#1D8E9E",
			OnDome: "#FFFFFF", HeroDiscStart: "#D2F1EC", HeroDiscEnd: "#8FD6CE",
			HeroIcon: "#042B28", SnackbarAction: "#0A6B61",
			DomeFraction: 1.3, DomeCurved: false, DomeRamp: true,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
		},
		{
			// nebula (Nebula, AMOLED) - Palette.kt:148-159
			ID: "nebula", Label: "Nebula", Group: "AMOLED",
			Background: "#000000", Surface: "#0C0714", Outline: "#2B1B47",
			OnSurface: "#F0E9FB", OnSurfaceMuted: "#A396BE",
			Success: "#BE8FFF", SuccessText: "#D2B1FF",
			Warning: "#F5C26B", Neutral: "#C0B4D8",
			Danger: "#FF8FB0", DangerContainer: "#1B0912", DangerOutline: "#3F1728",
			HeaderOffStart: "#110925", HeaderOffEnd: "#3A1268",
			HeaderOnStart: "#200C45", HeaderOnEnd: "#6B2BAE",
			OnDome: "#FFFFFF", HeroDiscStart: "#E6DAFB", HeroDiscEnd: "#B9A3EE",
			HeroIcon: "#2B1060", SnackbarAction: "#5B21B6",
			DomeFraction: 1.3, DomeCurved: false, DomeRamp: true,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
		},
		{
			// ember (Ember, AMOLED) - Palette.kt:161-172
			ID: "ember", Label: "Ember", Group: "AMOLED",
			Background: "#000000", Surface: "#120806", Outline: "#3B1C14",
			OnSurface: "#FBEDE8", OnSurfaceMuted: "#BE9B90",
			Success: "#FF6F52", SuccessText: "#FF9A85",
			Warning: "#FFD166", Neutral: "#D4B3A8",
			Danger: "#FF9BB5", DangerContainer: "#1C0711", DangerOutline: "#431927",
			HeaderOffStart: "#1C0804", HeaderOffEnd: "#6B1F0D",
			HeaderOnStart: "#3F0F07", HeaderOnEnd: "#A7451A",
			OnDome: "#FFFFFF", HeroDiscStart: "#FBDED3", HeroDiscEnd: "#EDB49E",
			HeroIcon: "#5A1B0A", SnackbarAction: "#B23A17",
			DomeFraction: 1.3, DomeCurved: false, DomeRamp: true,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
		},
		{
			// moss (Moss, AMOLED) - Palette.kt:174-185
			ID: "moss", Label: "Moss", Group: "AMOLED",
			Background: "#000000", Surface: "#060F07", Outline: "#1B3719",
			OnSurface: "#ECF6E9", OnSurfaceMuted: "#93AC8E",
			Success: "#A3E635", SuccessText: "#BFF06B",
			Warning: "#F5C26B", Neutral: "#B3C7AE",
			Danger: "#FF8FA3", DangerContainer: "#1A0A10", DangerOutline: "#3D1724",
			HeaderOffStart: "#08190A", HeaderOffEnd: "#245420",
			HeaderOnStart: "#143A14", HeaderOnEnd: "#46992F",
			OnDome: "#FFFFFF", HeroDiscStart: "#E5F4D8", HeroDiscEnd: "#B6DC98",
			HeroIcon: "#14330F", SnackbarAction: "#3F6212",
			DomeFraction: 1.3, DomeCurved: false, DomeRamp: true,
			HeroHaloAlpha: 0, HeroGlowAlpha: 0.30, DomeGlowAlpha: 0.26, IsLight: false,
		},
	}
}
