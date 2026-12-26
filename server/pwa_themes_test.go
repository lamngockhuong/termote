package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Every reason names the theme and what is wrong in words an agent can act on.
func TestColorThemeReasons(t *testing.T) {
	const dark = `"dark":{"background":"#181613","foreground":"#d8d0c3"}`
	for themes, want := range map[string]string{
		`5`:                       "must be an object of themes",
		`{}`:                      "changes no theme",
		`{"Mine":{}}`:             `"Mine" is not an id`,
		`{"mine":null}`:           "mine: must be an object with name",
		`{"mine":{"nam":"x"}}`:    `mine: unknown field "nam"`,
		`{"mine":{` + dark + `}}`: "mine: name must be a string",
		`{"mine":{"name":"` + strings.Repeat("é", 41) + `",` + dark + `}}`:              "mine: name must be 1 to 40 characters",
		`{"mine":{"name":" x",` + dark + `}}`:                                           "mine: name starts or ends with a space",
		`{"mine":{"name":"a\u202eb",` + dark + `}}`:                                     "mine: name contains control or hidden",
		`{"mine":{"name":"x"}}`:                                                         "mine: needs dark, light or both",
		`{"mine":{"name":"x","dark":null}}`:                                             "mine: dark must be an object of colors",
		`{"mine":{"name":"x","dark":{"Red":"#ffffff"}}}`:                                `mine: unknown field "Red" in dark`,
		`{"mine":{"name":"x","dark":{"red":"red"}}}`:                                    "mine: dark.red must be a color written #rrggbb",
		`{"mine":{"name":"x","light":{"background":"#ffffff"}}}`:                        "mine: light.foreground is missing",
		`{"mine":{"name":"x","dark":{"background":"#ffffff","foreground":"#000000"}}}`:  "dark must have a background darker",
		`{"mine":{"name":"x","light":{"background":"#000000","foreground":"#ffffff"}}}`: "light must have a background lighter",
		`{"mine":{"name":"x","dark":{"background":"#000000","foreground":"#595959"}}}`:  "dark.foreground is too close to dark.background: contrast 2.99:1, at least 3:1",
		`{"mine":{"name":"x","light":{"background":"#747474","foreground":"#000000"}}}`: "light.background is too dark: black text has a contrast of only 4.49:1 on it, at least 4.5:1",
		`{"a":{"name":"x",` + dark + `},"b":{"name":""}}`:                               "b: name must be 1 to 40",
	} {
		_, problems := validateSettingsProposal([]byte(`{"customThemes":` + themes + `}`))
		if len(problems) != 1 || !strings.Contains(problems[0].Reason, want) {
			t.Errorf("%s: %v, want a reason with %q", themes, problems, want)
		}
	}
}

// As many themes as a browser keeps, every color of both modes named, still
// fit in one proposal.
func TestColorThemesFitAProposal(t *testing.T) {
	spec, ok := pwaSettings.spec("customThemes")
	if !ok {
		t.Fatal("customThemes is not in the schema")
	}
	side := func(background, foreground string) map[string]string {
		colors := map[string]string{}
		for _, field := range spec.Fields {
			colors[field] = "#a1b2c3"
		}
		colors["background"], colors["foreground"] = background, foreground
		return colors
	}
	themes := map[string]any{}
	for i := range spec.MaxItems {
		id := fmt.Sprintf("%02d", i) + strings.Repeat("x", 38)
		themes[id] = map[string]any{
			"name":  strings.Repeat("😀", spec.MaxChars),
			"dark":  side("#000000", "#ffffff"),
			"light": side("#ffffff", "#000000"),
		}
	}
	raw, err := json.MarshalIndent(map[string]any{"customThemes": themes}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	values, problems := validateSettingsProposal(raw)
	if problems != nil || len(values) != 1 {
		t.Fatalf("%d bytes: %v", len(raw), problems)
	}
}
