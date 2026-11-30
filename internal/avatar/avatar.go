// Package avatar keeps users' profile pictures: it checks and shrinks an
// image, stores it in the Blob store under avatars/ and records it on the
// user's Namespace (docs/spec/02-architecture.md "Blob store layout").
package avatar

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/hangar-hub/hangar/internal/blob"
	"github.com/hangar-hub/hangar/internal/db"
)

// Sources of an avatar, kept in namespaces.avatar_source.
const (
	// SourceUpload is a picture the user chose. An import never replaces it.
	SourceUpload = "upload"
	// SourceOIDC is a picture imported from an OIDC provider at sign-in.
	SourceOIDC = "oidc"
)

const (
	// MaxUploadBytes is the largest image Hangar accepts.
	MaxUploadBytes = 2 << 20
	// MaxSide is the longest side Hangar keeps, in pixels; larger images
	// are scaled down.
	MaxSide = 512
	// maxPixels and maxInputSide refuse, before decoding, images whose
	// decoding would use too much memory: a small, highly compressed file
	// can describe a huge image. With 8-bit channels only, the decoded
	// image takes at most 64 MB, and a progressive JPEG's coefficients
	// about as much again.
	maxPixels    = 16_000_000
	maxInputSide = 8192
)

// maxJPEGScans refuses JPEGs with more scans than encoders write (libjpeg's
// progressive mode writes 10): each scan makes the decoder visit every
// block again, so a small file with thousands of scans takes minutes.
const maxJPEGScans = 32

// jpegScans counts the scans (SOS markers) in a JPEG without decoding it.
// It returns a number over maxJPEGScans for data it cannot walk.
func jpegScans(b []byte) int {
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xD8 {
		return maxJPEGScans + 1
	}
	scans := 0
	for i := 2; i < len(b); {
		if b[i] != 0xFF {
			i++ // entropy-coded data
			continue
		}
		if i+1 >= len(b) {
			break
		}
		m := b[i+1]
		switch {
		case m == 0xFF:
			i++ // fill byte
			continue
		case m == 0x00 || (m >= 0xD0 && m <= 0xD7):
			i += 2 // stuffed byte or restart marker inside scan data
			continue
		case m == 0xD9:
			return scans
		}
		if i+3 >= len(b) {
			return maxJPEGScans + 1
		}
		if m == 0xDA {
			scans++
			if scans > maxJPEGScans {
				return scans
			}
		}
		i += 2 + (int(b[i+2])<<8 | int(b[i+3]))
	}
	return scans
}

// decodeSlots lets one image decode at a time, so concurrent uploads and
// sign-ins cannot add their decoders' memory together.
var decodeSlots = make(chan struct{}, 1)

var (
	// ErrInvalid is an upload that is not a PNG or JPEG image Hangar can use.
	ErrInvalid = errors.New("the picture must be a PNG or JPEG image")
	// ErrTooLarge is an upload over MaxUploadBytes.
	ErrTooLarge = fmt.Errorf("the picture must be at most %d MB", MaxUploadBytes>>20)
)

// Service stores and serves avatars.
type Service struct {
	db    *db.DB
	blobs func() blob.Store
}

// New returns the Service. blobs returns the Blob store in use.
func New(d *db.DB, blobs func() blob.Store) *Service {
	return &Service{db: d, blobs: blobs}
}

// Image is a checked, shrunk and re-encoded avatar.
type Image struct {
	Data        []byte
	ContentType string
}

// Process reads at most MaxUploadBytes from r, checks that it is a PNG or
// JPEG image with 8-bit channels, scales it down to MaxSide and encodes it
// again. Encoding again drops everything but the pixels, such as the
// location a phone writes into a photo's metadata.
func Process(ctx context.Context, r io.Reader) (*Image, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxUploadBytes {
		return nil, ErrTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, ErrInvalid
	}
	if format == "jpeg" && jpegScans(raw) > maxJPEGScans {
		return nil, ErrInvalid
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxInputSide || cfg.Height > maxInputSide || cfg.Width*cfg.Height > maxPixels {
		return nil, ErrInvalid
	}
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		return nil, ErrInvalid
	}
	select {
	case decodeSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-decodeSlots }()
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrInvalid
	}
	img = shrink(img, MaxSide)
	var out bytes.Buffer
	if format == "png" {
		err = png.Encode(&out, img)
	} else {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 88})
	}
	if err != nil {
		return nil, err
	}
	return &Image{Data: out.Bytes(), ContentType: "image/" + format}, nil
}

