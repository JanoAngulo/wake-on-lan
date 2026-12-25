package main

import (
	"math"
	"testing"
)

// Expected palettes transcribed from spec-themes.md sections 2.1-2.8
// (all 21 stored color fields, in struct order).
var expectedPalettes = map[string][21]string{
	"dusk": {
		"#0F1728", "#18223A", "#26345A", "#E8EEFA", "#A3B1CC",
		"#5BD69A", "#7BE3AE", "#F5C26B", "#B9C6E0",
		"#FF9A9A", "#33192A", "#55283B",
		"#111A31", "#26385F", "#1C2C55", "#3A62AE",
		"#FFFFFF", "#D3DCF0", "#D3DCF0", "#2A56B4", "#1F4FB0",
	},
	"daylight": {
		"#F4F6FB", "#FFFFFF", "#DDE4F1", "#16203A", "#5D6B88",
		"#077A52", "#066646", "#B45309", "#64748B",
		"#C2253C", "#FDECEF", "#F3C6CE",
		"#E8EEFB", "#C7D6F2", "#EDF3FE", "#CFE0F9",
		"#16203A", "#2A56B4", "#1C3F8C", "#FFFFFF", "#45C98D",
	},
	"midnight": {
		"#000000", "#080B16", "#1B2440", "#E9EEFB", "#929FBF",
		"#8FABFF", "#B3C6FF", "#F5C26B", "#B9C6E0",
		"#FF8FA3", "#1B0A12", "#3D1626",
		"#0B1130", "#1B2A6B", "#16255E", "#3F63C8",
		"#FFFFFF", "#D7E0F7", "#9DB3EA", "#1B2E73", "#2A4BB8",
	},
	"carbon": {
		"#000000", "#0A0A0C", "#23252C", "#F2F3F5", "#9A9DA6",
		"#E9EEF7", "#F4F7FC", "#F0C475", "#B6B9C2",
		"#FF9393", "#160A0A", "#3A1E1E",
		"#121318", "#393D47", "#24262E", "#6E7384",
		"#FFFFFF", "#E8EAEF", "#A9AEB8", "#15161A", "#3A3F4A",
	},
	"abyss": {
		"#000000", "#04100F", "#113632", "#E4F5F2", "#86A9A4",
		"#2FD4C4", "#6FE6DA", "#F2C46B", "#A8C4C0",
		"#FF8E9E", "#180A10", "#3C1A24",
		"#04161A", "#0B3E4A", "#0A373F", "#1D8E9E",
		"#FFFFFF", "#D2F1EC", "#8FD6CE", "#042B28", "#0A6B61",
	},
	"nebula": {
		"#000000", "#0C0714", "#2B1B47", "#F0E9FB", "#A396BE",
		"#BE8FFF", "#D2B1FF", "#F5C26B", "#C0B4D8",
		"#FF8FB0", "#1B0912", "#3F1728",
		"#110925", "#3A1268", "#200C45", "#6B2BAE",
		"#FFFFFF", "#E6DAFB", "#B9A3EE", "#2B1060", "#5B21B6",
	},
	"ember": {
		"#000000", "#120806", "#3B1C14", "#FBEDE8", "#BE9B90",
		"#FF6F52", "#FF9A85", "#FFD166", "#D4B3A8",
		"#FF9BB5", "#1C0711", "#431927",
		"#1C0804", "#6B1F0D", "#3F0F07", "#A7451A",
		"#FFFFFF", "#FBDED3", "#EDB49E", "#5A1B0A", "#B23A17",
	},
	"moss": {
		"#000000", "#060F07", "#1B3719", "#ECF6E9", "#93AC8E",
		"#A3E635", "#BFF06B", "#F5C26B", "#B3C7AE",
		"#FF8FA3", "#1A0A10", "#3D1724",
		"#08190A", "#245420", "#143A14", "#46992F",
		"#FFFFFF", "#E5F4D8", "#B6DC98", "#14330F", "#3F6212",
	},
}

func paletteColors(p Palette) [21]string {
	return [21]string{
		p.Background, p.Surface, p.Outline, p.OnSurface, p.OnSurfaceMuted,
		p.Success, p.SuccessText, p.Warning, p.Neutral,
		p.Danger, p.DangerContainer, p.DangerOutline,
		p.HeaderOffStart, p.HeaderOffEnd, p.HeaderOnStart, p.HeaderOnEnd,
		p.OnDome, p.HeroDiscStart, p.HeroDiscEnd, p.HeroIcon, p.SnackbarAction,
	}
}

