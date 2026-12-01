import { hostOf, type Snippet, sh } from "./snippets";

/**
 * An operator's own tab for the **Use this model** panel (`ui.snippets`),
 * which the server validates and puts in a meta element.
 */
export type OperatorSnippet = {
  id: string;
  label: string;
  language: "bash" | "python" | "text";
  position: "first" | "last";
  match: { repo_types: ("model" | "dataset")[]; base_models: string[]; tags: string[] };
  template: string;
};

/** The Repo a panel is for, as far as matching needs it. */
export type SnippetRepo = {
  kind: "model" | "dataset";
  id: string;
  tags?: string[];
  /** Base models the Repo's model card names. */
  baseModels?: string[];
};

/** The values a template's placeholders take. */
export type SnippetValues = { origin: string; id: string; revision?: string };

const languages = new Set(["bash", "python", "text"]);

function isStringList(v: unknown): v is string[] {
  return Array.isArray(v) && v.every((x) => typeof x === "string");
}

function isOperatorSnippet(v: unknown): v is OperatorSnippet {
  if (!v || typeof v !== "object") return false;
  const s = v as Record<string, unknown>;
  const m = s.match as Record<string, unknown> | undefined;
  return (
    typeof s.id === "string" &&
    typeof s.label === "string" &&
    typeof s.language === "string" &&
    languages.has(s.language) &&
    (s.position === "first" || s.position === "last") &&
    typeof s.template === "string" &&
    !!m &&
    typeof m === "object" &&
    isStringList(m.repo_types) &&
    isStringList(m.base_models) &&
    isStringList(m.tags)
  );
}

/**
 * The operator's tabs from the page's `use-snippets` meta element. Pages
 * without it (the Vite dev server and tests) and malformed entries give
 * none, so the panel shows only the built-in tabs.
 */
export function readOperatorSnippets(doc: Document = document): OperatorSnippet[] {
  const meta = doc.querySelector<HTMLMetaElement>('meta[name="use-snippets"]');
  if (!meta) return [];
  try {
    const list: unknown = JSON.parse(meta.content);
    return Array.isArray(list) ? list.filter(isOperatorSnippet) : [];
  } catch {
    return [];
  }
}

/**
 * Whether a Repo shows a tab: it must be of one of the tab's Repo types,
 * and, when the tab names base models or tags, the Repo must be one of
 * those base models, name one in its model card, or carry one of the tags.
 */
export function matchesRepo(s: OperatorSnippet, repo: SnippetRepo): boolean {
  if (!s.match.repo_types.includes(repo.kind)) return false;
  const { base_models: bases, tags } = s.match;
  if (bases.length === 0 && tags.length === 0) return true;
  const wanted = new Set(bases.map((b) => b.toLowerCase()));
  const own = [repo.id, ...(repo.baseModels ?? [])].map((b) => b.toLowerCase());
  if (own.some((b) => wanted.has(b))) return true;
  const wantedTags = new Set(tags.map((t) => t.toLowerCase()));
  return (repo.tags ?? []).some((t) => wantedTags.has(t.toLowerCase()));
}

function quoteFor(language: OperatorSnippet["language"], value: string): string {
  if (language === "bash") return value === "" ? "" : sh(value);
  if (language === "python") return JSON.stringify(value).slice(1, -1);
  return value;
}

const shikiLanguage: Record<OperatorSnippet["language"], string> = {
  bash: "shellscript",
  python: "python",
  text: "text",
};

/**
 * The characters a value may hold in a bash or python tab. None of them can
 * end a quote, start an expansion or a command substitution, escape the next
 * character or open an f-string field, wherever a template puts the value.
 */
export const safeSnippetValue = /^[A-Za-z0-9._/@+=:,%-]*$/;

/**
 * Fills a tab's template in for a Repo, or returns null when a bash or
 * python tab would need a value with other characters than
 * `safeSnippetValue` allows, such as a branch named `$(id)`: the panel then
 * leaves the tab out. `{{` and `}}` are literal braces, and shell parameter
 * expansions such as `${HOME}` stay as they are.
 */
export function renderOperatorSnippet(s: OperatorSnippet, v: SnippetValues): Snippet | null {
  const values: Record<string, string> = {
    origin: v.origin,
    host: hostOf(v.origin),
    id: v.id,
    name: v.id.slice(v.id.lastIndexOf("/") + 1),
    revision: v.revision ?? "",
  };
  let unsafe = false;
  let filled = false;
  const code = s.template.replace(
    /\$\{[^}]*\}|\{\{|\}\}|\{([A-Za-z_][A-Za-z0-9_]*)\}/g,
    (match, name?: string) => {
      if (match.startsWith("$")) return match;
      if (match === "{{") return "{";
      if (match === "}}") return "}";
      const value = name === undefined ? undefined : values[name];
      if (value === undefined) return match;
      filled = true;
      if (s.language !== "text" && !safeSnippetValue.test(value)) unsafe = true;
      return quoteFor(s.language, value);
    },
  );
  if (
    unsafe ||
    (filled && s.language === "bash" && s.template.replaceAll("\\\n", "").includes("<<"))
  )
    return null;
  return { id: `operator:${s.id}`, label: s.label, language: shikiLanguage[s.language], code };
}

/**
 * The panel's tabs: the operator's matching `first` tabs, the built-in
 * tabs, then the matching `last` tabs, each group in configuration order.
 */
export function withOperatorSnippets(
  builtins: Snippet[],
  operators: OperatorSnippet[],
  repo: SnippetRepo,
  values: SnippetValues,
): Snippet[] {
  const matching = operators.filter((s) => matchesRepo(s, repo));
  if (matching.length === 0) return builtins;
  const render = (pos: OperatorSnippet["position"]) =>
    matching
      .filter((s) => s.position === pos)
      .map((s) => renderOperatorSnippet(s, values))
      .filter((s): s is Snippet => s !== null);
  return [...render("first"), ...builtins, ...render("last")];
}
