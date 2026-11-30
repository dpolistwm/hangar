package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/config"
)

const previewLight = `{"bg":"#f8fafc","surface":"#ffffff","raised":"#f1f5f9","ink":"#000f3b","muted":"#3d4766",` +
	`"line":"#04cc981a","line-strong":"#04cc9833","control":"#5c6788","accent":"#056f71","accent-fill":"#04cc98",` +
	`"accent-ink":"#000f3b","accent-soft":"#dbf7f0","ok":"#056f71","ok-soft":"#dbf7f0","warn":"#8a5a12",` +
	`"warn-soft":"#fbf1df","danger":"#a3221b","danger-soft":"#fbe6e4","info":"#2f6f8a","info-soft":"#e3f0f5"}`

const previewDark = `{"bg":"#07080d","surface":"#0e1016","raised":"#14161f","ink":"#eef1fa","muted":"#b9c3e2",` +
	`"line":"#aab4d22b","line-strong":"#aab4d24d","control":"#8b98c2","accent":"#7fe5ca","accent-fill":"#04cc98",` +
	`"accent-ink":"#000f3b","accent-soft":"#0f2b25","ok":"#04cc98","ok-soft":"#0f2b25","warn":"#e0a850",` +
	`"warn-soft":"#3a2c12","danger":"#ff9a92","danger-soft":"#42201d","info":"#4a9dbd","info-soft":"#12303b"}`

func previewEnv() []string {
	return append(validEnv(),
		"HANGAR_UI_THEME_LIGHT="+previewLight,
		"HANGAR_UI_THEME_DARK="+previewDark,
		"HANGAR_UI_THEME_FONT_SANS=manrope",
		"HANGAR_UI_THEME_FONT_MONO=jetbrains-mono",
		"HANGAR_UI_THEME_RADIUS_SM=4",
		"HANGAR_UI_THEME_RADIUS_MD=8",
		"HANGAR_UI_THEME_RADIUS_LG=12",
		"HANGAR_UI_THEME_FOCUS=quiet",
	)
}

func TestUIThemeDefaults(t *testing.T) {
	cfg, err := config.Load(config.LoadOptions{Env: validEnv()})
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	th := cfg.UI.Theme
	require.Empty(t, th.Light)
	require.Empty(t, th.Dark)
	require.Equal(t, "system", th.FontSans)
	require.Equal(t, "system", th.FontMono)
	require.Equal(t, "default", th.Focus)
	require.Zero(t, th.Radius.SM, "0 keeps Hangar's radius")
	require.Zero(t, th.Radius.MD)
	require.Zero(t, th.Radius.LG)
	require.False(t, th.IsSet(), "the default theme changes nothing")
}

func TestUIThemeFromEnvironment(t *testing.T) {
	cfg, err := config.Load(config.LoadOptions{Env: previewEnv()})
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	th := cfg.UI.Theme
	require.True(t, th.IsSet())
	require.Len(t, th.Light, 20)
	require.Len(t, th.Dark, 20)
	require.Equal(t, "#f8fafc", th.Light["bg"])
	require.Equal(t, "#04cc9833", th.Light["line-strong"], "8-digit hex keeps its alpha")
	require.Equal(t, "#07080d", th.Dark["bg"])
	require.Equal(t, "manrope", th.FontSans)
	require.Equal(t, "jetbrains-mono", th.FontMono)
	require.Equal(t, config.UIRadiusConfig{SM: 4, MD: 8, LG: 12}, th.Radius)
	require.Equal(t, "quiet", th.Focus)
}

func TestUIThemeFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hangar.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`ui:
  theme:
    light: {bg: "#F8FAFC", line-strong: "#04cc9833", accent: "#0a0"}
    dark: {bg: "#07080d"}
    font_sans: manrope
    radius: {md: 8}
    focus: quiet
`), 0o600))
	cfg, err := config.Load(config.LoadOptions{File: path, Env: validEnv()})
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	require.Equal(t, map[string]string{"bg": "#F8FAFC", "line-strong": "#04cc9833", "accent": "#0a0"}, cfg.UI.Theme.Light,
		"upper case and 3-digit hex are colours too")
	require.Equal(t, config.UIRadiusConfig{MD: 8}, cfg.UI.Theme.Radius, "an unset radius keeps Hangar's")
	require.Equal(t, "system", cfg.UI.Theme.FontMono)
}

func TestUIThemeRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		env  string
		want string
	}{
		"unknown token":     {`HANGAR_UI_THEME_LIGHT={"background":"#ffffff"}`, `ui.theme.light has an unknown colour token "background"`},
		"named colour":      {`HANGAR_UI_THEME_LIGHT={"bg":"white"}`, `ui.theme.light.bg "white" must be a hex colour: #rgb, #rrggbb or #rrggbbaa`},
		"rgb function":      {`HANGAR_UI_THEME_DARK={"ink":"rgb(1,2,3)"}`, `ui.theme.dark.ink "rgb(1,2,3)" must be a hex colour`},
		"css injection":     {`HANGAR_UI_THEME_DARK={"bg":"#000;}body{display:none"}`, `ui.theme.dark.bg "#000;}body{display:none" must be a hex colour`},
		"4 digits":          {`HANGAR_UI_THEME_LIGHT={"bg":"#ffff"}`, `ui.theme.light.bg "#ffff" must be a hex colour`},
		"no hash":           {`HANGAR_UI_THEME_LIGHT={"bg":"ffffff"}`, `ui.theme.light.bg "ffffff" must be a hex colour`},
		"bad hex digit":     {`HANGAR_UI_THEME_LIGHT={"bg":"#gggggg"}`, `ui.theme.light.bg "#gggggg" must be a hex colour`},
		"unknown sans font": {"HANGAR_UI_THEME_FONT_SANS=comic-sans", `ui.theme.font_sans "comic-sans" must be system or manrope`},
		"mono font as sans": {"HANGAR_UI_THEME_FONT_SANS=jetbrains-mono", `ui.theme.font_sans "jetbrains-mono" must be system or manrope`},
		"unknown mono font": {"HANGAR_UI_THEME_FONT_MONO=manrope", `ui.theme.font_mono "manrope" must be system or jetbrains-mono`},
		"radius too large":  {"HANGAR_UI_THEME_RADIUS_LG=33", "ui.theme.radius.lg 33 must be between 0 and 32 pixels"},
		"negative radius":   {"HANGAR_UI_THEME_RADIUS_SM=-1", "ui.theme.radius.sm -1 must be between 0 and 32 pixels"},
		"unknown focus":     {"HANGAR_UI_THEME_FOCUS=none", `ui.theme.focus "none" must be default or quiet`},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.Load(config.LoadOptions{Env: append(validEnv(), tc.env)})
			require.NoError(t, err)
			require.ErrorContains(t, cfg.Validate(), tc.want)
		})
	}

	_, err := config.Load(config.LoadOptions{Env: append(validEnv(), "HANGAR_UI_THEME_LIGHT=#ffffff")})
	require.ErrorContains(t, err, "HANGAR_UI_THEME_LIGHT", "the colour maps are JSON objects")
}
