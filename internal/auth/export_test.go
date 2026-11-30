package auth

import (
	"context"
	"time"

	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/db"
)

// SignInWithClaims runs the OIDC sign-in decision for raw ID token claims,
// without the provider round trip, for tests of the account rules.
func (o *OIDCService) SignInWithClaims(ctx context.Context, cfg config.OIDCProvider, raw map[string]any) (*CallbackResult, error) {
	return o.signIn(ctx, cfg, mapClaims(cfg, raw), db.OIDCState{RedirectTo: "/"})
}

// SetOptionalFetchTimeout changes the deadline of each optional sign-in
// fetch until the returned function restores it.
func SetOptionalFetchTimeout(d time.Duration) func() {
	old := optionalFetchTimeout
	optionalFetchTimeout = d
	return func() { optionalFetchTimeout = old }
}
