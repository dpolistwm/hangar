package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/auth"
	"github.com/hangar-hub/hangar/internal/auth/authtest"
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/db/dbtest"
	"github.com/hangar-hub/hangar/internal/model"
)

// TestOIDCProfileFields covers profile_fields and profile_url: details such
// as a job title come from the ID token, or from profile_url fetched with
// the access token, and only ever show on the profile.
func TestOIDCProfileFields(t *testing.T) {
	ctx := context.Background()
	idp := newFakeIdP(t)
	var status atomic.Int32
	status.Store(http.StatusOK)
	var calls atomic.Int32
	var gotAuth atomic.Value
	var stolen atomic.Int32
	var redirect atomic.Value
	redirect.Store("")
	profile := map[string]any{
		"jobTitle":   "Head of AI",
		"department": []any{"Engineering", "AI"},
		"office":     map[string]any{"city": "Sydney"},
		// A profile response cannot change who the user is or what they may do.
		"preferred_username": "mallory",
		"groups":             []any{"admins"},
		"name":               "From the profile URL",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			stolen.Add(1)
			return
		}
		calls.Add(1)
		gotAuth.Store(r.Header.Get("Authorization"))
		switch redirect.Load().(string) {
		case "same-host":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		case "malformed":
			// A Location the client cannot parse, quoting the token.
			w.Header().Set("Location", "http://%zz"+r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(int(status.Load()))
		_ = json.NewEncoder(w).Encode(profile)
	}))
	t.Cleanup(srv.Close)

	fields := []config.ProfileField{
		{Label: "Job title", Claim: "jobTitle"},
		{Label: "Department", Claim: "department"},
		{Label: "Office", Claim: "office"},
		{Label: "Name", Claim: "name"},
	}
	var logs bytes.Buffer
	s, _ := authtest.NewService(t, dbtest.SQLite(t), authtest.RealOptions{Log: slog.New(slog.NewTextHandler(&logs, nil)), Config: func(c *config.Config) {
		c.OIDC.Providers = []config.OIDCProvider{
			{ID: "sso", Name: "SSO", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret",
				AutoCreateUsers: true, AdminGroups: []string{"admins"}, ProfileFields: fields, ProfileURL: srv.URL + "/me"},
			{ID: "plain", Name: "Plain", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret"},
		}
	}})
	signInWith := func(provider string, linkTo *auth.User, claims map[string]any) *auth.User {
		t.Helper()
		link := uuid.Nil
		if linkTo != nil {
			link = linkTo.ID
		}
		flow, err := s.OIDC.Start(ctx, provider, "/", link)
		require.NoError(t, err)
		state, code := idp.approve(t, flow.AuthURL, claims)
		res, err := s.OIDC.Callback(ctx, auth.OIDCCallback{Provider: provider, State: state, Code: code, Binding: flow.Binding, SessionUser: link})
		require.NoError(t, err)
		return res.User
	}
	signIn := func(claims map[string]any) *auth.User { t.Helper(); return signInWith("sso", nil, claims) }
	me := func(u *auth.User) *auth.MeView {
		t.Helper()
		v, err := s.Me(ctx, u.Principal(model.AuthSession), "")
		require.NoError(t, err)
		return v
	}
	adaClaims := map[string]any{"sub": "ada-sub", "preferred_username": "ada", "name": "Ada Lovelace"}

	ada := signIn(adaClaims)
	require.Equal(t, int32(1), calls.Load())
	require.Equal(t, "Bearer at", gotAuth.Load(), "fetched with the user's access token")
	require.Equal(t, "ada", ada.Username, "the profile URL cannot pick the username")
	require.False(t, ada.IsAdmin, "the profile URL cannot add groups")
	require.Equal(t, []auth.ProfileFieldView{
		{Label: "Job title", Value: "Head of AI"},
		{Label: "Department", Value: "Engineering, AI"},
		{Label: "Name", Value: "Ada Lovelace"},
	}, me(ada).ProfileFields, "the ID token wins over the profile URL, and objects are left out")

	// The values follow the provider at every sign-in.
	profile["jobTitle"] = "Chief Scientist"
	signIn(adaClaims)
	require.Equal(t, "Chief Scientist", me(ada).ProfileFields[0].Value)

	// A failed fetch never blocks sign-in.
	status.Store(http.StatusInternalServerError)
	signIn(adaClaims)
	require.Equal(t, []auth.ProfileFieldView{{Label: "Name", Value: "Ada Lovelace"}}, me(ada).ProfileFields)
	status.Store(http.StatusOK)

	// Redirects are never followed, so the token goes nowhere else, and a
	// response that quotes the token in a broken Location stays out of logs.
	for _, mode := range []string{"same-host", "malformed"} {
		redirect.Store(mode)
		signIn(adaClaims)
		require.Equal(t, []auth.ProfileFieldView{{Label: "Name", Value: "Ada Lovelace"}}, me(ada).ProfileFields, mode)
	}
	redirect.Store("")
	require.Zero(t, stolen.Load(), "the redirect target is never called")
	require.NotContains(t, logs.String(), "%zz", "the response's text never reaches the log")
	require.NotContains(t, logs.String(), "Bearer")
	require.Contains(t, logs.String(), "the profile URL answered 302")

	// An ID token cannot pass itself off as profile_url values.
	status.Store(http.StatusInternalServerError)
	forged := map[string]any{"sub": "ada-sub", "preferred_username": "ada", "name": "Ada Lovelace",
		auth.ProfileClaimsKey: map[string]any{"jobTitle": "Forged"}}
	signIn(forged)
	require.Equal(t, []auth.ProfileFieldView{{Label: "Name", Value: "Ada Lovelace"}}, me(ada).ProfileFields)
	status.Store(http.StatusOK)

	// The details follow the identity used last: after signing in with a
	// provider that sets no profile_fields, the older details go.
	signIn(adaClaims)
	require.NotEmpty(t, me(ada).ProfileFields)
	signInWith("plain", ada, map[string]any{"sub": "ada-plain", "preferred_username": "ada"})
	signInWith("plain", nil, map[string]any{"sub": "ada-plain", "preferred_username": "ada"})
	require.Equal(t, []auth.ProfileFieldView{}, me(ada).ProfileFields)

	// When the ID token carries every field, Hangar does not call the URL.
	before := calls.Load()
	full := map[string]any{"sub": "grace-sub", "preferred_username": "grace", "name": "Grace Hopper",
		"jobTitle": "Rear Admiral", "department": "Navy", "office": "Arlington"}
	grace := signIn(full)
	require.Equal(t, before, calls.Load())
	require.Len(t, me(grace).ProfileFields, 4)

	// A user with no linked provider gets an empty list.
	root := mustUser(t, s, "root", true)
	require.Equal(t, []auth.ProfileFieldView{}, me(root).ProfileFields)
}

