import { readFileSync } from "node:fs";
import { expect, type Page, test } from "@playwright/test";

const css = readFileSync(new URL("./fixtures/cglab-theme.txt", import.meta.url), "utf8");

async function withTheme(page: Page) {
  await page.route(
    (url) => !url.pathname.startsWith("/api/") && !/\.[a-z0-9]+$/i.test(url.pathname),
    async (route) => {
      const res = await route.fetch();
      const csp = res.headers()["content-security-policy"] ?? "";
      const nonce = /'nonce-([^']+)'/.exec(csp)?.[1] ?? "";
      const body = (await res.text()).replace(
        "</head>",
        `<style nonce="${nonce}">${css}</style></head>`,
      );
      await route.fulfill({ response: res, body });
    },
  );
}

async function open(page: Page, system: "light" | "dark", saved?: "light" | "dark") {
  await page.emulateMedia({ colorScheme: system });
  if (saved) {
    await page.addInitScript((pref) => window.localStorage.setItem("hangar-theme", pref), saved);
  }
  await withTheme(page);
  await page.goto("/auth/login");
  await expect(page.locator("main")).toBeVisible();
}

const background = (page: Page) =>
  page.evaluate(() => getComputedStyle(document.body).backgroundColor);

const cases = [
  { name: "the system's light theme", system: "light", saved: undefined, bg: "rgb(248, 250, 252)" },
  { name: "the system's dark theme", system: "dark", saved: undefined, bg: "rgb(7, 8, 13)" },
  {
    name: "a dark theme picked in Hangar on a light system",
    system: "light",
    saved: "dark",
    bg: "rgb(7, 8, 13)",
  },
  {
    name: "a light theme picked in Hangar on a dark system",
    system: "dark",
    saved: "light",
    bg: "rgb(248, 250, 252)",
  },
] as const;

for (const c of cases) {
  test(`paints the theme's ground in ${c.name}`, async ({ page }) => {
    await open(page, c.system, c.saved);
    await expect.poll(() => background(page)).toBe(c.bg);
  });
}

test("fills primary buttons with the theme's accent and its ink", async ({ page }) => {
  await open(page, "light");
  const button = page.getByRole("button", { name: /sign in/i }).last();
  await expect(button).toHaveCSS("background-color", "rgb(4, 204, 152)");
  await expect(button).toHaveCSS("color", "rgb(0, 15, 59)");
});

test("sets text in the bundled Manrope, loaded from the Instance", async ({ page }) => {
  const fonts: Record<string, number> = {};
  page.on("response", (r) => {
    if (r.url().includes("/assets/fonts/")) fonts[new URL(r.url()).pathname] = r.status();
  });
  await open(page, "light");
  await expect
    .poll(() => page.evaluate(() => getComputedStyle(document.body).fontFamily))
    .toMatch(/^Manrope,/);
  await page.evaluate(() => document.fonts.ready);
  const loaded = await page.evaluate(() =>
    [...document.fonts]
      .filter((f) => f.family.replace(/"/g, "") === "Manrope" && f.status === "loaded")
      .map((f) => f.unicodeRange),
  );
  expect(loaded.some((r) => r.includes("U+0000-00FF") || r.includes("U+0-FF"))).toBe(true);
  expect(fonts["/assets/fonts/manrope-latin-wght-normal-a30ddcd3.woff2"]).toBe(200);
});

test("shows no outline on a text box clicked with the mouse, only an accent border", async ({
  page,
}) => {
  await open(page, "light");
  const input = page.locator("input").first();
  await input.click();
  await expect(input).toBeFocused();
  await expect(input).toHaveCSS("outline-style", "none");
  await expect(input).toHaveCSS("border-top-color", "rgb(5, 111, 113)");
});

test("shows a thin outline on a button reached with the keyboard", async ({ page }) => {
  await open(page, "light");
  const button = page.getByRole("button", { name: /sign in/i }).last();
  await button.focus();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab");
  await expect(button).toBeFocused();
  await expect(button).toHaveCSS("outline-style", "solid");
  await expect(button).toHaveCSS("outline-width", "1px");
});

test("shows an accent border on a text box reached with the keyboard", async ({ page }) => {
  await open(page, "dark");
  const input = page.locator("input").first();
  await input.focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Shift+Tab");
  await expect(input).toBeFocused();
  await expect(input).toHaveCSS("border-top-color", "rgb(127, 229, 202)");
});

for (const type of ["checkbox", "radio"] as const) {
  test(`shows a thin outline on a ${type} reached with the keyboard`, async ({ page }) => {
    await open(page, "light");
    await page.evaluate((t) => {
      const box = document.createElement("input");
      box.type = t;
      box.id = "theme-probe";
      box.setAttribute("aria-label", "probe");
      document.querySelector("main")?.prepend(box);
    }, type);
    const box = page.locator("#theme-probe");
    await box.focus();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Shift+Tab");
    await expect(box).toBeFocused();
    await expect(box).toHaveCSS("outline-style", "solid");
    await expect(box).toHaveCSS("outline-width", "1px");
  });
}
