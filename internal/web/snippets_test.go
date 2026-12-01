package web_test

import (
	"encoding/json"
	"html"
	"net/http"
	"regexp"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/web"
)

var snippetsMeta = regexp.MustCompile(`<meta name="use-snippets" content="([^"]*)" />`)

func snippetsFS() fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte("<!doctype html><html><head><title>Hangar</title></head><div id=root></div>")}}
}

func TestUnsetSnippetsLeaveThePageAsToday(t *testing.T) {
	plain := serve(web.Handler(web.Options{FS: snippetsFS()}), http.MethodGet, "/models").Body.String()
	empty := serve(web.Handler(web.Options{FS: snippetsFS(), Snippets: []web.Snippet{}}), http.MethodGet, "/models").Body.String()
	strip := func(s string) string { return nonceMeta.ReplaceAllString(s, "") }
	require.Equal(t, strip(plain), strip(empty))
	require.NotContains(t, plain, "use-snippets")
}

func TestSnippetsReachThePageAsEscapedJSONWithDefaults(t *testing.T) {
	h := web.Handler(web.Options{FS: snippetsFS(), Snippets: []web.Snippet{
		{ID: "warpgrid", Label: "WarpGrid", Language: "bash", Position: "first",
			Match:    web.SnippetMatch{BaseModels: []string{"thinkingmachines/Inkling-2-Mini"}, Tags: []string{"warpgrid"}},
			Template: "export HF_ENDPOINT={origin}\nhf download {id} --local-dir ./{name}"},
		{ID: "note", Label: `Say "hi" <b>`, Language: "text", Template: `</head><script>alert(1)</script> & "quotes"`},
	}})
	rec := serve(h, http.MethodGet, "/models/ns/name")
	require.Equal(t, 200, rec.Code)
	body := rec.Body.String()
	m := snippetsMeta.FindStringSubmatch(body)
	require.NotNil(t, m, "the page carries the snippets: %s", body)
	require.NotContains(t, m[1], "<")
	require.NotContains(t, m[1], ">")
	require.NotContains(t, body, "<script>alert(1)")
	require.Equal(t, 1, regexpCount(`</head>`, body), "a template cannot close the head")

	var got []map[string]any
	require.NoError(t, json.Unmarshal([]byte(html.UnescapeString(m[1])), &got))
	require.Len(t, got, 2)
	require.Equal(t, "warpgrid", got[0]["id"])
	require.Equal(t, "first", got[0]["position"])
	require.Equal(t, "export HF_ENDPOINT={origin}\nhf download {id} --local-dir ./{name}", got[0]["template"])
	match := got[0]["match"].(map[string]any)
	require.Equal(t, []any{"model"}, match["repo_types"], "repo_types defaults to model")
	require.Equal(t, []any{"thinkingmachines/Inkling-2-Mini"}, match["base_models"])
	require.Equal(t, []any{"warpgrid"}, match["tags"])
	require.Equal(t, "last", got[1]["position"], "position defaults to last")
	require.Equal(t, `</head><script>alert(1)</script> & "quotes"`, got[1]["template"])
	require.Equal(t, `Say "hi" <b>`, got[1]["label"])
	require.Equal(t, []any{}, got[1]["match"].(map[string]any)["tags"])

	nonce := nonceMeta.FindStringSubmatch(body)[1]
	require.Contains(t, rec.Header().Get("Content-Security-Policy"), "script-src 'self';")
	require.Contains(t, rec.Header().Get("Content-Security-Policy"), "style-src 'self' 'nonce-"+nonce+"';")
}

func regexpCount(pattern, s string) int {
	return len(regexp.MustCompile(regexp.QuoteMeta(pattern)).FindAllStringIndex(s, -1))
}
