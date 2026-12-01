---
description: "Add your own tabs to the Use this model panel with ui.snippets, such as the command that runs a model in your serving engine."
---

# Your own Use this model tabs

The **Use this model** panel on a Repo page has a tab for each client Hangar knows, such as `transformers`, `hf` and `git`. Set `ui.snippets` to add your own tabs, for example the command that runs a model in the serving engine your teams use.

```yaml
ui:
  snippets:
    - id: warpgrid
      label: WarpGrid
      language: bash
      position: first
      match:
        base_models: [thinkingmachines/Inkling-2-Mini]
        tags: [warpgrid]
      template: |
        # WarpGrid v0.4.0: https://github.com/cglab-public/warpgrid
        export HF_ENDPOINT={origin}
        hf download {id} --local-dir ./{name}
        ./warpgrid --model ./{name} --port 8888 --max-chunk 4096
```

As an environment variable, `HANGAR_UI_SNIPPETS` takes the same list as a JSON array:

```sh
HANGAR_UI_SNIPPETS='[{"id":"warpgrid","label":"WarpGrid","language":"bash","position":"first","match":{"base_models":["thinkingmachines/Inkling-2-Mini"],"tags":["warpgrid"]},"template":"# WarpGrid v0.4.0: https://github.com/cglab-public/warpgrid\nexport HF_ENDPOINT={origin}\nhf download {id} --local-dir ./{name}\n./warpgrid --model ./{name} --port 8888 --max-chunk 4096"}]'
```

With this setting, the page of `thinkingmachines/Inkling-2-Mini`, of any model whose card names it as `base_model`, and of any model tagged `warpgrid` opens the panel on a **WarpGrid** tab. Every other Repo keeps the built-in tabs only.

## Each entry

| Key | Does |
|---|---|
| `id` | A short name for the tab: lower-case letters, digits and hyphens, at most 32. Each entry needs its own. |
| `label` | The tab's label, at most 40 characters. |
| `language` | How the snippet is highlighted, and how values are quoted: `bash`, `python` or `text`. |
| `position` | `first` puts the tab before the built-in tabs, so the panel opens on it. `last`, the default, puts it after them. Tabs with the same position keep the order of the list. |
| `match` | Which Repos show the tab. See below. |
| `template` | The snippet, at most 4 KiB, with the placeholders below. |

`ui.snippets` holds at most 16 entries. Hangar refuses to start when an entry breaks one of these rules, and names the entry and the key.

## Which Repos show a tab

- `match.repo_types` is `model`, `dataset` or both. Without it, the tab shows on models only.
- `match.base_models` lists Repo ids. A Repo matches when it is one of them, or when its model card names one as `base_model`.
- `match.tags` lists tags. A Repo matches when it has any of them.

A Repo of the right type shows the tab when it matches **any** of `base_models` or `tags`. With neither, every Repo of the right type shows it. Matching ignores case.

## Placeholders

| Placeholder | Becomes |
|---|---|
| `{origin}` | The Instance URL, such as `https://hangar.example.com` |
| `{host}` | Its host, such as `hangar.example.com` |
| `{id}` | The Repo's `namespace/name` |
| `{name}` | The Repo's name, the part after the slash |
| `{revision}` | The branch, tag or Commit on screen, or nothing on the default branch |

A branch name can hold characters a shell or Python would read, such as `$(id)`. So that pasting a snippet can never run more than its template says:

- In `bash` and `python` tabs, Hangar fills a placeholder in only when its value has nothing but letters, digits and `. _ / @ + = : , % -`. These characters cannot end a quote, start an expansion or a command, escape the next character or open an f-string field. When a value has any other character, the panel leaves the tab out. In practice this only happens for `{revision}`, on a branch or tag with such a name: the Repo id and its name never have them, and neither does the Instance URL, unless it is an IPv6 address in brackets.
- A `bash` template with placeholders cannot use a heredoc or here-string (`<<`): a value on a line of its own could end the heredoc early, so Hangar refuses to start with such a template.
- In `text` tabs, values go in as they are.

Write `{{` and `}}` for a literal brace. Any other word in braces, such as `{token}`, makes Hangar refuse to start, so a typo cannot reach users. A shell parameter expansion such as `${HOME}` stays as it is, even `${id}`, and so do braces around anything else, such as `{}`.

The panel shows a template as plain text with a copy button, never as HTML.