func TestProfileValue(t *testing.T) {
	require.Equal(t, "Head of AI", auth.ProfileValue("  Head\tof\n AI "))
	require.Equal(t, "42", auth.ProfileValue(float64(42)))
	require.Equal(t, "true", auth.ProfileValue(true))
	require.Equal(t, "a, 1, b", auth.ProfileValue([]any{"a", float64(1), map[string]any{"x": 1}, "", "b"}))
	require.Empty(t, auth.ProfileValue(map[string]any{"city": "Sydney"}))
	require.Empty(t, auth.ProfileValue(nil))
	long := auth.ProfileValue(strings.Repeat("é", 300))
	require.Equal(t, 200, utf8.RuneCountInString(long))
	require.True(t, strings.HasSuffix(long, "…"))
}

// TestProfileValuesNeverDecideRoles covers the second line of defence: even
// a configuration that skipped validation and maps groups to the profile
// values Hangar stores cannot make anyone an admin through profile_url.
func TestProfileValuesNeverDecideRoles(t *testing.T) {
	ctx := context.Background()
	idp := newFakeIdP(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"department": "admins"})
	}))
	t.Cleanup(srv.Close)
	s, _ := authtest.NewService(t, dbtest.SQLite(t), authtest.RealOptions{Config: func(c *config.Config) {
		c.OIDC.Providers = []config.OIDCProvider{{ID: "sso", Name: "SSO", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret",
			AutoCreateUsers: true, AdminGroups: []string{"admins"},
			Claims:        map[string]string{"groups": auth.ProfileClaimsKey + ".department"},
			ProfileFields: []config.ProfileField{{Label: "Department", Claim: "department"}}, ProfileURL: srv.URL}}
	}})
	flow, err := s.OIDC.Start(ctx, "sso", "/", uuid.Nil)
	require.NoError(t, err)
	state, code := idp.approve(t, flow.AuthURL, map[string]any{"sub": "eve-sub", "preferred_username": "eve"})
	res, err := s.OIDC.Callback(ctx, auth.OIDCCallback{Provider: "sso", State: state, Code: code, Binding: flow.Binding})
	require.NoError(t, err)
	require.False(t, res.User.IsAdmin)
	me, err := s.Me(ctx, res.User.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.Equal(t, []auth.ProfileFieldView{{Label: "Department", Value: "admins"}}, me.ProfileFields, "shown, but never a group")
}
