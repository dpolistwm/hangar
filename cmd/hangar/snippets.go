package main

import (
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/web"
)

func uiSnippets(list []config.UISnippet) []web.Snippet {
	out := make([]web.Snippet, len(list))
	for i, s := range list {
		out[i] = web.Snippet{
			ID:       s.ID,
			Label:    s.Label,
			Language: s.Language,
			Position: s.Position,
			Match: web.SnippetMatch{
				RepoTypes:  s.Match.RepoTypes,
				BaseModels: s.Match.BaseModels,
				Tags:       s.Match.Tags,
			},
			Template: s.Template,
		}
	}
	return out
}
