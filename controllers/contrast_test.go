package controllers

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var cssColor = regexp.MustCompile(`--v097-([a-z0-9-]+):\s*#([0-9a-f]{6});`)

func colorsOf(block string) map[string]string {
	colors := map[string]string{"white": "ffffff"}
	for _, m := range cssColor.FindAllStringSubmatch(block, -1) {
		colors[m[1]] = m[2]
	}
	return colors
}

// luminance and contrast follow WCAG 2.1.
func luminance(hex string) float64 {
	sum := 0.0
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		value, _ := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
		c := float64(value) / 255
		if c <= 0.03928 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		sum += weight * c
	}
	return sum
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// WCAG 1.4.3 asks for 4.5:1.
func TestColorsAreReadable(t *testing.T) {
	raw, err := os.ReadFile("../static/css/v097-custom.css")
	if err != nil {
		t.Fatal(err)
	}
	light, rest, _ := strings.Cut(string(raw), "body.dark-mode {")
	dark, rules, _ := strings.Cut(rest, "}")
	themes := map[string]map[string]string{"light": colorsOf(light), "dark": colorsOf(light)}
	for name, color := range colorsOf(dark) {
		themes["dark"][name] = color
	}
	for theme, colors := range themes {
		for _, pair := range [][2]string{
			{"white", "accent"}, {"white", "accent-hover"}, {"white", "success"}, {"white", "success-hover"},
			{"white", "danger"}, {"white", "danger-hover"}, {"white", "info"}, {"white", "info-hover"},
			{"white", "amber"}, {"white", "amber-hover"}, {"white", "pink"}, {"white", "pink-hover"},
			{"on-warning", "warning"}, {"on-warning", "warning-hover"},
			{"text-mute", "surface"}, {"text-mute", "surface-2"}, {"text-mute", "bg"},
			{"accent-text", "surface"}, {"accent-text", "surface-2"}, {"accent-text", "bg"},
			{"success-text", "surface"}, {"warning-text", "surface"}, {"danger-text", "surface"}, {"info-text", "surface"},
		} {
			if colors[pair[0]] == "" || colors[pair[1]] == "" {
				t.Errorf("%s: %s or %s is not defined", theme, pair[0], pair[1])
				continue
			}
			if got := contrast(colors[pair[0]], colors[pair[1]]); got < 4.5 {
				t.Errorf("%s: %s on %s has a contrast of %.2f", theme, pair[0], pair[1], got)
			}
		}
	}
	if regexp.MustCompile(`[ {]color: var\(--v097-accent-hover\)`).MatchString(rules) {
		t.Error("accent-hover is a background, use accent-text for text")
	}
}

var fixedTextColor = regexp.MustCompile(`style="(?:[^"]*;)?\s*color:\s*(?:#|grey)[^"]*"`)

// A fixed color fits only one of the two themes.
func TestViewsUseTheColorsOfTheTheme(t *testing.T) {
	files, err := filepath.Glob("../views/*.html")
	if err != nil || len(files) == 0 {
		t.Fatal("no views found", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if found := fixedTextColor.FindAllString(string(raw), -1); len(found) > 0 {
			t.Errorf("%s: %d fixed text colors, for example %s", file, len(found), found[0])
		}
	}
}

// The logo is a black picture without a background, so it has to turn white on the dark sidebar.
func TestLogoIsVisibleInTheDarkTheme(t *testing.T) {
	raw, err := os.ReadFile("../static/css/v097-custom.css")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`body\.dark-mode \.brand-image \{[^}]*filter: invert\(1\)`).Match(raw) {
		t.Error("the logo stays black in the dark theme")
	}
}