// shrink scales img down so its longest side is at most side, averaging
// the source pixels each target pixel covers in premultiplied colour, so
// transparent pixels add no colour of their own. Smaller images are
// returned as they are.
func shrink(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= side && h <= side {
		return img
	}
	tw, th := side, side
	if w > h {
		th = max(1, h*side/w)
	} else {
		tw = max(1, w*side/h)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		y0, y1 := b.Min.Y+y*h/th, b.Min.Y+max((y+1)*h/th, y*h/th+1)
		for x := range tw {
			x0, x1 := b.Min.X+x*w/tw, b.Min.X+max((x+1)*w/tw, x*w/tw+1)
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r, g, bl, a = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca)
					n++
				}
			}
			dst.Set(x, y, color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(bl / n), A: uint16(a / n)}) //nolint:gosec // averages of 16-bit values fit in 16 bits.
		}
	}
	return dst
}

// key names the object for an avatar: the Namespace and the content's
// hash, so a new picture gets a new URL and browsers can cache each one
// for good.
func key(nsID uuid.UUID, img *Image) string {
	sum := sha256.Sum256(img.Data)
	ext := "png"
	if img.ContentType == "image/jpeg" {
		ext = "jpg"
	}
	return fmt.Sprintf("%s%s/%s.%s", blob.PrefixAvatars, nsID, hex.EncodeToString(sum[:8]), ext)
}

// Set stores img as the Namespace's avatar from source, and reports
// whether the picture changed. With SourceOIDC it does nothing when the
// user uploaded their own picture. The check, the Blob write and the row
// update happen under the Namespace's row lock, so an import racing an
// upload cannot overwrite it.
func (s *Service) Set(ctx context.Context, nsID uuid.UUID, img *Image, source string) (bool, error) {
	k := key(nsID, img)
	var old *string
	changed := false
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		ns, err := s.lock(ctx, tx, nsID)
		if err != nil {
			return err
		}
		if testHookLocked != nil {
			testHookLocked()
		}
		if source == SourceOIDC && ns.AvatarSource != nil && *ns.AvatarSource == SourceUpload {
			return nil
		}
		if ns.AvatarKey != nil && *ns.AvatarKey == k {
			_, err := tx.NewUpdate().Model((*db.Namespace)(nil)).Set("avatar_source = ?", source).Where("id = ?", nsID).Exec(ctx)
			return err
		}
		if err := s.blobs().Put(ctx, k, bytes.NewReader(img.Data), int64(len(img.Data))); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model((*db.Namespace)(nil)).Set("avatar_key = ?", k).Set("avatar_source = ?", source).
			Where("id = ?", nsID).Exec(ctx); err != nil {
			// The key names this Namespace only, so nothing else uses it.
			_ = s.blobs().Delete(context.WithoutCancel(ctx), k)
			return err
		}
		old, changed = ns.AvatarKey, true
		return nil
	})
	if err != nil {
		return false, err
	}
	s.cleanup(ctx, nsID, old)
	return changed, nil
}

// Remove takes the Namespace's avatar away.
func (s *Service) Remove(ctx context.Context, nsID uuid.UUID) error {
	var old *string
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		ns, err := s.lock(ctx, tx, nsID)
		if err != nil {
			return err
		}
		old = ns.AvatarKey
		_, err = tx.NewUpdate().Model((*db.Namespace)(nil)).Set("avatar_key = NULL").Set("avatar_source = NULL").
			Where("id = ?", nsID).Exec(ctx)
		return err
	})
	if err != nil {
		return err
	}
	s.cleanup(ctx, nsID, old)
	return nil
}

