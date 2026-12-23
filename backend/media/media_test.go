package media_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/media"
)

func TestIPhoneHEICDecodesWithOrientation(t *testing.T) {
	raw, err := os.ReadFile("testdata/iphone.heic")
	require.NoError(t, err)

	cache := media.NewCache(1024)
	got, err := cache.Prepare(bytes.NewReader(raw))
	require.NoError(t, err)

	img, err := jpeg.Decode(bytes.NewReader(got))
	require.NoError(t, err)
	assert.Equal(t, 24, img.Bounds().Dx())
	assert.Equal(t, 48, img.Bounds().Dy())

	// Orientation 6 rotates 90° clockwise: the stored bottom-left (blue)
	// becomes the top-left, and the stored top-left (red) becomes the top-right.
	assertDominant(t, img, 2, 2, "blue")
	assertDominant(t, img, 21, 2, "red")
}

func TestJPEGOrientationAndResize(t *testing.T) {
	src := quadrantImage(80, 40)

	var jpegBuf bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpegBuf, src, &jpeg.Options{Quality: 95}))
	oriented := withJPEGOrientation(t, jpegBuf.Bytes(), 6)

	cache := media.NewCache(20)
	got, err := cache.Prepare(bytes.NewReader(oriented))
	require.NoError(t, err)

	img, err := jpeg.Decode(bytes.NewReader(got))
	require.NoError(t, err)
	assert.Equal(t, 10, img.Bounds().Dx())
	assert.Equal(t, 20, img.Bounds().Dy())
	assertDominant(t, img, 1, 1, "blue")
	assertDominant(t, img, 8, 1, "red")
}

func TestPNGResizeAndCache(t *testing.T) {
	src := quadrantImage(64, 32)

	var pngBuf bytes.Buffer
	require.NoError(t, png.Encode(&pngBuf, src))

	cache := media.NewCache(16)
	first, err := cache.Prepare(bytes.NewReader(pngBuf.Bytes()))
	require.NoError(t, err)
	second, err := cache.Prepare(bytes.NewReader(pngBuf.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, first, second)

	img, err := jpeg.Decode(bytes.NewReader(first))
	require.NoError(t, err)
	assert.Equal(t, 16, img.Bounds().Dx())
	assert.Equal(t, 8, img.Bounds().Dy())
}

func quadrantImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch {
			case x < w/2 && y < h/2:
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			case x >= w/2 && y < h/2:
				img.Set(x, y, color.RGBA{G: 255, A: 255})
			case x < w/2:
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			default:
				img.Set(x, y, color.RGBA{R: 255, G: 255, A: 255})
			}
		}
	}

	return img
}

func withJPEGOrientation(t *testing.T, jpegBytes []byte, orientation int) []byte {
	t.Helper()
	require.GreaterOrEqual(t, len(jpegBytes), 2)
	require.Equal(t, []byte{0xff, 0xd8}, jpegBytes[:2])

	exif := []byte{
		'E', 'x', 'i', 'f', 0, 0,
		'I', 'I', 42, 0, 8, 0, 0, 0,
		1, 0,
		0x12, 0x01, 3, 0, 1, 0, 0, 0, byte(orientation), 0, 0, 0,
		0, 0, 0, 0,
	}
	app1 := make([]byte, 4+len(exif))
	app1[0], app1[1] = 0xff, 0xe1
	binary.BigEndian.PutUint16(app1[2:4], uint16(len(exif)+2))
	copy(app1[4:], exif)

	out := make([]byte, 0, 2+len(app1)+len(jpegBytes)-2)
	out = append(out, jpegBytes[:2]...)
	out = append(out, app1...)
	out = append(out, jpegBytes[2:]...)

	return out
}

func assertDominant(t *testing.T, img image.Image, x, y int, want string) {
	t.Helper()

	r, g, b, _ := img.At(x, y).RGBA()
	r, g, b = r>>8, g>>8, b>>8

	switch want {
	case "red":
		assert.Greater(t, r, g)
		assert.Greater(t, r, b)
	case "blue":
		assert.Greater(t, b, r)
		assert.Greater(t, b, g)
	default:
		t.Fatalf("unknown colour %q", want)
	}
}
