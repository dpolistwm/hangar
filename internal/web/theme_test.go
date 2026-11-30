package web_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/web"
)

func previewTheme() web.Theme {
	return web.Theme{
		Light: map[string]string{
			"bg": "#f8fafc", "surface": "#ffffff", "raised": "#f1f5f9", "ink": "#000f3b", "muted": "#3d4766",
			"line": "#04cc981a", "line-strong": "#04cc9833", "control": "#5c6788", "accent": "#056f71",
			"accent-fill": "#04cc98", "accent-ink": "#000f3b", "accent-soft": "#dbf7f0", "ok": "#056f71",
			"ok-soft": "#dbf7f0", "warn": "#8a5a12", "warn-soft": "#fbf1df", "danger": "#a3221b",
			"danger-soft": "#fbe6e4", "info": "#2f6f8a", "info-soft": "#e3f0f5",
		},
		Dark: map[string]string{
			"bg": "#07080d", "surface": "#0e1016", "raised": "#14161f", "ink": "#eef1fa", "muted": "#b9c3e2",
			"line": "#aab4d22b", "line-strong": "#aab4d24d", "control": "#8b98c2", "accent": "#7fe5ca",
			"accent-fill": "#04cc98", "accent-ink": "#000f3b", "accent-soft": "#0f2b25", "ok": "#04cc98",
			"ok-soft": "#0f2b25", "warn": "#e0a850", "warn-soft": "#3a2c12", "danger": "#ff9a92",
			"danger-soft": "#42201d", "info": "#4a9dbd", "info-soft": "#12303b",
		},
		FontSans: "manrope",
		FontMono: "jetbrains-mono",
		RadiusSM: 4,
		RadiusMD: 8,
		RadiusLG: 12,
		Focus:    "quiet",
	}
}

var styleNonce = regexp.MustCompile(`<style nonce="([A-Za-z0-9+/=]{24})">`)

func TestThemeCSSMatchesThePreviewFixture(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "ui", "e2e", "fixtures", "cglab-theme.txt"))
	require.NoError(t, err)
	require.Equal(t, string(want), previewTheme().CSS(),
		"the e2e spec injects this fixture, so the server must produce exactly it")
}

func TestThemeIsInjectedWithTheStyleNonce(t *testing.T) {
	index := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><html><head><title>Hangar</title></head><body></body></html>")}}
	rec := serve(web.Handler(web.Options{FS: index, Theme: previewTheme()}), http.MethodGet, "/")
	body := rec.Body.String()

	meta := nonceMeta.FindStringSubmatch(body)
	require.NotNil(t, meta)
	style := styleNonce.FindStringSubmatch(body)
	require.NotNil(t, style, "the theme sits in a style element")
	require.Equal(t, meta[1], style[1], "the style element carries this response's nonce")
	require.Contains(t, rec.Header().Get("Content-Security-Policy"), "style-src 'self' 'nonce-"+meta[1]+"';")
	require.Contains(t, body, `<style nonce="`+style[1]+`">`+previewTheme().CSS()+`</style>`)
	require.Less(t, strings.Index(body, "<style"), strings.Index(body, "</head>"), "the theme is in the head")
	require.Equal(t, 1, strings.Count(body, "<style"))
}

func TestNoThemeLeavesThePageAsItWas(t *testing.T) {
	index := fstest.MapFS{"index.html": {Data: []byte("<head><title>Hangar</title></head>")}}
	plain := serve(web.Handler(web.Options{FS: index}), http.MethodGet, "/")
	themed := serve(web.Handler(web.Options{FS: index, Theme: web.Theme{FontSans: "system", FontMono: "system", Focus: "default"}}), http.MethodGet, "/")
	strip := func(s string) string { return nonceMeta.ReplaceAllString(s, "") }
	require.NotContains(t, themed.Body.String(), "<style")
	require.Equal(t, strip(plain.Body.String()), strip(themed.Body.String()), "a theme of defaults adds nothing")
	require.Equal(t,
		regexp.MustCompile(`'nonce-[^']+'`).ReplaceAllString(plain.Header().Get("Content-Security-Policy"), ""),
		regexp.MustCompile(`'nonce-[^']+'`).ReplaceAllString(themed.Header().Get("Content-Security-Policy"), ""),
		"the CSP does not change")
}

func TestThemeLoadsOnlyTheFontsItSelects(t *testing.T) {
	colours := web.Theme{Light: map[string]string{"bg": "#ffffff"}}
	require.NotContains(t, colours.CSS(), "@font-face", "a theme without bundled fonts downloads no font")
	require.NotContains(t, colours.CSS(), "--font-")
	require.NotContains(t, colours.CSS(), "--radius-")
	require.NotContains(t, colours.CSS(), "outline", "the default focus rules stay")
	require.Equal(t, "html:root{--hg-bg:#ffffff;}\n", colours.CSS())

	sans := web.Theme{FontSans: "manrope"}.CSS()
	require.Contains(t, sans, `url("/assets/fonts/manrope-latin-wght-normal-a30ddcd3.woff2")`)
	require.NotContains(t, sans, "JetBrains")
	require.Contains(t, sans, "html:root{--font-sans:Manrope,")

	mono := web.Theme{FontMono: "jetbrains-mono"}.CSS()
	require.Contains(t, mono, `url("/assets/fonts/jetbrains-mono-latin-wght-normal-18be4527.woff2")`)
	require.NotContains(t, mono, "Manrope")

	dark := web.Theme{Dark: map[string]string{"bg": "#000000"}}.CSS()
	require.Equal(t, "html:root.dark{--hg-bg:#000000;}\n", dark, "a dark-only theme writes no light block")
}

func TestThemeIgnoresValuesThatAreNotHexColours(t *testing.T) {
	css := web.Theme{
		Light: map[string]string{
			"bg":         "#000</style><script>alert(1)</script>",
			"ink":        "red",
			"bg;color":   "#ffffff",
			"surface":    "#ffffff",
			"background": "#ffffff",
		},
		FontSans: "comic-sans",
		RadiusLG: 999,
		Focus:    "loud",
	}.CSS()
	require.Equal(t, "html:root{--hg-surface:#ffffff;}\n", css,
		"only known tokens with hex values reach the page, whatever skipped validation")
	require.NotContains(t, css, "</style>")
}

func TestBundledFontsAreNamedByTheirContent(t *testing.T) {
	dir := filepath.Join("..", "..", "ui", "public", "assets", "fonts")
	refs := regexp.MustCompile(`url\("/assets/fonts/([^"]+)"\)`).FindAllStringSubmatch(previewTheme().CSS(), -1)
	require.Len(t, refs, 4, "two subsets of each bundled font")
	for _, ref := range refs {
		b, err := os.ReadFile(filepath.Join(dir, ref[1]))
		require.NoError(t, err, ref[1])
		require.Equal(t, "wOF2", string(b[:4]), "%s is a WOFF2 font", ref[1])
		sum := sha256.Sum256(b)
		require.True(t, strings.HasSuffix(ref[1], "-"+hex.EncodeToString(sum[:])[:8]+".woff2"),
			"%s carries its content hash, so a changed font gets a new name under the immutable cache", ref[1])
	}
	for _, name := range []string{"Manrope-OFL.txt", "JetBrainsMono-OFL.txt"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err, name)
		require.Contains(t, string(b), "SIL Open Font License", name)
	}
}
