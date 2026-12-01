package config_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/config"
)

const warpgridSnippets = `[{"id":"warpgrid","label":"WarpGrid","language":"bash","position":"first",` +
	`"match":{"base_models":["thinkingmachines/Inkling-2-Mini"],"tags":["warpgrid"]},` +
	`"template":"# WarpGrid v0.4.0: https://github.com/cglab-public/warpgrid\nexport HF_ENDPOINT={origin}\nhf download {id} --local-dir ./{name}\n./warpgrid --model ./{name} --port 8888 --max-chunk 4096"}]`

func TestUISnippetsFromJSONEnv(t *testing.T) {
	cfg, err := config.Load(config.LoadOptions{Env: append(validEnv(), "HANGAR_UI_SNIPPETS="+warpgridSnippets)})
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	require.Len(t, cfg.UI.Snippets, 1)
	s := cfg.UI.Snippets[0]
	require.Equal(t, "warpgrid", s.ID)
	require.Equal(t, "WarpGrid", s.Label)
	require.Equal(t, "bash", s.Language)
	require.Equal(t, "first", s.Position)
	require.Equal(t, []string{"thinkingmachines/Inkling-2-Mini"}, s.Match.BaseModels)
	require.Equal(t, []string{"warpgrid"}, s.Match.Tags)
	require.Contains(t, s.Template, "hf download {id} --local-dir ./{name}\n")

	_, err = config.Load(config.LoadOptions{Env: append(validEnv(), "HANGAR_UI_SNIPPETS=not json")})
	require.ErrorContains(t, err, "JSON array")
}

func TestUISnippetsUnsetByDefault(t *testing.T) {
	cfg, err := config.Load(config.LoadOptions{Env: validEnv()})
	require.NoError(t, err)
	require.Empty(t, cfg.UI.Snippets)
	require.NoError(t, cfg.Validate())
}

func TestUISnippetsAcceptsEveryPlaceholderAndLiteralBraces(t *testing.T) {
	cfg, err := config.Load(config.LoadOptions{Env: validEnv()})
	require.NoError(t, err)
	cfg.UI.Snippets = []config.UISnippet{
		{ID: "all", Label: "All", Language: "text", Template: "{origin} {host} {id} {name} {revision} {{literal}} ${HOME} ${id} {}"},
		{ID: "sh", Label: "Shell", Language: "bash", Template: "# fetch {id}\nexport HF_ENDPOINT={origin}\necho \"${HOME}\" 'no placeholder here'\nhf download {id} --revision {revision} --local-dir \"$PWD\"/x\nrun $(basename {name})"},
		{ID: "heredoc", Label: "Heredoc", Language: "bash", Template: "cat <<EOF\nno placeholders here\nEOF"},
		{ID: "texthere", Label: "Text", Language: "text", Template: "cat <<EOF\n{revision}\nEOF"},
		{ID: "quoted", Label: "Quoted", Language: "bash", Template: `tool --revision "{revision}" 'x{id}' "$(printf "{name}")"`},
		{ID: "fstring", Label: "F", Language: "python", Template: `repo = f"{id}"; rev = '{revision}'`},
		{ID: "py", Label: "Python", Language: "python", Position: "last", Match: config.UISnippetMatch{RepoTypes: []string{"dataset", "model"}},
			Template: "import os\nos.environ[\"HF_ENDPOINT\"] = \"{origin}\"\nrepo = \"{id}\"\n"},
	}
	require.NoError(t, cfg.Validate())
}

func TestUISnippetsValidation(t *testing.T) {
	ok := config.UISnippet{ID: "ok", Label: "OK", Language: "bash", Template: "echo {id}"}
	cases := []struct {
		name  string
		edit  func(*config.UISnippet)
		extra []config.UISnippet
		want  string
	}{
		{"empty id", func(s *config.UISnippet) { s.ID = "" }, nil, "ui.snippets[0].id"},
		{"bad slug", func(s *config.UISnippet) { s.ID = "Warp Grid" }, nil, "ui.snippets[0].id"},
		{"long slug", func(s *config.UISnippet) { s.ID = strings.Repeat("a", 33) }, nil, "ui.snippets[0].id"},
		{"duplicate id", nil, []config.UISnippet{{ID: "ok", Label: "Again", Language: "bash", Template: "x"}}, "is used twice"},
		{"empty label", func(s *config.UISnippet) { s.Label = " " }, nil, "ui.snippets[0].label"},
		{"long label", func(s *config.UISnippet) { s.Label = strings.Repeat("é", 41) }, nil, "ui.snippets[0].label"},
		{"control in label", func(s *config.UISnippet) { s.Label = "Warp\tGrid" }, nil, "ui.snippets[0].label"},
		{"bad language", func(s *config.UISnippet) { s.Language = "ruby" }, nil, "ui.snippets[0].language"},
		{"bad position", func(s *config.UISnippet) { s.Position = "middle" }, nil, "ui.snippets[0].position"},
		{"bad repo type", func(s *config.UISnippet) { s.Match.RepoTypes = []string{"space"} }, nil, "ui.snippets[0].match.repo_types"},
		{"bad base model", func(s *config.UISnippet) { s.Match.BaseModels = []string{"no-slash"} }, nil, "ui.snippets[0].match.base_models"},
		{"bad tag", func(s *config.UISnippet) { s.Match.Tags = []string{"two words"} }, nil, "ui.snippets[0].match.tags"},
		{"empty template", func(s *config.UISnippet) { s.Template = "" }, nil, "ui.snippets[0].template"},
		{"long template", func(s *config.UISnippet) { s.Template = strings.Repeat("x", 4097) }, nil, "ui.snippets[0].template"},
		{"control in template", func(s *config.UISnippet) { s.Template = "echo\x07{id}" }, nil, "ui.snippets[0].template"},
		{"unknown placeholder", func(s *config.UISnippet) { s.Template = "echo {token}" }, nil, "unknown placeholder {token}"},
		{"bash heredoc with a placeholder", func(s *config.UISnippet) { s.Template = "cat <<EOF\n{revision}\nid\nEOF" }, nil, "heredoc"},
		{"bash heredoc split by a line continuation", func(s *config.UISnippet) { s.Template = "cat <\\\n<EOF\n{revision}\nid\nEOF" }, nil, "heredoc"},
		{"bash here-string with a placeholder", func(s *config.UISnippet) { s.Template = "cat <<< {id}" }, nil, "heredoc"},
		{"too many", nil, manySnippets(16), "at most 16"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := config.Load(config.LoadOptions{Env: validEnv()})
			require.NoError(t, err)
			s := ok
			if c.edit != nil {
				c.edit(&s)
			}
			cfg.UI.Snippets = append([]config.UISnippet{s}, c.extra...)
			require.ErrorContains(t, cfg.Validate(), c.want)
		})
	}
}

func manySnippets(n int) []config.UISnippet {
	out := make([]config.UISnippet, n)
	for i := range out {
		out[i] = config.UISnippet{ID: "s" + strings.Repeat("x", i+1), Label: "S", Language: "text", Template: "x"}
	}
	return out
}
