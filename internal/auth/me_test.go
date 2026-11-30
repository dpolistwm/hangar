package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/auth"
	"github.com/hangar-hub/hangar/internal/auth/authtest"
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/db/dbtest"
	"github.com/hangar-hub/hangar/internal/model"
)

// TestMeSignInDetails covers what GET /me says about how the user signs
// in: linked providers with their last sign-in, and which Roles come from
// a provider's admin_groups and org_mappings.
func TestMeSignInDetails(t *testing.T) {
	ctx := context.Background()
	idp := newFakeIdP(t)
	d := dbtest.SQLite(t)
	sso := config.OIDCProvider{ID: "sso", Name: "Company SSO", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret",
		AutoCreateUsers: true, AdminGroups: []string{"admins"},
		OrgMappings: []config.OrgMapping{{Group: "ml-team", Org: "ml", Role: "write"}}}
	s, orgs := authtest.NewService(t, d, authtest.RealOptions{Config: func(c *config.Config) {
		c.OIDC.Providers = []config.OIDCProvider{sso}
	}})

	signIn := func(claims map[string]any) *auth.User {
		t.Helper()
		flow, err := s.OIDC.Start(ctx, "sso", "/", uuid.Nil)
		require.NoError(t, err)
		state, code := idp.approve(t, flow.AuthURL, claims)
		res, err := s.OIDC.Callback(ctx, auth.OIDCCallback{Provider: "sso", State: state, Code: code, Binding: flow.Binding})
		require.NoError(t, err)
		return res.User
	}

	root := mustUser(t, s, "root", true)
	ada := signIn(map[string]any{"sub": "ada-sub", "preferred_username": "ada", "email": "ada@example.com",
		"email_verified": true, "groups": []any{"admins", "ml-team"}})
	me, err := s.Me(ctx, ada.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.Nil(t, me.LastLoginAt, "no session started yet")
	_, err = s.StartSession(ctx, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "http://hangar.test/auth/oidc/sso/callback", nil), ada)
	require.NoError(t, err)
	_, err = orgs.CreateOrg(ctx, "by-hand", "", ada.Principal(model.AuthSession))
	require.NoError(t, err)

	me, err = s.Me(ctx, ada.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.NotNil(t, me.LastLoginAt, "the account's last sign-in")
	require.True(t, me.IsAdmin)
	require.Equal(t, "sso", me.AdminFromProvider, "admin because of the provider's admin_groups")
	require.Len(t, me.Identities, 1)
	id := me.Identities[0]
	require.Equal(t, "sso", id.Provider)
	require.NotEqual(t, uuid.Nil, id.ID)
	require.Equal(t, "Company SSO", id.ProviderName)
	require.Equal(t, "ada@example.com", id.Email)
	require.False(t, id.LinkedAt.IsZero())
	require.NotNil(t, id.LastLoginAt)
	require.Len(t, me.Orgs, 2)
	require.Equal(t, "by-hand", me.Orgs[0].Name)
	require.Equal(t, "manual", me.Orgs[0].Source)
	require.Empty(t, me.Orgs[0].SourceProvider)
	require.Equal(t, "ml", me.Orgs[1].Name)
	require.Equal(t, model.RoleWrite, me.Orgs[1].Role)
	require.Equal(t, "oidc", me.Orgs[1].Source)
	require.Equal(t, "sso", me.Orgs[1].SourceProvider)

	// Leaving the admin group takes the flag away at the next sign-in,
	// and Me says nothing about a provider any more.
	grace := signIn(map[string]any{"sub": "grace-sub", "preferred_username": "grace", "groups": []any{"ml-team"}})
	me, err = s.Me(ctx, grace.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.False(t, me.IsAdmin)
	require.Empty(t, me.AdminFromProvider)

	// An admin who demotes Ada by hand wins until her next sign-in: her
	// stored groups still match, but she is not an admin, so Me names no
	// provider.
	no := false
	_, err = s.Users.Update(ctx, ada.ID, auth.UserUpdate{IsAdmin: &no}, root.Principal(model.AuthSession))
	require.NoError(t, err)
	me, err = s.Me(ctx, ada.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.False(t, me.IsAdmin)
	require.Empty(t, me.AdminFromProvider, "only an admin is an admin because of a provider")
	yes := true
	_, err = s.Users.Update(ctx, ada.ID, auth.UserUpdate{IsAdmin: &yes}, root.Principal(model.AuthSession))
	require.NoError(t, err)
	me, err = s.Me(ctx, ada.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.Equal(t, "sso", me.AdminFromProvider,
		"promoted by hand, but her groups keep her an admin at each sign-in, which is what the field says")

	// An admin set by hand names no provider, and a user with no linked
	// provider gets an empty list, not null.
	me, err = s.Me(ctx, root.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.True(t, me.IsAdmin)
	require.Empty(t, me.AdminFromProvider)
	body, err := json.Marshal(me)
	require.NoError(t, err)
	require.Contains(t, string(body), `"identities":[]`)
	require.NotContains(t, string(body), "admin_from_provider")

	// A provider removed from the configuration keeps its identity, shown
	// by its ID, and no longer counts for admin_groups.
	s2, _ := authtest.NewService(t, d, authtest.RealOptions{})
	me, err = s2.Me(ctx, ada.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.Len(t, me.Identities, 1)
	require.Equal(t, "sso", me.Identities[0].ProviderName)
	require.Empty(t, me.AdminFromProvider)
}
