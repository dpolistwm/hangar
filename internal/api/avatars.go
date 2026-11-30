package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/hangar-hub/hangar/internal/api/gen"
	"github.com/hangar-hub/hangar/internal/avatar"
	"github.com/hangar-hub/hangar/internal/blob"
	"github.com/hangar-hub/hangar/internal/httpx"
	"github.com/hangar-hub/hangar/internal/model"
	"github.com/hangar-hub/hangar/internal/org"
)

// SetMyAvatar implements PUT /me/avatar.
func (h *Identity) SetMyAvatar(w http.ResponseWriter, r *http.Request) {
	p, ok := h.signedIn(w, r)
	if !ok || !h.needScope(w, r, p, model.ScopeWrite) {
		return
	}
	switch ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct {
	case "image/png", "image/jpeg":
	default:
		httpx.WriteProblem(w, r, &httpx.Problem{Status: http.StatusUnsupportedMediaType, Detail: "Send the picture as image/png or image/jpeg."})
		return
	}
	err := h.auth.SetAvatar(r.Context(), p, r.Body, httpx.ClientIP(r), r.UserAgent())
	switch {
	case errors.Is(err, avatar.ErrTooLarge):
		httpx.WriteProblem(w, r, &httpx.Problem{Status: http.StatusRequestEntityTooLarge, Detail: idSentence(err)})
		return
	case errors.Is(err, avatar.ErrInvalid):
		httpx.WriteProblem(w, r, &httpx.Problem{Status: http.StatusUnprocessableEntity, Detail: idSentence(err)})
		return
	case err != nil:
		h.fail(w, r, err)
		return
	}
	h.writeMeAfterChange(w, r, p)
}

// RemoveMyAvatar implements DELETE /me/avatar.
func (h *Identity) RemoveMyAvatar(w http.ResponseWriter, r *http.Request) {
	p, ok := h.signedIn(w, r)
	if !ok || !h.needScope(w, r, p, model.ScopeWrite) {
		return
	}
	if err := h.auth.RemoveAvatar(r.Context(), p, httpx.ClientIP(r), r.UserAgent()); err != nil {
		h.fail(w, r, err)
		return
	}
	h.writeMeAfterChange(w, r, p)
}

// writeMeAfterChange writes Me with the session's CSRF token, as PATCH /me
// does.
func (h *Identity) writeMeAfterChange(w http.ResponseWriter, r *http.Request, p model.Principal) {
	csrf := ""
	if sess, err := h.auth.CurrentSession(r.Context(), p); err == nil {
		csrf = sess.CSRFToken
	}
	h.writeMe(w, r, p, csrf)
}

// GetAvatar implements GET /avatars/{ns}/{version}. Avatars follow
// security.anonymous_read, as Namespace profiles do, and an old version
// gets 404, so each answer can be cached for good.
func (h *Identity) GetAvatar(w http.ResponseWriter, r *http.Request, ns gen.Ns, version string) {
	ok, err := canSeeNamespaces(r.Context(), h.auth.Authorizer, httpx.Principal(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !ok {
		refuseNamespaces(w, r)
		return
	}
	notFound := func() {
		httpx.WriteProblem(w, r, &httpx.Problem{Status: http.StatusNotFound, Detail: "This picture does not exist."})
	}
	avatars := h.auth.Avatars()
	if avatars == nil {
		notFound()
		return
	}
	n, err := h.orgs.Get(r.Context(), ns)
	if errors.Is(err, org.ErrNotFound) || (err == nil && (n.AvatarKey == "" || avatar.Version(n.AvatarKey) != version)) {
		notFound()
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Open the picture first: a missing object or a storage error must not
	// carry the caching headers of a picture.
	rc, ct, size, err := avatars.Open(r.Context(), n.AvatarKey)
	if errors.Is(err, blob.ErrNotFound) {
		notFound()
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = rc.Close() }()
	// The version in the URL changes with the picture, so anyone may keep
	// it for good while anyone may see it. On a closed Instance only the
	// browser may keep it, and must ask again each time, so the check
	// above runs and a signed-out browser gets 401, not its cached copy.
	public, err := canSeeNamespaces(r.Context(), h.auth.Authorizer, model.Anonymous())
	if err != nil {
		public = false
	}
	etag := `"` + version + `"`
	hd := w.Header()
	hd.Set("ETag", etag)
	if public {
		hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		hd.Set("Cache-Control", "private, no-cache")
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && strings.Contains(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hd.Set("Content-Type", ct)
	hd.Set("Content-Length", strconv.FormatInt(size, 10))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, rc)
	}
}
