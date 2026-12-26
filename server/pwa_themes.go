package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The color themes an agent may propose (customThemes), checked by the rules
// of the PWA's themeProblem (pwa/src/themes/parse-theme.ts): the same verdict
// on every case of testdata/pwa-settings-cases.json.

var (
	colorThemeID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	hexColor     = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

const (
	// themeTextContrast is what black must reach on a light side's background.
	themeTextContrast = 4.5
	// themeDarkTextContrast is what a dark side's text must reach on its own.
	themeDarkTextContrast = 3
)

// checkColorThemes checks {id: {name, dark, light}}.
func checkColorThemes(value json.RawMessage, spec pwaSettingSpec) string {
	var themes map[string]json.RawMessage
	if json.Unmarshal(value, &themes) != nil || themes == nil {
		return "must be an object of themes"
	}
	if len(themes) == 0 {
		return "changes no theme"
	}
	if len(themes) > spec.MaxItems {
		return fmt.Sprintf("holds more than %d themes", spec.MaxItems)
	}
	for _, id := range slices.Sorted(maps.Keys(themes)) {
		if !colorThemeID.MatchString(id) {
			return fmt.Sprintf("%q is not an id: 1 to 40 of a-z, 0-9 and -", id)
		}
		if reason := checkColorTheme(themes[id], spec); reason != "" {
			return id + ": " + reason
		}
	}
	return ""
}

// checkColorTheme decodes into maps, never a struct: encoding/json matches a
// struct's fields whatever their case, and the PWA does not.
func checkColorTheme(raw json.RawMessage, spec pwaSettingSpec) string {
	var theme map[string]json.RawMessage
	if json.Unmarshal(raw, &theme) != nil || theme == nil {
		return "must be an object with name, and dark, light or both"
	}
	for _, field := range slices.Sorted(maps.Keys(theme)) {
		if !slices.Contains([]string{"name", "dark", "light"}, field) {
			return fmt.Sprintf("unknown field %q", field)
		}
	}
	var name string
	if raw, ok := theme["name"]; !ok || isJSONNull(raw) || json.Unmarshal(raw, &name) != nil {
		return "name must be a string"
	}
	switch {
	case name == "" || utf8.RuneCountInString(name) > spec.MaxChars:
		return fmt.Sprintf("name must be 1 to %d characters", spec.MaxChars)
	case strings.TrimSpace(name) != name:
		return "name starts or ends with a space"
	case unsafeText(name):
		return "name contains control or hidden characters"
	}
	if theme["dark"] == nil && theme["light"] == nil {
		return "needs dark, light or both"
	}
	for _, mode := range []string{"dark", "light"} {
		side, ok := theme[mode]
		if !ok {
			continue
		}
		if reason := checkThemeSide(side, mode, spec.Fields); reason != "" {
			return reason
		}
	}
	return ""
}

func checkThemeSide(raw json.RawMessage, mode string, fields []string) string {
	var side map[string]json.RawMessage
	if json.Unmarshal(raw, &side) != nil || side == nil {
		return mode + " must be an object of colors"
	}
	colors := map[string]string{}
	for _, field := range slices.Sorted(maps.Keys(side)) {
		if !slices.Contains(fields, field) {
			return fmt.Sprintf("unknown field %q in %s", field, mode)
		}
		var color string
		if json.Unmarshal(side[field], &color) != nil || !hexColor.MatchString(color) {
			return fmt.Sprintf("%s.%s must be a color written #rrggbb", mode, field)
		}
		colors[field] = color
	}
	for _, field := range []string{"background", "foreground"} {
		if colors[field] == "" {
			return fmt.Sprintf("%s.%s is missing", mode, field)
		}
	}
	ground, text := colorLuminance(colors["background"]), colorLuminance(colors["foreground"])
	switch dark := ground < text; {
	case mode == "dark" && !dark:
		return "dark must have a background darker than its foreground"
	case mode == "light" && dark:
		return "light must have a background lighter than its foreground"
	}
	if ratio := colorContrast(text, ground); mode == "dark" && ratio < themeDarkTextContrast {
		return fmt.Sprintf("dark.foreground is too close to dark.background: contrast %s:1, at least %v:1 needed",
			shortRatio(ratio), themeDarkTextContrast)
	}
	if ratio := colorContrast(0, ground); mode == "light" && ratio < themeTextContrast {
		return fmt.Sprintf("light.background is too dark: black text has a contrast of only %s:1 on it, at least %v:1 needed",
			shortRatio(ratio), themeTextContrast)
	}
	return ""
}

// shortRatio rounds down, so that a ratio just short of the limit does not
// read as it.
func shortRatio(ratio float64) string {
	return strconv.FormatFloat(math.Floor(ratio*100)/100, 'f', -1, 64)
}

// colorLuminance is the WCAG relative luminance of a #rrggbb color.
func colorLuminance(hex string) float64 {
	n, _ := strconv.ParseUint(hex[1:], 16, 32)
	linear := func(shift uint) float64 {
		c := float64(n>>shift&255) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(16) + 0.7152*linear(8) + 0.0722*linear(0)
}

// colorContrast is the WCAG contrast ratio of two luminances.
func colorContrast(a, b float64) float64 {
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}
