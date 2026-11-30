---
description: "Show your own logo and name in Hangar's web UI with ui.logo_url and ui.product_name, and restyle it with ui.theme."
---

# Branding

The web UI shows the Hangar mark and the name Hangar in the top bar, on the home page and in the browser tab. To show your own logo and name instead, set these keys under `ui`:

| Key | Environment variable | Does |
|---|---|---|
| `ui.logo_url` | `HANGAR_UI_LOGO_URL` | The image shown in place of the Hangar mark. Empty keeps the mark. |
| `ui.logo_url_dark` | `HANGAR_UI_LOGO_URL_DARK` | The image shown in place of `ui.logo_url` while the web UI's theme is dark. Empty shows `ui.logo_url` in both themes. |
| `ui.product_name` | `HANGAR_UI_PRODUCT_NAME` | The name shown next to the logo and in the browser tab, at most 40 characters. Empty keeps Hangar. |

```yaml
ui:
  logo_url: https://cdn.example.com/acme-logo.svg
  product_name: Acme Models
```

## The logo

`ui.logo_url` takes one of these:

- An absolute `https` URL. The web UI's Content Security Policy allows images from `https` sites, so the browser loads the image from there.
- A data URI of a PNG, JPEG, WebP or SVG image, such as `data:image/svg+xml;base64,...`. Use this on a network without internet access, so the browser loads nothing from outside.

The UI shows the logo in a square: 24 pixels high in the top bar and 48 on the home page. A square image, or an SVG with a square `viewBox`, looks best. The logo is decorative: the product name or a label always sits next to it.

### A logo for the dark theme

A logo drawn for a light background can disappear in the dark theme. Set `ui.logo_url_dark` to a version for dark backgrounds, such as a white one, in the same forms as `ui.logo_url`. The UI then shows `ui.logo_url` in the light theme and `ui.logo_url_dark` in the dark theme, and follows the theme each user picks in the UI, not only their system setting. `ui.logo_url_dark` needs `ui.logo_url`: Hangar refuses to start with only the dark one.

```yaml
ui:
  logo_url: https://cdn.example.com/acme-logo.svg
  logo_url_dark: https://cdn.example.com/acme-logo-white.svg
```

## The name

With `ui.product_name` set, the browser tab reads "Tokens · Acme Models" instead of "Tokens · Hangar", and the top bar, the search box and the sign-in page use the name. A long name is shortened with an ellipsis in the top bar. The footer still says that the Instance runs Hangar and names its licence.

Both keys change only the web UI's own name. Text that describes the software, such as help text, error messages and the home page, the API, the CLI, `hangar version` and the documentation links keep the name Hangar.

## Colours, fonts and focus

`ui.theme` restyles the web UI with its own design tokens, so it can follow your design system. Every part is optional, and a part you leave out keeps Hangar's look.

| Key | Environment variable | Does |
|---|---|---|
| `ui.theme.light`, `ui.theme.dark` | `HANGAR_UI_THEME_LIGHT`, `HANGAR_UI_THEME_DARK`, each a JSON object | Colours for each theme. The keys are Hangar's tokens: `bg`, `surface`, `raised`, `ink`, `muted`, `line`, `line-strong`, `control`, `accent`, `accent-fill`, `accent-ink`, `accent-soft`, `ok`, `ok-soft`, `warn`, `warn-soft`, `danger`, `danger-soft`, `info` and `info-soft`. Each value is a hex colour: `#rgb`, `#rrggbb` or `#rrggbbaa`. |
| `ui.theme.font_sans` | `HANGAR_UI_THEME_FONT_SANS` | `system`, or `manrope`. |
| `ui.theme.font_mono` | `HANGAR_UI_THEME_FONT_MONO` | `system`, or `jetbrains-mono`. |
| `ui.theme.radius.sm`, `.md`, `.lg` | `HANGAR_UI_THEME_RADIUS_SM`, `_MD`, `_LG` | Corner radii in pixels, from 1 to 32. 0 keeps Hangar's 3, 6 and 10. |
| `ui.theme.focus` | `HANGAR_UI_THEME_FOCUS` | `default`, or `quiet`. |

The tokens mean:

- `bg`, `surface` and `raised` are the page, cards and raised areas. `ink` and `muted` are text. `line` and `line-strong` are borders, and `control` is the edge of a text box or a select.
- `accent` is links and the active state. `accent-fill` fills primary buttons, with `accent-ink` as their text. `accent-soft` is a quiet tint of the accent.
- `ok`, `warn`, `danger` and `info` colour messages and badges, each with a `-soft` background.

Choose colours with enough contrast: Hangar does not check them. Text in `ink` and `muted` needs at least 4.5:1 on `bg` and `surface`, and `accent-ink` needs 4.5:1 on `accent-fill`.

The image bundles Manrope and JetBrains Mono under the SIL Open Font License, and serves them from the Instance, so the browser loads nothing from outside. A browser downloads a font only when the theme selects it.

With `focus: quiet`, the UI draws a thin outline only around a control reached by keyboard. A text box shows focus by an accent-coloured border instead of an outline. Nothing is outlined after a mouse click, and the page heading that the UI focuses after navigation has no outline. Keyboard users still see where they are on every control.

Hangar writes the theme into the page in a style element under the page's nonce, so the Content Security Policy does not change. It accepts only hex colours and the listed fonts, so a theme cannot add other CSS.

This theme follows a design system with a teal accent, an off-white light theme and a near-black dark theme:

```yaml
ui:
  theme:
    light:
      bg: "#f8fafc"
      surface: "#ffffff"
      raised: "#f1f5f9"
      ink: "#000f3b"
      muted: "#3d4766"
      line: "#04cc981a"
      line-strong: "#04cc9833"
      control: "#5c6788"
      accent: "#056f71"
      accent-fill: "#04cc98"
      accent-ink: "#000f3b"
      accent-soft: "#dbf7f0"
      ok: "#056f71"
      ok-soft: "#dbf7f0"
      warn: "#8a5a12"
      warn-soft: "#fbf1df"
      danger: "#a3221b"
      danger-soft: "#fbe6e4"
      info: "#2f6f8a"
      info-soft: "#e3f0f5"
    dark:
      bg: "#07080d"
      surface: "#0e1016"
      raised: "#14161f"
      ink: "#eef1fa"
      muted: "#b9c3e2"
      line: "#aab4d22b"
      line-strong: "#aab4d24d"
      control: "#8b98c2"
      accent: "#7fe5ca"
      accent-fill: "#04cc98"
      accent-ink: "#000f3b"
      accent-soft: "#0f2b25"
      ok: "#04cc98"
      ok-soft: "#0f2b25"
      warn: "#e0a850"
      warn-soft: "#3a2c12"
      danger: "#ff9a92"
      danger-soft: "#42201d"
      info: "#4a9dbd"
      info-soft: "#12303b"
    font_sans: manrope
    font_mono: jetbrains-mono
    radius: {sm: 4, md: 8, lg: 12}
    focus: quiet
```
