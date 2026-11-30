package auth_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/audit"
	"github.com/hangar-hub/hangar/internal/auth"
	"github.com/hangar-hub/hangar/internal/auth/authtest"
	"github.com/hangar-hub/hangar/internal/avatar"
	"github.com/hangar-hub/hangar/internal/blob"
	"github.com/hangar-hub/hangar/internal/blob/blobtest"
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/db/dbtest"
	"github.com/hangar-hub/hangar/internal/model"
)

func pngOf(t *testing.T, side int, shade byte) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, side, side))
	for i := range img.Pix {
		img.Pix[i] = shade
	}
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

// TestOIDCPictureImport covers picture_url: Hangar imports the provider's
// picture at sign-in with the access token, never over one the user
// uploaded, never through a redirect, and never at the cost of sign-in.
func TestOIDCPictureImport(t *testing.T) {
	ctx := context.Background()
	idp := newFakeIdP(t)
	var calls, stolen atomic.Int32
	var mode atomic.Value
	mode.Store("ok")
	var gotAuth atomic.Value
	shade := atomic.Int32{}
	shade.Store(10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			stolen.Add(1)
			return
		}
		calls.Add(1)
		gotAuth.Store(r.Header.Get("Authorization"))
		switch mode.Load().(string) {
		case "redirect":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case "not-an-image":
			_, _ = w.Write([]byte("<html>sign in</html>"))
		case "missing":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngOf(t, 96, byte(shade.Load())))
		}
	}))
	t.Cleanup(srv.Close)
	d := dbtest.SQLite(t)
	store := blobtest.NewFake()
	rec := audit.NewDB(d, nil)
	s, _ := authtest.NewService(t, d, authtest.RealOptions{Audit: rec, Avatars: avatar.New(d, func() blob.Store { return store }), Config: func(c *config.Config) {
		c.OIDC.Providers = []config.OIDCProvider{{ID: "sso", Name: "SSO", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret",
			AutoCreateUsers: true, PictureURL: srv.URL + "/photo"}}
	}})
	signIn := func() *auth.User {
		t.Helper()
		flow, err := s.OIDC.Start(ctx, "sso", "/", uuid.Nil)
		require.NoError(t, err)
		state, code := idp.approve(t, flow.AuthURL, map[string]any{"sub": "ada-sub", "preferred_username": "ada"})
		res, err := s.OIDC.Callback(ctx, auth.OIDCCallback{Provider: "sso", State: state, Code: code, Binding: flow.Binding})
		require.NoError(t, err, "a picture never blocks sign-in")
		return res.User
	}
	me := func(u *auth.User) *auth.MeView {
		t.Helper()
		v, err := s.Me(ctx, u.Principal(model.AuthSession), "")
		require.NoError(t, err)
		return v
	}

	ada := signIn()
	require.Equal(t, "Bearer at", gotAuth.Load(), "fetched with the user's access token")
	events, _, err := rec.List(ctx, audit.Filter{Actions: []audit.Action{audit.UserProfileChanged}})
	require.NoError(t, err)
	require.Len(t, events, 1, "an import is audited")
	require.Equal(t, map[string]any{"fields": []any{"avatar"}, "source": "oidc", "provider": "sso"}, events[0].Data)
	first := me(ada)
	require.NotEmpty(t, first.AvatarURL)
	require.Equal(t, avatar.SourceOIDC, first.AvatarSource)

	// A new picture at the provider replaces the imported one.
	shade.Store(200)
	signIn()
	second := me(ada)
	require.NotEqual(t, first.AvatarURL, second.AvatarURL)
	require.Len(t, store.Keys(), 1, "the old picture is deleted")

	// Failures keep the current picture.
	for _, m := range []string{"redirect", "not-an-image", "missing"} {
		mode.Store(m)
		signIn()
		require.Equal(t, second.AvatarURL, me(ada).AvatarURL, m)
	}
	require.Zero(t, stolen.Load(), "redirects are not followed")
	mode.Store("ok")

	// A picture the user uploads wins: Hangar stops fetching it.
	require.NoError(t, s.SetAvatar(ctx, ada.Principal(model.AuthSession), bytes.NewReader(pngOf(t, 32, 99)), "", ""))
	uploaded := me(ada)
	require.Equal(t, avatar.SourceUpload, uploaded.AvatarSource)
	before := calls.Load()
	signIn()
	require.Equal(t, before, calls.Load())
	require.Equal(t, uploaded.AvatarURL, me(ada).AvatarURL)

	// After removing it, the next sign-in imports again.
	require.NoError(t, s.RemoveAvatar(ctx, ada.Principal(model.AuthSession), "", ""))
	require.Empty(t, me(ada).AvatarURL)
	signIn()
	require.Equal(t, avatar.SourceOIDC, me(ada).AvatarSource)
}

// TestOptionalFetchesHaveTheirOwnDeadline checks that a profile_url that
// stalls until its deadline does not stop the picture_url import that
// follows it at the same sign-in.
func TestOptionalFetchesHaveTheirOwnDeadline(t *testing.T) {
	defer auth.SetOptionalFetchTimeout(300 * time.Millisecond)()
	ctx := context.Background()
	idp := newFakeIdP(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/profile" {
			<-r.Context().Done() // stalls until Hangar gives up
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngOf(t, 32, 50))
	}))
	t.Cleanup(srv.Close)
	d := dbtest.SQLite(t)
	store := blobtest.NewFake()
	s, _ := authtest.NewService(t, d, authtest.RealOptions{Avatars: avatar.New(d, func() blob.Store { return store }), Config: func(c *config.Config) {
		c.OIDC.Providers = []config.OIDCProvider{{ID: "sso", Name: "SSO", Issuer: idp.srv.URL, ClientID: "hangar", ClientSecret: "secret",
			AutoCreateUsers: true, ProfileFields: []config.ProfileField{{Label: "Job title", Claim: "jobTitle"}},
			ProfileURL: srv.URL + "/profile", PictureURL: srv.URL + "/photo"}}
	}})
	flow, err := s.OIDC.Start(ctx, "sso", "/", uuid.Nil)
	require.NoError(t, err)
	state, code := idp.approve(t, flow.AuthURL, map[string]any{"sub": "ada-sub", "preferred_username": "ada"})
	start := time.Now()
	res, err := s.OIDC.Callback(ctx, auth.OIDCCallback{Provider: "sso", State: state, Code: code, Binding: flow.Binding})
	require.NoError(t, err)
	require.Less(t, time.Since(start), 5*time.Second, "the stalled profile costs only its own deadline")
	me, err := s.Me(ctx, res.User.Principal(model.AuthSession), "")
	require.NoError(t, err)
	require.Empty(t, me.ProfileFields)
	require.NotEmpty(t, me.AvatarURL, "the picture still arrives")
}
