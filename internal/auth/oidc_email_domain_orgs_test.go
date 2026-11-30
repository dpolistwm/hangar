package auth_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/auth"
	"github.com/hangar-hub/hangar/internal/auth/authtest"
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/db/dbtest"
	"github.com/hangar-hub/hangar/internal/model"
	"github.com/hangar-hub/hangar/internal/org"
)

type domainOrgsEnv struct {
	t    *testing.T
	ctx  context.Context
	idp  *fakeIdP
	s    *auth.Service
	orgs *org.DBService
}

func newDomainOrgsEnv(t *testing.T, edit func(p *config.OIDCProvider)) *domainOrgsEnv {
	t.Helper()
	idp := newFakeIdP(t)
	d := dbtest.SQLite(t)
	p := config.OIDCProvider{ID: "entra", Name: "Microsoft", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret",
		AutoCreateUsers: true,
		EmailDomainOrgs: config.EmailDomainOrgs{Role: "read", Domains: []string{"cglab.com", "cglab.com.br", "carsales.au", "webmotors.com.br"}}}
	if edit != nil {
		edit(&p)
	}
	s, orgs := authtest.NewService(t, d, authtest.RealOptions{Config: func(c *config.Config) {
		c.OIDC.Providers = []config.OIDCProvider{p}
	}})
	return &domainOrgsEnv{t: t, ctx: context.Background(), idp: idp, s: s, orgs: orgs}
}

func (e *domainOrgsEnv) signIn(claims map[string]any) *auth.User {
	e.t.Helper()
	flow, err := e.s.OIDC.Start(e.ctx, "entra", "/", uuid.Nil)
	require.NoError(e.t, err)
	state, code := e.idp.approve(e.t, flow.AuthURL, claims)
	res, err := e.s.OIDC.Callback(e.ctx, auth.OIDCCallback{Provider: "entra", State: state, Code: code, Binding: flow.Binding})
	require.NoError(e.t, err)
	return res.User
}

func (e *domainOrgsEnv) orgsOf(u *auth.User) map[string]auth.OrgMembershipView {
	e.t.Helper()
	me, err := e.s.Me(e.ctx, u.Principal(model.AuthSession), "")
	require.NoError(e.t, err)
	out := map[string]auth.OrgMembershipView{}
	for _, o := range me.Orgs {
		out[o.Name] = o
	}
	return out
}

func claimsFor(sub, email string, verified any, extra map[string]any) map[string]any {
	c := map[string]any{"sub": sub, "preferred_username": sub, "email": email}
	if verified != nil {
		c["email_verified"] = verified
	}
	for k, v := range extra {
		c[k] = v
	}
	return c
}