func TestAllEightThemePalettesVerbatim(t *testing.T) {
	wantIDs := []string{"dusk", "daylight", "midnight", "carbon", "abyss", "nebula", "ember", "moss"}
	if len(ThemeIDs) != 8 {
		t.Fatalf("theme count = %d", len(ThemeIDs))
	}
	for i, id := range wantIDs {
		if ThemeIDs[i] != id {
			t.Fatalf("ThemeIDs[%d] = %s, want %s", i, ThemeIDs[i], id)
		}
	}
	labels := map[string][2]string{
		"dusk": {"Dusk", "Default"}, "daylight": {"Daylight", "Light"},
		"midnight": {"Midnight", "AMOLED"}, "carbon": {"Carbon", "AMOLED"},
		"abyss": {"Abyss", "AMOLED"}, "nebula": {"Nebula", "AMOLED"},
		"ember": {"Ember", "AMOLED"}, "moss": {"Moss", "AMOLED"},
	}
	fieldNames := []string{"Background", "Surface", "Outline", "OnSurface", "OnSurfaceMuted", "Success", "SuccessText", "Warning", "Neutral", "Danger", "DangerContainer", "DangerOutline", "HeaderOffStart", "HeaderOffEnd", "HeaderOnStart", "HeaderOnEnd", "OnDome", "HeroDiscStart", "HeroDiscEnd", "HeroIcon", "SnackbarAction"}
	for id, want := range expectedPalettes {
		p := ThemeByID(id)
		if p.ID != id {
			t.Fatalf("%s: resolved ID %s", id, p.ID)
		}
		if p.Label != labels[id][0] || p.Group != labels[id][1] {
			t.Fatalf("%s: label/group = %s/%s", id, p.Label, p.Group)
		}
		got := paletteColors(p)
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s.%s = %s, want %s", id, fieldNames[i], got[i], want[i])
			}
		}
	}
	// Default theme is dusk; unknown ids fall back to dusk.
	if ThemeByID("").ID != "dusk" || ThemeByID("nope").ID != "dusk" || DefaultThemeID != "dusk" {
		t.Fatal("default theme must be dusk")
	}
	// Non-color fields (spec 2.9).
	check := func(id string, frac float64, curved, ramp bool, halo, glow, domeGlow float64, light bool) {
		p := ThemeByID(id)
		if p.DomeFraction != frac || p.DomeCurved != curved || p.DomeRamp != ramp ||
			math.Abs(p.HeroHaloAlpha-halo) > 1e-9 || math.Abs(p.HeroGlowAlpha-glow) > 1e-9 ||
			math.Abs(p.DomeGlowAlpha-domeGlow) > 1e-9 || p.IsLight != light {
			t.Errorf("%s non-color mismatch: %+v", id, p)
		}
	}
	check("dusk", 1.0, true, false, 0, 0.30, 0.26, false)
	check("daylight", 1.0, true, true, 0.12, 0.10, 0.05, true)
	for _, id := range []string{"midnight", "carbon", "abyss", "nebula", "ember", "moss"} {
		check(id, 1.3, false, true, 0, 0.30, 0.26, false)
	}
	// Private overrides + derived rules.
	dusk := ThemeByID("dusk")
	if dusk.NoticeContainerOverride != "#2B2617" || dusk.NoticeOutlineOverride != "#4A3F1F" {
		t.Fatal("dusk notice overrides")
	}
	if dusk.Ring() != "#5BD69A" || dusk.HeroOnIcon() != "#7BE3AE" ||
		dusk.NoticeContainer() != "#2B2617" || dusk.NoticeOutline() != "#4A3F1F" ||
		dusk.Snackbar() != "#E8EEFA" || dusk.SnackbarText() != "#0F1728" {
		t.Fatal("dusk derived mismatch")
	}
	day := ThemeByID("daylight")
	if day.Ring() != "#0E9F6E" || day.HeroOnFill() != "#FFFFFF" || day.HeroOnIcon() != "#0E9F6E" {
		t.Fatal("daylight derived overrides mismatch")
	}
	if ThemeByID("midnight").Ring() != "#8FABFF" || ThemeByID("ember").Ring() != "#FF6F52" ||
		ThemeByID("moss").SuccessText != "#BFF06B" {
		t.Fatal("AMOLED derived mismatch")
	}
}
