package web

import (
	"encoding/json"
	"html"
)

// SnippetsMeta is the name of the meta element that carries ui.snippets to
// the UI, as a JSON array.
const SnippetsMeta = "use-snippets"

// Snippet is an operator's own tab in the Use this model panel. The
// configuration validated it; the UI fills in and quotes its placeholders.
type Snippet struct {
	ID       string       `json:"id"`
	Label    string       `json:"label"`
	Language string       `json:"language"`
	Position string       `json:"position"`
	Match    SnippetMatch `json:"match"`
	Template string       `json:"template"`
}

// SnippetMatch selects the Repos that show a Snippet.
type SnippetMatch struct {
	RepoTypes  []string `json:"repo_types"`
	BaseModels []string `json:"base_models"`
	Tags       []string `json:"tags"`
}

func snippetsMeta(list []Snippet) string {
	if len(list) == 0 {
		return ""
	}
	out := make([]Snippet, len(list))
	for i, s := range list {
		if s.Position == "" {
			s.Position = "last"
		}
		if len(s.Match.RepoTypes) == 0 {
			s.Match.RepoTypes = []string{"model"}
		}
		s.Match.BaseModels = orEmpty(s.Match.BaseModels)
		s.Match.Tags = orEmpty(s.Match.Tags)
		out[i] = s
	}
	b, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return `<meta name="` + SnippetsMeta + `" content="` + html.EscapeString(string(b)) + `" />`
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
