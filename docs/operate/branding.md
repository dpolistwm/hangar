---
description: "Show your own logo and name in Hangar's web UI with ui.logo_url and ui.product_name."
---

# Branding

The web UI shows the Hangar mark and the name Hangar in the top bar, on the home page and in the browser tab. To show your own logo and name instead, set two keys under `ui`:

| Key | Environment variable | Does |
|---|---|---|
| `ui.logo_url` | `HANGAR_UI_LOGO_URL` | The image shown in place of the Hangar mark. Empty keeps the mark. |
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

## The name

With `ui.product_name` set, the browser tab reads "Tokens · Acme Models" instead of "Tokens · Hangar", and the top bar, the search box and the sign-in page use the name. A long name is shortened with an ellipsis in the top bar. The footer still says that the Instance runs Hangar and names its licence.

Both keys change only the web UI's own name. Text that describes the software, such as help text, error messages and the home page, the API, the CLI, `hangar version` and the documentation links keep the name Hangar.
