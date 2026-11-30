package web

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/hangar-hub/hangar/internal/config"
)

// Theme restyles the UI (ui.theme): colour tokens for each theme, the fonts
// the image bundles, corner radii and the focus style. The zero Theme, or
// one of defaults, changes nothing.
type Theme struct {
	// Light and Dark map colour tokens, such as bg and accent-fill, to hex
	// colours.
	Light, Dark map[string]string
	// FontSans is system or manrope; FontMono is system or jetbrains-mono.
	FontSans, FontMono string
	// RadiusSM, RadiusMD and RadiusLG are corner radii in pixels; 0 keeps
	// Hangar's.
	RadiusSM, RadiusMD, RadiusLG int
	// Focus is default or quiet.
	Focus string
}

var themeColour = regexp.MustCompile(`^#([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})$`)

const themeMaxRadius = 32

const (
	unicodeLatin    = "U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD"
	unicodeLatinExt = "U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF"
)

type bundledFont struct {
	family, file, weights, stack string
	hashes                       map[string]string
}

var (
	fontManrope = bundledFont{
		family:  "Manrope",
		file:    "manrope",
		weights: "200 800",
		stack:   `Manrope,ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif`,
		hashes:  map[string]string{"latin": "a30ddcd3", "latin-ext": "3911b66d"},
	}
	fontJetBrainsMono = bundledFont{
		family:  "JetBrains Mono",
		file:    "jetbrains-mono",
		weights: "100 800",
		stack:   `"JetBrains Mono",ui-monospace,"SF Mono",Menlo,Consolas,monospace`,
		hashes:  map[string]string{"latin": "18be4527", "latin-ext": "79bfdab9"},
	}
)

func (f bundledFont) faces() []string {
	face := func(subset, ranges string) string {
		return `@font-face{font-family:"` + f.family + `";font-style:normal;font-weight:` + f.weights +
			`;font-display:swap;src:url("/assets/fonts/` + f.file + "-" + subset + "-wght-normal-" + f.hashes[subset] + `.woff2") format("woff2");unicode-range:` + ranges + "}"
	}
	return []string{face("latin-ext", unicodeLatinExt), face("latin", unicodeLatin)}
}

const quietFocusInteractive = `a,button,input,select,textarea,summary,[role=button],[role=link],[role=menuitem],[role=menuitemcheckbox],[role=menuitemradio],[role=option],[role=tab],[role=radio],[role=checkbox],[role=switch],[role=treeitem],[role=gridcell],[contenteditable]`

var quietFocus = []string{
	"html:root :focus-visible{outline:1px solid var(--hg-accent);outline-offset:2px}",
	`html:root [tabindex="-1"]:not(` + quietFocusInteractive + `):focus,html:root h1:not([tabindex="0"]):focus{outline:none}`,
	"html:root input:not([type=checkbox],[type=radio],[type=range],[type=color],[type=file],[type=button],[type=submit],[type=reset],[type=image]):focus-visible,html:root select:focus-visible,html:root textarea:focus-visible{outline:none;border-color:var(--hg-accent)}",
	"html:root :focus:not(:focus-visible){outline:none}",
}

func colours(m map[string]string) string {
	known := map[string]bool{}
	for _, tok := range config.UIThemeTokens {
		known[tok] = true
	}
	names := make([]string, 0, len(m))
	for name, v := range m {
		if known[name] && themeColour.MatchString(v) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		b.WriteString("--hg-" + name + ":" + m[name] + ";")
	}
	return b.String()
}

// CSS returns the stylesheet the server adds to the page for t, one rule
// per line, or "" when t changes nothing. Its selectors outrank the UI's
// own, so the order of the two stylesheets does not matter.
func (t Theme) CSS() string {
	var lines []string
	var root strings.Builder
	if t.FontSans == "manrope" {
		lines = append(lines, fontManrope.faces()...)
		root.WriteString("--font-sans:" + fontManrope.stack + ";")
	}
	if t.FontMono == "jetbrains-mono" {
		lines = append(lines, fontJetBrainsMono.faces()...)
		root.WriteString("--font-mono:" + fontJetBrainsMono.stack + ";")
	}
	for _, r := range []struct {
		name string
		px   int
	}{{"sm", t.RadiusSM}, {"md", t.RadiusMD}, {"lg", t.RadiusLG}} {
		if r.px > 0 && r.px <= themeMaxRadius {
			root.WriteString("--radius-" + r.name + ":" + strconv.Itoa(r.px) + "px;")
		}
	}
	root.WriteString(colours(t.Light))
	if root.Len() > 0 {
		lines = append(lines, "html:root{"+root.String()+"}")
	}
	if dark := colours(t.Dark); dark != "" {
		lines = append(lines, "html:root.dark{"+dark+"}")
	}
	if t.Focus == "quiet" {
		lines = append(lines, quietFocus...)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}
