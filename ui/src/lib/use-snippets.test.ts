import { afterEach, describe, expect, it } from "vitest";
import type { Snippet } from "./snippets";
import {
  matchesRepo,
  type OperatorSnippet,
  readOperatorSnippets,
  renderOperatorSnippet,
  withOperatorSnippets,
} from "./use-snippets";

const origin = "https://hangar.example.com";

const warpgrid: OperatorSnippet = {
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

const builtins: Snippet[] = [
  { id: "cli", label: "CLI", language: "shellscript", code: "hf download x" },
  { id: "transformers", label: "transformers", language: "python", code: "import os" },
];

function setMeta(content: string | null) {
  for (const m of document.querySelectorAll('meta[name="use-snippets"]')) m.remove();
  if (content === null) return;
  const m = document.createElement("meta");
  m.name = "use-snippets";
  m.content = content;
  document.head.append(m);
}

afterEach(() => setMeta(null));

describe("operator snippets", () => {
  it("reads nothing when the server sends no meta element", () => {
    setMeta(null);
    expect(readOperatorSnippets()).toEqual([]);
  });

  it("reads the server's list and drops malformed entries", () => {
    setMeta(JSON.stringify([warpgrid, { id: 3 }, { ...warpgrid, id: "x", language: "ruby" }]));
    expect(readOperatorSnippets()).toEqual([warpgrid]);
    setMeta("not json");
    expect(readOperatorSnippets()).toEqual([]);
    setMeta('{"id":"warpgrid"}');
    expect(readOperatorSnippets()).toEqual([]);
  });

  it("matches the repo itself, a card base model or a tag, case-insensitively", () => {
    expect(matchesRepo(warpgrid, { kind: "model", id: "thinkingmachines/inkling-2-mini" })).toBe(
      true,
    );
    expect(
      matchesRepo(warpgrid, {
        kind: "model",
        id: "cglab/kernelcraft-5",
        baseModels: ["ThinkingMachines/Inkling-2-Mini"],
      }),
    ).toBe(true);
    expect(
      matchesRepo(warpgrid, { kind: "model", id: "cglab/q3", tags: ["coding", "WarpGrid"] }),
    ).toBe(true);
    expect(
      matchesRepo(warpgrid, {
        kind: "model",
        id: "cglab/guardone-1",
        baseModels: ["unsloth/gemma-3-270m"],
        tags: ["onnx"],
      }),
    ).toBe(false);
    expect(matchesRepo(warpgrid, { kind: "dataset", id: "thinkingmachines/Inkling-2-Mini" })).toBe(
      false,
    );
  });

  it("matches every repo of its types when it names no base model or tag", () => {
    const all: OperatorSnippet = {
      ...warpgrid,
      match: { repo_types: ["model", "dataset"], base_models: [], tags: [] },
    };
    expect(matchesRepo(all, { kind: "model", id: "a/b" })).toBe(true);
    expect(matchesRepo(all, { kind: "dataset", id: "a/b" })).toBe(true);
  });

  it("fills the placeholders in for bash", () => {
    const s = renderOperatorSnippet(warpgrid, { origin, id: "cglab/Inkling-2-Mini-Q3" });
    expect(s?.id).toBe("operator:warpgrid");
    expect(s?.label).toBe("WarpGrid");
    expect(s?.language).toBe("shellscript");
    expect(s?.code).toBe(
      "# WarpGrid v0.4.0: https://github.com/cglab-public/warpgrid\nexport HF_ENDPOINT=https://hangar.example.com\nhf download cglab/Inkling-2-Mini-Q3 --local-dir ./Inkling-2-Mini-Q3\n./warpgrid --model ./Inkling-2-Mini-Q3 --port 8888 --max-chunk 4096",
    );
    const rev = renderOperatorSnippet(
      { ...warpgrid, template: 'x="{revision}" h={host}' },
      { origin, id: "a/b", revision: "feature/v1.2_rc-3" },
    );
    expect(rev?.code).toBe('x="feature/v1.2_rc-3" h=hangar.example.com');
  });

  it("gives no bash or python tab for a value a shell or Python would read", () => {
    for (const revision of [
      "$(id)",
      "it's",
      'a"b',
      "a\\b",
      "`id`",
      "a b",
      "{x}",
      "a;b",
      "~",
      "*",
    ]) {
      for (const language of ["bash", "python"] as const) {
        const s = renderOperatorSnippet(
          { ...warpgrid, language, template: 'rev = "{revision}"' },
          { origin, id: "a/b", revision },
        );
        expect(s, `${language} ${revision}`).toBeNull();
      }
    }
  });

  it("fills python values in and leaves text values as they are", () => {
    const py = renderOperatorSnippet(
      { ...warpgrid, language: "python", template: 'repo = "{id}"\nrev = f"{revision}"' },
      { origin, id: "a/b", revision: "v1.0" },
    );
    expect(py?.language).toBe("python");
    expect(py?.code).toBe('repo = "a/b"\nrev = f"v1.0"');
    const text = renderOperatorSnippet(
      { ...warpgrid, language: "text", template: "{origin} {name} [{revision}]" },
      { origin, id: "a/b", revision: "it's $(id)" },
    );
    expect(text?.language).toBe("text");
    expect(text?.code).toBe("https://hangar.example.com b [it's $(id)]");
  });

  it("keeps a bash heredoc that has only literal braces", () => {
    const s = renderOperatorSnippet(
      { ...warpgrid, template: "cat <<EOF\n{{x}}\nEOF" },
      { origin, id: "a/b" },
    );
    expect(s?.code).toBe("cat <<EOF\n{x}\nEOF");
  });

  it("gives no bash tab for a heredoc with placeholders, whatever the value", () => {
    const s = renderOperatorSnippet(
      { ...warpgrid, template: "cat <<EOF\n{revision}\nid\nEOF" },
      { origin, id: "a/b", revision: "EOF" },
    );
    expect(s).toBeNull();
    const split = renderOperatorSnippet(
      { ...warpgrid, template: "cat <\\\n<EOF\n{revision}\nid\nEOF" },
      { origin, id: "a/b", revision: "EOF" },
    );
    expect(split).toBeNull();
  });

  it("leaves out a tab whose value is unsafe and keeps the built-ins", () => {
    const repo = { kind: "model" as const, id: "thinkingmachines/Inkling-2-Mini" };
    const unsafe = withOperatorSnippets(
      builtins,
      [{ ...warpgrid, template: "hf download {id} --revision {revision}" }],
      repo,
      { origin, id: repo.id, revision: "$(id)" },
    );
    expect(unsafe).toEqual(builtins);
  });

  it("keeps doubled braces as literal braces and leaves other braces alone", () => {
    const home = ["$", "{HOME}"].join("");
    const s = renderOperatorSnippet(
      { ...warpgrid, language: "text", template: `{{id}} ${home} {id} {}` },
      { origin, id: "a/b" },
    );
    expect(s?.code).toBe(`{id} ${home} a/b {}`);
  });

  it("leaves shell parameter expansions alone, even one named like a placeholder", () => {
    const expansion = ["$", "{id}"].join("");
    const s = renderOperatorSnippet(
      { ...warpgrid, template: `echo ${expansion} {id}` },
      { origin, id: "a/b" },
    );
    expect(s?.code).toBe(`echo ${expansion} a/b`);
  });

  it("puts first entries before the built-ins and last entries after, in order", () => {
    const last: OperatorSnippet = {
      ...warpgrid,
      id: "notes",
      label: "Notes",
      position: "last",
      match: { repo_types: ["model"], base_models: [], tags: [] },
    };
    const second: OperatorSnippet = { ...warpgrid, id: "second", label: "Second" };
    const list = withOperatorSnippets(
      builtins,
      [warpgrid, last, second],
      { kind: "model", id: "thinkingmachines/Inkling-2-Mini" },
      { origin, id: "thinkingmachines/Inkling-2-Mini" },
    );
    expect(list.map((s) => s.id)).toEqual([
      "operator:warpgrid",
      "operator:second",
      "cli",
      "transformers",
      "operator:notes",
    ]);
  });

  it("leaves the built-ins unchanged when nothing matches or nothing is configured", () => {
    const repo = {
      kind: "model" as const,
      id: "cglab/guardone-1",
      baseModels: ["unsloth/gemma-3-270m"],
    };
    expect(withOperatorSnippets(builtins, [warpgrid], repo, { origin, id: repo.id })).toEqual(
      builtins,
    );
    expect(withOperatorSnippets(builtins, [], repo, { origin, id: repo.id })).toEqual(builtins);
  });
});
