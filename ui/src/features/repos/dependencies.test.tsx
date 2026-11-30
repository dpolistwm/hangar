import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Dependency } from "@/api/types";
import { DependenciesSection, groupDependencies } from "./dependencies";

function dep(repo: string, kind: Dependency["kind"], required = false): Dependency {
  return { repo, type: kind === "dataset" ? "dataset" : "model", kind, required, arsenal: "none" };
}

const code = dep("acme/remote-code", "code", true);
const adapter = dep("acme/base-for-lora", "adapter_base");
const cardBase = dep("thinkingmachines/Inkling-2-Mini", "card_base_model");
const configBase = dep("acme/config-base", "base_model");

describe("groupDependencies", () => {
  it("puts required code and adapter bases under Needs, and base models under Based on", () => {
    const g = groupDependencies([code, adapter, cardBase, configBase], []);
    expect(g.needs.map((d) => d.repo)).toEqual(["acme/remote-code", "acme/base-for-lora"]);
    expect(g.basedOn.map((d) => d.repo)).toEqual([
      "thinkingmachines/Inkling-2-Mini",
      "acme/config-base",
    ]);
  });

  it("splits the reverse links the same way", () => {
    const g = groupDependencies([], [code, adapter, cardBase, configBase]);
    expect(g.neededBy.map((d) => d.repo)).toEqual(["acme/remote-code", "acme/base-for-lora"]);
    expect(g.basedOnThis.map((d) => d.repo)).toEqual([
      "thinkingmachines/Inkling-2-Mini",
      "acme/config-base",
    ]);
  });

  it("keeps a required base model under Needs", () => {
    const required = dep("acme/required-base", "base_model", true);
    expect(groupDependencies([required], []).needs).toEqual([required]);
  });

  it("leaves datasets out, because they have their own sections", () => {
    const g = groupDependencies([dep("acme/corpus", "dataset")], [dep("acme/corpus", "dataset")]);
    expect([...g.needs, ...g.basedOn, ...g.neededBy, ...g.basedOnThis]).toEqual([]);
  });
});

function renderSection(needs: Dependency[], neededBy: Dependency[], isDataset = false) {
  vi.stubGlobal("fetch", async () => Response.json({ items: [] }));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <DependenciesSection needs={needs} neededBy={neededBy} isDataset={isDataset} />
    </QueryClientProvider>,
  );
}

describe("DependenciesSection", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows a model card's base model under Based on, with no Needs heading", () => {
    renderSection([cardBase], []);
    expect(screen.queryByRole("heading", { name: "Needs" })).toBeNull();
    expect(screen.getByRole("heading", { name: "Based on" })).toBeTruthy();
    expect(screen.getByText("thinkingmachines/Inkling-2-Mini")).toBeTruthy();
    expect(screen.getByText("Base model")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Pull into arsenal" })).toBeTruthy();
  });

  it("shows Needs only for what the repo cannot load without", () => {
    renderSection([code, adapter, cardBase], []);
    const needs = screen.getByRole("heading", { name: "Needs" }).nextElementSibling;
    expect(needs?.textContent).toContain("acme/remote-code");
    expect(needs?.textContent).toContain("acme/base-for-lora");
    expect(needs?.textContent).not.toContain("Inkling-2-Mini");
    expect(screen.getByText("Required")).toBeTruthy();
  });

  it("names the reverse links Needed by and Models based on this", () => {
    renderSection([], [adapter, cardBase]);
    expect(
      screen.getByRole("heading", { name: "Needed by" }).nextElementSibling?.textContent,
    ).toContain("acme/base-for-lora");
    expect(
      screen.getByRole("heading", { name: "Models based on this" }).nextElementSibling?.textContent,
    ).toContain("thinkingmachines/Inkling-2-Mini");
  });

  it("renders nothing when there is nothing to list", () => {
    const { container } = renderSection([], []);
    expect(container.textContent).toBe("");
  });

  it("shows no reverse links on a dataset, which has its own Used by section", () => {
    const { container } = renderSection([], [cardBase], true);
    expect(container.textContent).toBe("");
  });
});
