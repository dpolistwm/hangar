import { expect, type Page, test } from "@playwright/test";
import { settled, signIn } from "./helpers";

const warpgrid = {
  id: "warpgrid",
  label: "WarpGrid",
  language: "bash",
  position: "first",
  match: {
    repo_types: ["model"],
    base_models: ["thinkingmachines/Inkling-2-Mini"],
    tags: ["warpgrid"],
  },
  template:
    "# WarpGrid v0.4.0: https://github.com/cglab-public/warpgrid\nexport HF_ENDPOINT={origin}\nhf download {id} --local-dir ./{name}\n./warpgrid --model ./{name} --port 8888 --max-chunk 4096",
};

const ggufModel = "/TinyLlama/TinyLlama-1.1B-Chat-GGUF";

function attr(s: string): string {
  return s
    .replaceAll("&", "&amp;")
    .replaceAll('"', "&quot;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

async function withSnippets(page: Page, entries: unknown[]) {
  await page.route("**/*", async (route) => {
    if (route.request().resourceType() !== "document") {
      await route.fallback();
      return;
    }
    const res = await route.fetch();
    const html = await res.text();
    const meta = `<meta name="use-snippets" content="${attr(JSON.stringify(entries))}" />`;
    await route.fulfill({ response: res, body: html.replace("<head>", `<head>${meta}`) });
  });
}

async function openPanel(page: Page) {
  await signIn(page);
  await page.goto(ggufModel);
  await settled(page);
  await page.getByRole("button", { name: "Use this model" }).click();
  const panel = page.getByRole("dialog", { name: "Use this model" });
  await expect(panel).toBeVisible();
  return panel;
}

test("without ui.snippets the panel shows only the built-in tabs", async ({ page }) => {
  const panel = await openPanel(page);
  await expect(panel.getByRole("tab", { name: "WarpGrid" })).toHaveCount(0);
});

test("an entry for another base model does not show on this model", async ({ page }) => {
  await withSnippets(page, [warpgrid]);
  const panel = await openPanel(page);
  await expect(panel.getByRole("tab", { name: "WarpGrid" })).toHaveCount(0);
});

test("a matching base model puts the tab first, selected, with the filled-in command", async ({
  page,
}) => {
  await withSnippets(page, [
    {
      ...warpgrid,
      match: { ...warpgrid.match, base_models: ["tinyllama/tinyllama-1.1b-chat-v1.0"] },
    },
  ]);
  const panel = await openPanel(page);
  const tabs = panel.getByRole("tab");
  await expect(tabs.first()).toHaveText("WarpGrid");
  await expect(tabs.first()).toHaveAttribute("aria-selected", "true");
  const origin = new URL(page.url()).origin;
  const code = panel.getByRole("tabpanel");
  await expect(code).toContainText(`export HF_ENDPOINT=${origin}`);
  await expect(code).toContainText(
    "hf download TinyLlama/TinyLlama-1.1B-Chat-GGUF --local-dir ./TinyLlama-1.1B-Chat-GGUF",
  );
  await expect(code).toContainText(
    "./warpgrid --model ./TinyLlama-1.1B-Chat-GGUF --port 8888 --max-chunk 4096",
  );
});

test("a matching tag shows the tab, and a last entry follows the built-ins", async ({ page }) => {
  await withSnippets(page, [
    { ...warpgrid, match: { repo_types: ["model"], base_models: [], tags: ["gguf"] } },
    {
      id: "notes",
      label: "Notes",
      language: "text",
      position: "last",
      match: { repo_types: ["model"], base_models: [], tags: [] },
      template: "<b>{name}</b>",
    },
  ]);
  const panel = await openPanel(page);
  const tabs = panel.getByRole("tab");
  await expect(tabs.first()).toHaveText("WarpGrid");
  await expect(tabs.last()).toHaveText("Notes");
  await tabs.last().click();
  await expect(panel.getByRole("tabpanel")).toContainText("<b>TinyLlama-1.1B-Chat-GGUF</b>");
  await expect(panel.locator("b")).toHaveCount(0);
});