// lock reads the Namespace's avatar columns, locking the row on Postgres.
// SQLite transactions already hold the write lock.
func (s *Service) lock(ctx context.Context, tx bun.Tx, nsID uuid.UUID) (*db.Namespace, error) {
	var ns db.Namespace
	q := tx.NewSelect().Model(&ns).Column("avatar_key", "avatar_source").Where("id = ?", nsID)
	if !s.db.IsSQLite() {
		q = q.For("UPDATE")
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	return &ns, nil
}

// cleanup deletes a replaced avatar object, under the row lock and only if
// the Namespace does not use it again by then: a concurrent change may have
// set the same picture back. A failure leaves an orphan, which garbage
// collection removes.
func (s *Service) cleanup(ctx context.Context, nsID uuid.UUID, old *string) {
	if old == nil || !strings.HasPrefix(*old, blob.PrefixAvatars) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	_ = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		ns, err := s.lock(ctx, tx, nsID)
		if err != nil {
			return err
		}
		if ns.AvatarKey != nil && *ns.AvatarKey == *old {
			return nil
		}
		return s.blobs().Delete(ctx, *old)
	})
}

// DeleteIfUnused deletes the avatar object under key unless its Namespace
// uses it, deciding under the Namespace's row lock, as Set writes under it:
// a picture set back while garbage collection runs is never deleted. It
// reports whether it deleted the object.
func (s *Service) DeleteIfUnused(ctx context.Context, key string) (bool, error) {
	rest, ok := strings.CutPrefix(key, blob.PrefixAvatars)
	if !ok {
		return false, nil
	}
	nsPart, _, _ := strings.Cut(rest, "/")
	nsID, err := uuid.Parse(nsPart)
	if err != nil {
		// Not a key Set writes; nothing can be using it.
		return true, s.blobs().Delete(ctx, key)
	}
	deleted := false
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		ns, err := s.lock(ctx, tx, nsID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case ns.AvatarKey != nil && *ns.AvatarKey == key:
			return nil
		}
		deleted = true
		return s.blobs().Delete(ctx, key)
	})
	return deleted && err == nil, err
}

// testHookLocked, when set by tests, runs while Set holds the row lock.
var testHookLocked func()

// Key returns the Namespace's avatar key, or "".
func (s *Service) Key(ctx context.Context, nsID uuid.UUID) (string, error) {
	var ns db.Namespace
	if err := s.db.NewSelect().Model(&ns).Column("avatar_key").Where("id = ?", nsID).Scan(ctx); err != nil {
		return "", err
	}
	if ns.AvatarKey == nil {
		return "", nil
	}
	return *ns.AvatarKey, nil
}

// Source returns where the Namespace's avatar came from, or "".
func (s *Service) Source(ctx context.Context, nsID uuid.UUID) (string, error) {
	var ns db.Namespace
	if err := s.db.NewSelect().Model(&ns).Column("avatar_source").Where("id = ?", nsID).Scan(ctx); err != nil {
		return "", err
	}
	if ns.AvatarSource == nil {
		return "", nil
	}
	return *ns.AvatarSource, nil
}

// Open returns the avatar stored under key and its content type. Only keys
// under avatars/ are served.
func (s *Service) Open(ctx context.Context, key string) (io.ReadCloser, string, int64, error) {
	if !strings.HasPrefix(key, blob.PrefixAvatars) {
		return nil, "", 0, blob.ErrNotFound
	}
	rc, info, err := s.blobs().Get(ctx, key, nil)
	if err != nil {
		return nil, "", 0, err
	}
	ct := "image/png"
	if strings.HasSuffix(key, ".jpg") {
		ct = "image/jpeg"
	}
	return rc, ct, info.Size, nil
}

// URL is where clients load a Namespace's avatar, relative to the
// Instance, or "" without one. The last path part changes with the
// picture, so browsers can cache each one for good.
func URL(namespace, key string) string {
	if key == "" {
		return ""
	}
	return "/api/hangar/v1/avatars/" + url.PathEscape(namespace) + "/" + Version(key)
}

// Version is the part of an avatar key that changes with the picture, for
// cache-busting URLs.
func Version(key string) string {
	i := strings.LastIndexByte(key, '/')
	return key[i+1:]
}
