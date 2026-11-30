package auth

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hangar-hub/hangar/internal/avatar"
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/db"
	"github.com/hangar-hub/hangar/internal/model"
)

// OrgMembershipView is one Organisation in MeView.
type OrgMembershipView struct {
	Name        string     `json:"name"`
	DisplayName string     `json:"display_name,omitempty"`
	Role        model.Role `json:"role"`
	// Source is "manual", or "oidc" when a provider's org_mappings or
	// email_domain_orgs gave the Role; SourceProvider then names the
	// provider.
	Source         string `json:"source,omitempty"`
	SourceProvider string `json:"source_provider,omitempty"`
}

// ProfileFieldView is one detail from the identity provider, such as a job
// title.
type ProfileFieldView struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// IdentityView is one OIDC provider linked to the signed-in user.
type IdentityView struct {
	ID           uuid.UUID  `json:"id"`
	Provider     string     `json:"provider"`
	ProviderName string     `json:"provider_name"`
	Email        string     `json:"email,omitempty"`
	LinkedAt     time.Time  `json:"linked_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

// MeView is the signed-in user, in the shape of the native API's Me
// schema. The /auth handlers and GET /me both return it.
type MeView struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email,omitempty"`
	AvatarURL   string    `json:"avatar_url,omitempty"`
	// AvatarSource is "upload" for a picture the user chose and "oidc"
	// for one imported from a provider at sign-in.
	AvatarSource string              `json:"avatar_source,omitempty"`
	IsAdmin      bool                `json:"is_admin"`
	PendingEmail string              `json:"pending_email,omitempty"`
	HasPassword  bool                `json:"has_password"`
	Orgs         []OrgMembershipView `json:"orgs"`
	LastLoginAt  *time.Time          `json:"last_login_at,omitempty"`
	Identities   []IdentityView      `json:"identities"`
	// AdminFromProvider names the OIDC provider whose admin_groups keep the
	// user an Instance admin at each sign-in, judged from the groups of
	// their last sign-in with it. An admin can still change the flag by
	// hand; the next sign-in with the provider sets it again.
	AdminFromProvider string `json:"admin_from_provider,omitempty"`
	// ProfileFields are the provider's profile_fields, read from the
	// identity the user signed in with most recently.
	ProfileFields []ProfileFieldView `json:"profile_fields"`
	CSRFToken     string             `json:"csrf_token,omitempty"`
}

// Me builds the MeView for a signed-in Principal. csrf is the session's
// CSRF token, or "" for Token requests.
func (s *Service) Me(ctx context.Context, p model.Principal, csrf string) (*MeView, error) {
	if !p.IsUser() {
		return nil, fmt.Errorf("%w: not signed in", ErrInvalidCredentials)
	}
	u, err := s.Users.Get(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	ms, err := s.orgs.MembershipsOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	ns, err := s.orgs.GetByID(ctx, u.NamespaceID)
	if err != nil {
		return nil, err
	}
	out := &MeView{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Email: u.Email, IsAdmin: u.IsAdmin, HasPassword: u.HasPassword, PendingEmail: u.PendingEmail,
		Orgs: make([]OrgMembershipView, 0, len(ms)), CSRFToken: csrf, LastLoginAt: u.LastLoginAt,
		AvatarURL: avatar.URL(u.Username, ns.AvatarKey), AvatarSource: ns.AvatarSource}
	if out.DisplayName == "" {
		out.DisplayName = u.Username
	}
	for _, m := range ms {
		out.Orgs = append(out.Orgs, OrgMembershipView{Name: m.Org.Name, DisplayName: m.Org.DisplayName, Role: m.Role,
			Source: m.Source, SourceProvider: m.SourceProvider})
	}
	if err := s.addIdentities(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// addIdentities lists the user's linked providers, oldest first, and
// works out whether a provider's admin_groups make them an Instance admin.
func (s *Service) addIdentities(ctx context.Context, out *MeView) error {
	var rows []db.Identity
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", out.ID).Order("created_at", "provider").Scan(ctx); err != nil {
		return err
	}
	out.Identities = make([]IdentityView, 0, len(rows))
	out.ProfileFields = []ProfileFieldView{}
	var profileFrom *time.Time
	for _, r := range rows {
		v := IdentityView{ID: r.ID, Provider: r.Provider, ProviderName: r.Provider, LinkedAt: r.CreatedAt, LastLoginAt: r.LastLoginAt}
		if r.Email != nil {
			v.Email = *r.Email
		}
		cfg, ok := s.oidcProvider(r.Provider)
		// Profile details come from the identity used last, even when its
		// provider sets no profile_fields: older details may be stale.
		if r.LastLoginAt != nil && (profileFrom == nil || r.LastLoginAt.After(*profileFrom)) {
			profileFrom = r.LastLoginAt
			out.ProfileFields = []ProfileFieldView{}
			if ok {
				out.ProfileFields = profileFields(cfg, r.Claims)
			}
		}
		if ok {
			if cfg.Name != "" {
				v.ProviderName = cfg.Name
			}
			if out.IsAdmin && out.AdminFromProvider == "" && len(cfg.AdminGroups) > 0 {
				groups := mapClaims(cfg, r.Claims).Groups
				if slices.ContainsFunc(cfg.AdminGroups, func(g string) bool { return slices.Contains(groups, g) }) {
					out.AdminFromProvider = r.Provider
				}
			}
		}
		out.Identities = append(out.Identities, v)
	}
	return nil
}

// profileFields reads a provider's profile_fields from an identity's stored
// claims: the provider's own claims first, then what profile_url gave.
func profileFields(cfg config.OIDCProvider, claims map[string]any) []ProfileFieldView {
	fetched, _ := claims[ProfileClaimsKey].(map[string]any)
	out := []ProfileFieldView{}
	for _, f := range cfg.ProfileFields {
		v, ok := lookupClaim(claims, f.Claim)
		if !ok || f.Claim == ProfileClaimsKey {
			v = fetched[f.Claim]
		}
		if s := ProfileValue(v); s != "" {
			out = append(out, ProfileFieldView{Label: strings.TrimSpace(f.Label), Value: s})
		}
	}
	return out
}

// oidcProvider returns the configured provider with the ID. A provider
// removed from the configuration keeps its identities but is not found.
func (s *Service) oidcProvider(id string) (config.OIDCProvider, bool) {
	for _, p := range s.cfg.OIDC.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return config.OIDCProvider{}, false
}
