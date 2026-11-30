package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/auth"
	"github.com/hangar-hub/hangar/internal/config"
	"github.com/hangar-hub/hangar/internal/model"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(0, 0, color.Black)
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

// TestAvatarsOnTheFullServer checks PUT, DELETE /me/avatar and GET
// /avatars/{ns}/{version} through the full server's router and
// middleware: CSRF and Token scopes, content checks, caching, and
// security.anonymous_read.
func TestAvatarsOnTheFullServer(t *testing.T) {
	in := newTestInstance(t, func(c *config.Config) { c.Security.AnonymousRead = false })
	ctx := context.Background()
	h, err := newHandler(ctx, in, newHealth(in.db, in.blobs), false)
	require.NoError(t, err)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	alice := testUser(t, in, "alice")
	_, readToken, err := in.auth.TokenStore.Create(ctx, auth.NewToken{UserID: alice.UserID, Name: "ro", Scope: model.ScopeRead})
	require.NoError(t, err)

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	browser := &http.Client{Jar: jar}
	resp, err := browser.Post(srv.URL+"/api/hangar/v1/auth/login", "application/json",
		strings.NewReader(`{"username":"alice","password":"a long enough password 1"}`))
	require.NoError(t, err)
	var login struct {
		CSRF string `json:"csrf_token"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&login))
	_ = resp.Body.Close()

	type answer struct {
		status int
		header http.Header
		body   []byte
	}
	send := func(c *http.Client, method, path, contentType string, body []byte, header map[string]string) answer {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
		require.NoError(t, err)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := c.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return answer{resp.StatusCode, resp.Header, raw}
	}
	csrf := map[string]string{auth.CSRFHeader: login.CSRF}
	pic := testPNG(t, 1024, 768)

	// Unsafe calls need the CSRF header, and a Token the write scope.
	r := send(browser, http.MethodPut, "/api/hangar/v1/me/avatar", "image/png", pic, nil)
	require.Equal(t, http.StatusForbidden, r.status, string(r.body))
	r = send(http.DefaultClient, http.MethodPut, "/api/hangar/v1/me/avatar", "image/png", pic,
		map[string]string{"Authorization": "Bearer " + readToken})
	require.Equal(t, http.StatusForbidden, r.status, string(r.body))

	// Content checks.
	r = send(browser, http.MethodPut, "/api/hangar/v1/me/avatar", "image/gif", pic, csrf)
	require.Equal(t, http.StatusUnsupportedMediaType, r.status, string(r.body))
	r = send(browser, http.MethodPut, "/api/hangar/v1/me/avatar", "image/png", []byte("<svg/>"), csrf)
	require.Equal(t, http.StatusUnprocessableEntity, r.status, string(r.body))
	require.Contains(t, string(r.body), "PNG or JPEG")
	r = send(browser, http.MethodPut, "/api/hangar/v1/me/avatar", "image/png", append(pic, make([]byte, 3<<20)...), csrf)
	require.Equal(t, http.StatusRequestEntityTooLarge, r.status, string(r.body))

	// Set it.
	r = send(browser, http.MethodPut, "/api/hangar/v1/me/avatar", "image/png", pic, csrf)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	var me struct {
		AvatarURL    string `json:"avatar_url"`
		AvatarSource string `json:"avatar_source"`
	}
	require.NoError(t, json.Unmarshal(r.body, &me))
	require.True(t, strings.HasPrefix(me.AvatarURL, "/api/hangar/v1/avatars/alice/"), me.AvatarURL)
	require.Equal(t, "upload", me.AvatarSource)

	// Serve it, cached for good, to signed-in callers only while
	// anonymous_read is off.
	r = send(browser, http.MethodGet, me.AvatarURL, "", nil, nil)
	require.Equal(t, http.StatusOK, r.status)
	require.Equal(t, "image/png", r.header.Get("Content-Type"))
	require.Equal(t, "private, no-cache", r.header.Get("Cache-Control"),
		"on a closed Instance no shared cache keeps it, and the browser asks again each time")
	served, err := png.Decode(bytes.NewReader(r.body))
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 512, 384), served.Bounds())
	etag := r.header.Get("ETag")
	require.NotEmpty(t, etag)
	r = send(browser, http.MethodGet, me.AvatarURL, "", nil, map[string]string{"If-None-Match": etag})
	require.Equal(t, http.StatusNotModified, r.status, "asking again costs no download")
	require.Empty(t, r.body)
	r = send(http.DefaultClient, http.MethodGet, me.AvatarURL, "", nil, map[string]string{"If-None-Match": etag})
	require.Equal(t, http.StatusUnauthorized, r.status, "but a signed-out browser is refused, cached copy or not")
	require.Equal(t, "nosniff", r.header.Get("X-Content-Type-Options"))
	r = send(http.DefaultClient, http.MethodGet, me.AvatarURL, "", nil, nil)
	require.Equal(t, http.StatusUnauthorized, r.status)
	r = send(browser, http.MethodGet, "/api/hangar/v1/avatars/alice/0000000000000000.png", "", nil, nil)
	require.Equal(t, http.StatusNotFound, r.status, "an old or made-up version")
	r = send(browser, http.MethodGet, "/api/hangar/v1/avatars/nobody/x.png", "", nil, nil)
	require.Equal(t, http.StatusNotFound, r.status)

	// The Namespace profile names it too.
	r = send(browser, http.MethodGet, "/api/hangar/v1/namespaces/alice", "", nil, nil)
	require.Equal(t, http.StatusOK, r.status)
	require.Contains(t, string(r.body), `"avatar_url":"`+me.AvatarURL+`"`)

	// With anonymous_read on, shared caches may keep it.
	on := true
	_, err = in.auth.Settings.Update(ctx, auth.SettingsPatch{AnonymousRead: &on}, model.System())
	require.NoError(t, err)
	r = send(http.DefaultClient, http.MethodGet, me.AvatarURL, "", nil, nil)
	require.Equal(t, http.StatusOK, r.status)
	require.Equal(t, "public, max-age=31536000, immutable", r.header.Get("Cache-Control"))

	// A picture whose object is missing is 404, uncached, with or without
	// If-None-Match.
	var avatarKey string
	require.NoError(t, in.db.NewSelect().Table("namespaces").Column("avatar_key").Where("name = ?", "alice").Scan(ctx, &avatarKey))
	require.NoError(t, in.blobs.Delete(ctx, avatarKey))
	for _, hdr := range []map[string]string{nil, {"If-None-Match": etag}} {
		r = send(http.DefaultClient, http.MethodGet, me.AvatarURL, "", nil, hdr)
		require.Equal(t, http.StatusNotFound, r.status)
		require.NotContains(t, r.header.Get("Cache-Control"), "immutable")
		require.Empty(t, r.header.Get("ETag"))
	}

	// Remove it.
	r = send(browser, http.MethodDelete, "/api/hangar/v1/me/avatar", "", nil, csrf)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	require.NotContains(t, string(r.body), "avatar_url")
	r = send(browser, http.MethodGet, me.AvatarURL, "", nil, nil)
	require.Equal(t, http.StatusNotFound, r.status)
}