// TestEmailDomainOrgs covers email_domain_orgs: a verified email on an
// allow-listed domain makes the user a Member of the Organisation named by
// the domain's first label, at every sign-in, beside org_mappings and
// without touching Memberships an admin granted.
func TestEmailDomainOrgs(t *testing.T) {
	t.Run("a verified email on a listed domain joins its Organisation, created if missing", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		ada := e.signIn(claimsFor("ada", "ada@carsales.au", true, nil))
		got := e.orgsOf(ada)
		require.Len(t, got, 1)
		require.Equal(t, model.RoleRead, got["carsales"].Role)
		require.Equal(t, "oidc", got["carsales"].Source)
		require.Equal(t, "entra", got["carsales"].SourceProvider)
	})

	t.Run("the name is the label before the first dot, so two domains can share one Organisation", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		bob := e.signIn(claimsFor("bob", "bob@cglab.com.br", true, nil))
		wm := e.signIn(claimsFor("wm", "wm@webmotors.com.br", true, nil))
		require.Contains(t, e.orgsOf(ada), "cglab")
		require.Contains(t, e.orgsOf(bob), "cglab")
		require.Contains(t, e.orgsOf(wm), "webmotors")
	})

	t.Run("the domain is compared without regard to case", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		ada := e.signIn(claimsFor("ada", "Ada@CGLab.COM", true, nil))
		require.Contains(t, e.orgsOf(ada), "cglab")
	})

	t.Run("an unverified email gives no Organisation", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		for i, v := range []any{nil, false, "false"} {
			u := e.signIn(claimsFor("u"+string(rune('a'+i)), "u@cglab.com", v, nil))
			require.Empty(t, e.orgsOf(u), "email_verified %v", v)
		}
	})

	t.Run("a domain that is not on the list, or only ends like one, gives no Organisation", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		for i, email := range []string{"x@example.com", "x@evilcglab.com", "x@cglab.com.evil.io", "x@sub.cglab.com", "not-an-email"} {
			u := e.signIn(claimsFor("x"+string(rune('a'+i)), email, true, nil))
			require.Empty(t, e.orgsOf(u), email)
		}
	})

	t.Run("a user whose domain no longer matches leaves the Organisation at the next sign-in", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		ada := e.signIn(claimsFor("ada", "ada@carsales.au", true, nil))
		require.Contains(t, e.orgsOf(ada), "carsales")
		ada = e.signIn(claimsFor("ada", "ada@example.com", true, nil))
		require.Empty(t, e.orgsOf(ada))
		ada = e.signIn(claimsFor("ada", "ada@webmotors.com.br", true, nil))
		require.Equal(t, []string{"webmotors"}, keysOf(e.orgsOf(ada)))
	})

	t.Run("a Membership granted by hand is never changed or removed", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		root := mustUser(t, e.s, "root", true)
		_, err := e.orgs.CreateOrg(e.ctx, "cglab", "", root.Principal(model.AuthSession))
		require.NoError(t, err)
		ada := e.signIn(claimsFor("ada", "ada@example.com", true, nil))
		require.NoError(t, e.orgs.SetMember(e.ctx, "cglab", ada.ID, model.RoleWrite, org.SourceManual, root.Principal(model.AuthSession)))
		ada = e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		require.Equal(t, model.RoleWrite, e.orgsOf(ada)["cglab"].Role)
		require.Equal(t, "manual", e.orgsOf(ada)["cglab"].Source)
		ada = e.signIn(claimsFor("ada", "ada@example.com", true, nil))
		require.Equal(t, "manual", e.orgsOf(ada)["cglab"].Source, "still a Member after leaving the domain")
	})

	t.Run("with org_mappings the highest Role wins, and each rule keeps its own Organisations", func(t *testing.T) {
		e := newDomainOrgsEnv(t, func(p *config.OIDCProvider) {
			p.OrgMappings = []config.OrgMapping{{Group: "ai-team", Org: "cglab", Role: "write"}, {Group: "ml", Org: "ml", Role: "read"}}
		})
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, map[string]any{"groups": []any{"ai-team", "ml"}}))
		got := e.orgsOf(ada)
		require.Equal(t, model.RoleWrite, got["cglab"].Role)
		require.Equal(t, model.RoleRead, got["ml"].Role)
		ada = e.signIn(claimsFor("ada", "ada@cglab.com", true, map[string]any{"groups": []any{}}))
		got = e.orgsOf(ada)
		require.Equal(t, model.RoleRead, got["cglab"].Role, "the domain still gives read after leaving the group")
		require.NotContains(t, got, "ml")
	})

	t.Run("a provider that has never sent a groups claim still gives the domain, and removes nothing", func(t *testing.T) {
		e := newDomainOrgsEnv(t, func(p *config.OIDCProvider) {
			p.OrgMappings = []config.OrgMapping{{Group: "ml", Org: "ml", Role: "write"}}
		})
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		require.Equal(t, []string{"cglab"}, keysOf(e.orgsOf(ada)), "no groups claim, yet the domain counts")
		ada = e.signIn(claimsFor("ada", "ada@example.com", true, nil))
		require.Equal(t, []string{"cglab"}, keysOf(e.orgsOf(ada)), "without a groups claim nothing is removed")
		ada = e.signIn(claimsFor("ada", "ada@example.com", true, map[string]any{"groups": []any{"ml"}}))
		require.Equal(t, []string{"ml"}, keysOf(e.orgsOf(ada)), "a token with groups settles both rules")
	})

	t.Run("once groups were sent, a token without them means no groups", func(t *testing.T) {
		e := newDomainOrgsEnv(t, func(p *config.OIDCProvider) {
			p.OrgMappings = []config.OrgMapping{{Group: "ml", Org: "ml", Role: "write"}}
		})
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, map[string]any{"groups": []any{"ml"}}))
		require.Contains(t, e.orgsOf(ada), "ml")
		ada = e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		got := e.orgsOf(ada)
		require.NotContains(t, got, "ml")
		require.Contains(t, got, "cglab")
	})

	t.Run("the groups claim stays known across several sign-ins without it", func(t *testing.T) {
		e := newDomainOrgsEnv(t, func(p *config.OIDCProvider) {
			p.OrgMappings = []config.OrgMapping{{Group: "ml", Org: "ml", Role: "write"}}
		})
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, map[string]any{"groups": []any{"ml"}}))
		require.Contains(t, e.orgsOf(ada), "ml")
		ada = e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		require.Equal(t, []string{"cglab"}, keysOf(e.orgsOf(ada)))
		ada = e.signIn(claimsFor("ada", "ada@cglab.com", false, nil))
		require.Empty(t, e.orgsOf(ada), "an email that is no longer verified loses the domain's Organisation")
	})

	t.Run("without org_mappings the domain rule needs no groups claim", func(t *testing.T) {
		e := newDomainOrgsEnv(t, nil)
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		require.Contains(t, e.orgsOf(ada), "cglab")
	})

	t.Run("claims.email_verified names the claim that verifies the email, such as Entra's xms_edov", func(t *testing.T) {
		e := newDomainOrgsEnv(t, func(p *config.OIDCProvider) {
			p.Claims = map[string]string{"email_verified": "xms_edov"}
		})
		member := e.signIn(claimsFor("member", "m@cglab.com", nil, map[string]any{"xms_edov": true, "acct": float64(0)}))
		require.Contains(t, e.orgsOf(member), "cglab")
		unverified := e.signIn(claimsFor("guest1", "g@carsales.au", nil, map[string]any{"xms_edov": false, "acct": float64(1)}))
		require.Empty(t, e.orgsOf(unverified), "a guest whose domain is not verified")
		verifiedGuest := e.signIn(claimsFor("guest2", "g2@carsales.au", nil, map[string]any{"xms_edov": true, "acct": float64(1)}))
		require.Contains(t, e.orgsOf(verifiedGuest), "carsales", "a guest counts only through the verification claim")
		ignored := e.signIn(claimsFor("guest3", "g3@carsales.au", true, nil))
		require.Empty(t, e.orgsOf(ignored), "with claims.email_verified set, email_verified itself is not read")
	})

	t.Run("a provider without email_domain_orgs gives no Organisation from the domain", func(t *testing.T) {
		e := newDomainOrgsEnv(t, func(p *config.OIDCProvider) { p.EmailDomainOrgs = config.EmailDomainOrgs{} })
		ada := e.signIn(claimsFor("ada", "ada@cglab.com", true, nil))
		require.Empty(t, e.orgsOf(ada))
	})
}

func keysOf(m map[string]auth.OrgMembershipView) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
