/** The name the UI uses when the Instance sets none. */
export const defaultProductName = "Hangar";

function metaContent(name: string): string {
  return document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content.trim() ?? "";
}

/**
 * The name shown next to the logo and in the browser tab: `ui.product_name`,
 * which the server puts in a meta element, or Hangar when it is not set.
 */
export function productName(): string {
  return metaContent("product-name") || defaultProductName;
}

/**
 * The image shown in place of the Hangar mark (`ui.logo_url`), or undefined
 * when the Instance keeps the mark.
 */
export function logoUrl(): string | undefined {
  return metaContent("logo-url") || undefined;
}

/**
 * The image shown instead of `logoUrl()` while Hangar's theme is dark
 * (`ui.logo_url_dark`), or undefined when the light logo serves both themes.
 */
export function logoUrlDark(): string | undefined {
  return metaContent("logo-url-dark") || undefined;
}
