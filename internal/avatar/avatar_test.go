package avatar_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hangar-hub/hangar/internal/avatar"
	"github.com/hangar-hub/hangar/internal/blob"
	"github.com/hangar-hub/hangar/internal/blob/blobtest"
	"github.com/hangar-hub/hangar/internal/db"
	"github.com/hangar-hub/hangar/internal/db/dbtest"
)

func solid(w, h int, c color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

// pngHeaderOnly is a PNG signature and IHDR chunk claiming w×h pixels, with
// no image data: enough for DecodeConfig, which is how a decompression
// bomb is caught before decoding.
func pngHeaderOnly(w, h uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6
	chunk := append([]byte("IHDR"), ihdr...)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, 13)
	out = append(out, chunk...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
}

func TestProcess(t *testing.T) {
	small := encodePNG(t, solid(64, 32, color.NRGBA{R: 200, A: 255}))
	img, err := avatar.Process(context.Background(), bytes.NewReader(small))
	require.NoError(t, err)
	require.Equal(t, "image/png", img.ContentType)
	cfg, err := png.DecodeConfig(bytes.NewReader(img.Data))
	require.NoError(t, err)
	require.Equal(t, [2]int{64, 32}, [2]int{cfg.Width, cfg.Height}, "small images keep their size")

	big := encodePNG(t, solid(2048, 1024, color.NRGBA{G: 100, A: 128}))
	img, err = avatar.Process(context.Background(), bytes.NewReader(big))
	require.NoError(t, err)
	got, err := png.Decode(bytes.NewReader(img.Data))
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 512, 256), got.Bounds(), "the longest side shrinks to 512, keeping the shape")
	px := color.NRGBAModel.Convert(got.At(10, 10)).(color.NRGBA)
	require.InDelta(t, 0, px.R, 1)
	require.InDelta(t, 100, px.G, 2, "colours survive the scaling")
	require.InDelta(t, 128, px.A, 1, "and so does transparency")

	// A JPEG with metadata comes back as a plain JPEG without it.
	var jb bytes.Buffer
	require.NoError(t, jpeg.Encode(&jb, solid(40, 40, color.NRGBA{B: 255, A: 255}), nil))
	exif := append([]byte{0xFF, 0xE1, 0x00, 0x16}, []byte("Exif\x00\x00GPS-51.5,-0.12")...)
	withExif := append(append(append([]byte{}, jb.Bytes()[:2]...), exif...), jb.Bytes()[2:]...)
	img, err = avatar.Process(context.Background(), bytes.NewReader(withExif))
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", img.ContentType)
	require.NotContains(t, string(img.Data), "GPS", "metadata such as a location is dropped")

	var gb bytes.Buffer
	require.NoError(t, gif.Encode(&gb, solid(8, 8, color.Black), nil))
	for name, data := range map[string][]byte{
		"GIF":             gb.Bytes(),
		"text":            []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"),
		"empty":           nil,
		"truncated PNG":   small[:len(small)/2],
		"too many pixels": pngHeaderOnly(10000, 10000),
	} {
		_, err := avatar.Process(context.Background(), bytes.NewReader(data))
		require.ErrorIs(t, err, avatar.ErrInvalid, name)
	}
	// A valid image that decodes fine but is too large to decode safely: a
	// 20-megapixel blank PNG compresses to a few kilobytes.
	bomb := encodePNG(t, image.NewGray(image.Rect(0, 0, 5000, 4000)))
	require.Less(t, len(bomb), avatar.MaxUploadBytes)
	_, err = avatar.Process(context.Background(), bytes.NewReader(bomb))
	require.ErrorIs(t, err, avatar.ErrInvalid, "more pixels than Hangar decodes")
	_, err = avatar.Process(context.Background(), bytes.NewReader(encodePNG(t, image.NewGray(image.Rect(0, 0, 9000, 10)))))
	require.ErrorIs(t, err, avatar.ErrInvalid, "a side longer than Hangar decodes")
	_, err = avatar.Process(context.Background(), bytes.NewReader(encodePNG(t, image.NewGray16(image.Rect(0, 0, 64, 64)))))
	require.ErrorIs(t, err, avatar.ErrInvalid, "16-bit channels double the decoder's memory")

	// Transparent pixels add no colour: half opaque red and half
	// transparent black average to half-transparent red, not dark red.
	stripes := image.NewNRGBA(image.Rect(0, 0, 1024, 512))
	for y := range 512 {
		for x := 0; x < 1024; x += 2 {
			stripes.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	img, err = avatar.Process(context.Background(), bytes.NewReader(encodePNG(t, stripes)))
	require.NoError(t, err)
	got, err = png.Decode(bytes.NewReader(img.Data))
	require.NoError(t, err)
	px = color.NRGBAModel.Convert(got.At(100, 100)).(color.NRGBA)
	require.InDelta(t, 255, px.R, 2)
	require.InDelta(t, 127, px.A, 2)

	// A JPEG with more scans than any encoder writes is refused before
	// decoding: each scan makes the decoder visit every block again.
	scan := bytes.Index(jb.Bytes(), []byte{0xFF, 0xDA})
	eoi := bytes.LastIndex(jb.Bytes(), []byte{0xFF, 0xD9})
	require.Positive(t, scan)
	manyScans := append([]byte{}, jb.Bytes()[:scan]...)
	for range 40 {
		manyScans = append(manyScans, jb.Bytes()[scan:eoi]...)
	}
	manyScans = append(manyScans, 0xFF, 0xD9)
	_, err = avatar.Process(context.Background(), bytes.NewReader(manyScans))
	require.ErrorIs(t, err, avatar.ErrInvalid, "too many JPEG scans")

	_, err = avatar.Process(context.Background(), io.MultiReader(bytes.NewReader(small), strings.NewReader(strings.Repeat("x", avatar.MaxUploadBytes))))
	require.ErrorIs(t, err, avatar.ErrTooLarge)
}

func TestShrink(t *testing.T) {
	require.Equal(t, image.Rect(0, 0, 512, 1), avatar.Shrink(image.NewGray(image.Rect(0, 0, 4000, 1)), 512).Bounds(), "a thin image keeps at least one pixel")
	require.Equal(t, image.Rect(0, 0, 1, 512), avatar.Shrink(image.NewGray(image.Rect(0, 0, 1, 4000)), 512).Bounds())
	require.Equal(t, image.Rect(0, 0, 512, 341), avatar.Shrink(image.NewGray(image.Rect(0, 0, 1501, 1001)), 512).Bounds(), "odd sizes")
	// A sub-image keeps its origin; shrink reads from it.
	full := solid(2000, 2000, color.NRGBA{B: 255, A: 255})
	for y := range 1000 {
		for x := range 2000 {
			full.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	bottom := full.SubImage(image.Rect(1000, 1000, 2000, 2000))
	out := avatar.Shrink(bottom, 512)
	require.Equal(t, image.Rect(0, 0, 512, 512), out.Bounds())
	px := color.NRGBAModel.Convert(out.At(0, 0)).(color.NRGBA)
	require.Equal(t, color.NRGBA{B: 255, A: 255}, px, "only the sub-image's own pixels")
}

// TestImportNeverOverwritesConcurrentUpload holds an import inside its
// row lock while an upload starts: the upload waits, then wins.
func TestImportNeverOverwritesConcurrentUpload(t *testing.T) {
	dbtest.ForEachDriver(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		store := blobtest.NewFake()
		s := avatar.New(d, func() blob.Store { return store })
		ns := db.Namespace{ID: db.NewID(), Name: "ada", Kind: "user", Timestamps: db.Timestamps{CreatedAt: db.Now(), UpdatedAt: db.Now()}}
		_, err := d.NewInsert().Model(&ns).Exec(ctx)
		require.NoError(t, err)
		pic := func(c color.Color) *avatar.Image {
			img, err := avatar.Process(ctx, bytes.NewReader(encodePNG(t, solid(8, 8, c))))
			require.NoError(t, err)
			return img
		}
		imported, uploaded := pic(color.White), pic(color.Black)

		locked, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		restore := avatar.SetTestHookLocked(func() {
			once.Do(func() {
				close(locked)
				<-release
			})
		})
		defer restore()
		importDone := make(chan error, 1)
		go func() {
			_, err := s.Set(ctx, ns.ID, imported, avatar.SourceOIDC)
			importDone <- err
		}()
		<-locked
		uploadDone := make(chan error, 1)
		go func() {
			_, err := s.Set(ctx, ns.ID, uploaded, avatar.SourceUpload)
			uploadDone <- err
		}()
		time.Sleep(50 * time.Millisecond)
		close(release)
		require.NoError(t, <-importDone)
		require.NoError(t, <-uploadDone)
		src, err := s.Source(ctx, ns.ID)
		require.NoError(t, err)
		require.Equal(t, avatar.SourceUpload, src, "the upload is the picture")
		key, err := s.Key(ctx, ns.ID)
		require.NoError(t, err)
		require.Equal(t, []string{key}, store.Keys(), "and the import's object is gone")
	})
}

func TestSetRemoveOpen(t *testing.T) {
	dbtest.ForEachDriver(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		store := blobtest.NewFake()
		s := avatar.New(d, func() blob.Store { return store })
		ns := db.Namespace{ID: db.NewID(), Name: "ada", Kind: "user", Timestamps: db.Timestamps{CreatedAt: db.Now(), UpdatedAt: db.Now()}}
		_, err := d.NewInsert().Model(&ns).Exec(ctx)
		require.NoError(t, err)
		keyOf := func() string {
			var got db.Namespace
			require.NoError(t, d.NewSelect().Model(&got).Where("id = ?", ns.ID).Scan(ctx))
			if got.AvatarKey == nil {
				return ""
			}
			return *got.AvatarKey
		}
		pic := func(c color.Color) *avatar.Image {
			img, err := avatar.Process(context.Background(), bytes.NewReader(encodePNG(t, solid(16, 16, c))))
			require.NoError(t, err)
			return img
		}

		// An imported picture fills an empty avatar.
		ok, err := s.Set(ctx, ns.ID, pic(color.White), avatar.SourceOIDC)
		require.NoError(t, err)
		require.True(t, ok)
		imported := keyOf()
		require.True(t, strings.HasPrefix(imported, "avatars/"+ns.ID.String()+"/"))
		src, err := s.Source(ctx, ns.ID)
		require.NoError(t, err)
		require.Equal(t, avatar.SourceOIDC, src)

		// An upload replaces it, and the old object goes.
		ok, err = s.Set(ctx, ns.ID, pic(color.Black), avatar.SourceUpload)
		require.NoError(t, err)
		require.True(t, ok)
		uploaded := keyOf()
		require.NotEqual(t, imported, uploaded, "a new picture gets a new key, so a new URL")
		require.Equal(t, []string{uploaded}, store.Keys())

		// An import never replaces an upload.
		ok, err = s.Set(ctx, ns.ID, pic(color.White), avatar.SourceOIDC)
		require.NoError(t, err)
		require.False(t, ok)
		require.Equal(t, uploaded, keyOf())

		rc, ct, size, err := s.Open(ctx, uploaded)
		require.NoError(t, err)
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		require.Equal(t, "image/png", ct)
		require.Equal(t, int64(len(data)), size)
		require.Equal(t, avatar.Version(uploaded), uploaded[strings.LastIndexByte(uploaded, '/')+1:])
		_, _, _, err = s.Open(ctx, "lfs/sha256/whatever")
		require.ErrorIs(t, err, blob.ErrNotFound, "only avatars are served")

		// Removing it clears the Namespace and the object; an import may
		// fill it again afterwards.
		require.NoError(t, s.Remove(ctx, ns.ID))
		require.Empty(t, keyOf())
		require.Empty(t, store.Keys())
		ok, err = s.Set(ctx, ns.ID, pic(color.White), avatar.SourceOIDC)
		require.NoError(t, err)
		require.True(t, ok)

		ok, err = s.Set(ctx, ns.ID, pic(color.White), avatar.SourceOIDC)
		require.NoError(t, err)
		require.False(t, ok, "the same picture again changes nothing")

		_, err = s.Set(ctx, uuid.New(), pic(color.White), avatar.SourceUpload)
		require.Error(t, err, "an unknown Namespace")

		// Garbage collection's delete decides under the row lock: the
		// current picture stays, an object the Namespace does not use goes.
		current := keyOf()
		gone, err := s.DeleteIfUnused(ctx, current)
		require.NoError(t, err)
		require.False(t, gone)
		require.Contains(t, store.Keys(), current)
		stray := "avatars/" + ns.ID.String() + "/0123456789abcdef.png"
		require.NoError(t, store.Put(ctx, stray, strings.NewReader("x"), 1))
		gone, err = s.DeleteIfUnused(ctx, stray)
		require.NoError(t, err)
		require.True(t, gone)
		require.NotContains(t, store.Keys(), stray)
		ownerless := "avatars/" + uuid.NewString() + "/0123456789abcdef.png"
		require.NoError(t, store.Put(ctx, ownerless, strings.NewReader("x"), 1))
		gone, err = s.DeleteIfUnused(ctx, ownerless)
		require.NoError(t, err)
		require.True(t, gone, "a deleted Namespace's picture goes")
		gone, err = s.DeleteIfUnused(ctx, "lfs/sha256/whatever")
		require.NoError(t, err)
		require.False(t, gone, "only avatars")
	})
}
