// Package media decodes capture images for vision input (spec §8.8).
package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"sync"

	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/draw"
)

const jpegQuality = 85

// Cache stores resized JPEGs keyed by content hash and max edge.
type Cache struct {
	maxEdge int
	mu      sync.Mutex
	items   map[string][]byte
}

// NewCache returns a cache that resizes to maxEdge on the long side.
func NewCache(maxEdge int) *Cache {
	if maxEdge <= 0 {
		maxEdge = 1024
	}

	return &Cache{maxEdge: maxEdge, items: map[string][]byte{}}
}

// MaxEdge is the long-edge size this cache writes.
func (c *Cache) MaxEdge() int {
	return c.maxEdge
}

// Prepare decodes JPEG, HEIC or PNG, applies orientation, resizes to the
// cache max edge, encodes JPEG, and returns the cached result.
func (c *Cache) Prepare(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}

	sum := sha256.Sum256(raw)
	key := hex.EncodeToString(sum[:]) + ":" + fmt.Sprintf("%d", c.maxEdge)

	c.mu.Lock()
	if cached, ok := c.items[key]; ok {
		out := append([]byte(nil), cached...)
		c.mu.Unlock()

		return out, nil
	}
	c.mu.Unlock()

	jpegBytes, err := prepare(raw, c.maxEdge)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.items[key] = jpegBytes
	c.mu.Unlock()

	return append([]byte(nil), jpegBytes...), nil
}

func prepare(raw []byte, maxEdge int) ([]byte, error) {
	img, err := decodeOriented(raw)
	if err != nil {
		return nil, err
	}

	img = resize(img, maxEdge)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}

	return buf.Bytes(), nil
}

func decodeOriented(raw []byte) (image.Image, error) {
	if isHEIC(raw) {
		return decodeHEIC(raw)
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}

	return applyOrientation(img, jpegOrientation(raw)), nil
}

func decodeHEIC(raw []byte) (image.Image, error) {
	plain, err := heic.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode heic: %w", err)
	}

	upright, err := heic.Decode(bytes.NewReader(raw), heic.Options{AutoRotate: true})
	if err != nil {
		return nil, fmt.Errorf("decode heic: %w", err)
	}

	img := upright

	exif, err := heic.DecodeExif(bytes.NewReader(raw))
	if err == nil && exif.Orientation > 1 && sameImage(plain, upright) {
		img = applyOrientation(upright, exif.Orientation)
	}

	return img, nil
}

func resize(img image.Image, maxEdge int) image.Image {
	b := img.Bounds()

	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return img
	}

	long := w
	if h > long {
		long = h
	}

	if maxEdge <= 0 || long <= maxEdge {
		return img
	}

	nw, nh := maxEdge, max(1, h*maxEdge/w)
	if h > w {
		nh = maxEdge
		nw = max(1, w*maxEdge/h)
	}

	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)

	return dst
}

func isHEIC(raw []byte) bool {
	if len(raw) < 12 {
		return false
	}

	if string(raw[4:8]) != "ftyp" {
		return false
	}

	brand := string(raw[8:12])
	switch brand {
	case "heic", "heix", "heif", "hevc", "hevx", "mif1", "msf1", "heim", "heis":
		return true
	}

	return false
}

func sameImage(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}

	ab, bb := a.Bounds(), b.Bounds()
	for y := ab.Min.Y; y < ab.Max.Y; y++ {
		for x := ab.Min.X; x < ab.Max.X; x++ {
			ar, ag, abl, aa := a.At(x, y).RGBA()

			br, bg, bbl, ba := b.At(x-ab.Min.X+bb.Min.X, y-ab.Min.Y+bb.Min.Y).RGBA()
			if ar != br || ag != bg || abl != bbl || aa != ba {
				return false
			}
		}
	}

	return true
}
