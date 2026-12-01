package config

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// UISnippet is an operator's own tab in the web UI's Use this model panel,
// such as the command that runs a model in the Instance's serving engine.
type UISnippet struct {
	ID       string         `koanf:"id" desc:"A short name for the tab: lower-case letters, digits and hyphens, at most 32."`
	Label    string         `koanf:"label" desc:"The tab's label, at most 40 characters."`
	Language string         `koanf:"language" desc:"How the snippet is highlighted: bash, python or text."`
	Position string         `koanf:"position" desc:"Where the tab goes: first, before the built-in tabs, or last, after them (the default)."`
	Match    UISnippetMatch `koanf:"match" desc:"Which Repos show the tab. Empty shows it on every model."`
	Template string         `koanf:"template" desc:"The snippet, at most 4 KiB. {origin}, {host}, {id}, {name} and {revision} become the Instance URL, its host, the Repo's namespace/name, its name and the Revision on screen (empty on the default branch), filled in for bash and python only when it holds letters, digits and ._/@+=:,%- (the tab is left out otherwise). {{ and }} are literal braces, and ${...} stays as it is."`
}

// UISnippetMatch selects the Repos that show a UISnippet. A Repo of one of
// RepoTypes matches when BaseModels and Tags are both empty, or when any one
// of them matches.
type UISnippetMatch struct {
	RepoTypes  []string `koanf:"repo_types" desc:"model, dataset or both. Empty means model."`
	BaseModels []string `koanf:"base_models" desc:"Repo ids, such as thinkingmachines/Inkling-2-Mini. A Repo matches when it is one of them, or its model card names one as base_model. Case-insensitive."`
	Tags       []string `koanf:"tags" desc:"A Repo matches when it has any of these tags. Case-insensitive."`
}

// MaxUISnippets is the most entries ui.snippets takes.
const MaxUISnippets = 16

// UISnippetTemplateMax is the largest template, in bytes.
const UISnippetTemplateMax = 4096

// UISnippetPlaceholders are the names a template may use in braces.
var UISnippetPlaceholders = []string{"origin", "host", "id", "name", "revision"}

var (
	snippetID          = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	snippetRepoID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	snippetPlaceholder = regexp.MustCompile(`\$\{[^}]*\}|\{\{|\}\}|\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

func validateUISnippets(e *Errors, list []UISnippet) {
	if len(list) > MaxUISnippets {
		e.addf("ui.snippets: at most %d entries, got %d", MaxUISnippets, len(list))
	}
	seen := map[string]bool{}
	for i, s := range list {
		key := func(field string) string { return "ui.snippets[" + strconv.Itoa(i) + "]." + field }
		if !snippetID.MatchString(s.ID) {
			e.addf("%s: %q must be lower-case letters, digits and hyphens, at most 32, starting with a letter or digit", key("id"), s.ID)
		} else if seen[s.ID] {
			e.addf("%s: %q is used twice", key("id"), s.ID)
		}
		seen[s.ID] = true
		label := strings.TrimSpace(s.Label)
		switch {
		case label == "":
			e.addf("%s is required", key("label"))
		case utf8.RuneCountInString(s.Label) > 40:
			e.addf("%s: at most 40 characters", key("label"))
		case hasControl(s.Label, false):
			e.addf("%s: must not hold control characters", key("label"))
		}
		oneOf(e, key("language"), s.Language, "bash", "python", "text")
		if s.Position != "" {
			oneOf(e, key("position"), s.Position, "first", "last")
		}
		for _, t := range s.Match.RepoTypes {
			if t != "model" && t != "dataset" {
				e.addf("%s: %q must be model or dataset", key("match.repo_types"), t)
			}
		}
		for _, id := range s.Match.BaseModels {
			if !snippetRepoID.MatchString(id) {
				e.addf("%s: %q must be a Repo id, namespace/name", key("match.base_models"), id)
			}
		}
		for _, t := range s.Match.Tags {
			if t == "" || len(t) > 128 || strings.IndexFunc(t, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
				e.addf("%s: %q must be a tag of 1 to 128 characters without spaces", key("match.tags"), t)
			}
		}
		switch {
		case strings.TrimSpace(s.Template) == "":
			e.addf("%s is required", key("template"))
		case len(s.Template) > UISnippetTemplateMax:
			e.addf("%s: at most %d bytes", key("template"), UISnippetTemplateMax)
		case !utf8.ValidString(s.Template) || hasControl(s.Template, true):
			e.addf("%s: must be UTF-8 without control characters other than newlines", key("template"))
		default:
			placeholders := 0
			for _, m := range snippetPlaceholder.FindAllStringSubmatch(s.Template, -1) {
				if m[1] == "" {
					continue
				}
				placeholders++
				if !isPlaceholder(m[1]) {
					e.addf("%s: unknown placeholder {%s}; use %s, or {{ and }} for literal braces", key("template"), m[1], placeholderList())
				}
			}
			if s.Language == "bash" && placeholders > 0 && strings.Contains(strings.ReplaceAll(s.Template, "\\\n", ""), "<<") {
				e.addf("%s: a bash template with placeholders cannot use a heredoc or here-string (<<), where a value could end it", key("template"))
			}
		}
	}
}

func hasControl(s string, newlines bool) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && (!newlines || r != '\n')
	}) >= 0
}

func isPlaceholder(name string) bool {
	for _, p := range UISnippetPlaceholders {
		if p == name {
			return true
		}
	}
	return false
}

func placeholderList() string {
	out := make([]string, len(UISnippetPlaceholders))
	for i, p := range UISnippetPlaceholders {
		out[i] = "{" + p + "}"
	}
	return strings.Join(out, ", ")
}
