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

	"github.com/disintegration/imaging"
	"github.com/gen2brain/h265/heic"
	lru "github.com/hashicorp/golang-lru/v2"
)

const (
	jpegQuality = 85
	cacheSize   = 64
)

// Cache stores resized JPEGs keyed by content hash and max edge.
type Cache struct {
	maxEdge int
	items   *lru.Cache[string, []byte]
}

// NewCache returns a cache that resizes to maxEdge on the long side.
func NewCache(maxEdge int) *Cache {
	if maxEdge <= 0 {
		maxEdge = 1024
	}

	items, err := lru.New[string, []byte](cacheSize)
	if err != nil {
		panic(err)
	}

	return &Cache{maxEdge: maxEdge, items: items}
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

	if cached, ok := c.items.Get(key); ok {
		return append([]byte(nil), cached...), nil
	}

	jpegBytes, err := prepare(raw, c.maxEdge)
	if err != nil {
		return nil, err
	}

	c.items.Add(key, jpegBytes)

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

	exifData, err := heic.DecodeExif(bytes.NewReader(raw))
	if err == nil && exifData.Orientation > 1 && sameImage(plain, upright) {
		img = applyOrientation(upright, exifData.Orientation)
	}

	return img, nil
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

func resize(img image.Image, maxEdge int) image.Image {
	if maxEdge <= 0 {
		return img
	}

	return imaging.Fit(img, maxEdge, maxEdge, imaging.CatmullRom)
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
