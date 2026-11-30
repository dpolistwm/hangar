import { expect, type Page, test } from "@playwright/test";

// ui.logo_url_dark swaps the logo while Hangar's own theme is dark, which an
// SVG in <img> cannot see by itself. The server puts both logos in meta
// elements; here they are added to the served index.html, as the server does.

const svg = (fill: string) =>
  `data:image/svg+xml;base64,${Buffer.from(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="${fill}"/></svg>`,
  ).toString("base64")}`;
const light = svg("#040e39");
const dark = svg("#ffffff");

async function withLogos(page: Page, logos: { light: string; dark?: string }) {
  await page.route(
    (url) => !url.pathname.startsWith("/api/") && !/\.[a-z0-9]+$/i.test(url.pathname),
    async (route) => {
      const res = await route.fetch();
      const meta =
        `<meta name="logo-url" content="${logos.light}" />` +
        (logos.dark ? `<meta name="logo-url-dark" content="${logos.dark}" />` : "");
      const body = (await res.text()).replace("<head>", `<head>${meta}`);
      await route.fulfill({ response: res, body });
    },
  );
}

async function visibleLogos(page: Page) {
  await expect(page.locator(`img[src="${light}"]`).first()).toBeAttached();
  return {
    light: await page.locator(`img[src="${light}"]:visible`).count(),
    dark: await page.locator(`img[src="${dark}"]:visible`).count(),
  };
}

const cases = [
  { name: "the system's light theme", system: "light", saved: null, shows: "light" },
  { name: "the system's dark theme", system: "dark", saved: null, shows: "dark" },
  {
    name: "a dark theme picked in Hangar on a light system",
    system: "light",
    saved: "dark",
    shows: "dark",
  },
  {
    name: "a light theme picked in Hangar on a dark system",
    system: "dark",
    saved: "light",
    shows: "light",
  },
] as const;

for (const c of cases) {
  test(`shows only the ${c.shows} logo in ${c.name}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: c.system });
    if (c.saved) {
      await page.addInitScript(
        (pref) => window.localStorage.setItem("hangar-theme", pref),
        c.saved,
      );
    }
    await withLogos(page, { light, dark });
    await page.goto("/auth/login");
    const seen = await visibleLogos(page);
    expect(seen[c.shows]).toBeGreaterThan(0);
    expect(seen[c.shows === "light" ? "dark" : "light"]).toBe(0);
  });
}

test("shows ui.logo_url in the dark theme when no dark logo is set", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await withLogos(page, { light });
  await page.goto("/auth/login");
  const seen = await visibleLogos(page);
  expect(seen.light).toBeGreaterThan(0);
  expect(seen.dark).toBe(0);
});
