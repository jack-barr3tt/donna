package media

import (
	"encoding/binary"
	"image"
	"image/color"
)

func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return 1
	}

	i := 2
	for i+4 <= len(raw) {
		if raw[i] != 0xff {
			return 1
		}

		marker := raw[i+1]
		if marker == 0xda || marker == 0xd9 {
			return 1
		}

		size := int(binary.BigEndian.Uint16(raw[i+2 : i+4]))
		if size < 2 || i+2+size > len(raw) {
			return 1
		}

		if marker == 0xe1 {
			if orient := exifOrientation(raw[i+4 : i+2+size]); orient != 0 {
				return orient
			}
		}

		i += 2 + size
	}

	return 1
}

func exifOrientation(payload []byte) int {
	if len(payload) < 14 || string(payload[:4]) != "Exif" {
		return 0
	}

	tiff := payload[6:]
	if len(tiff) < 8 {
		return 0
	}

	var order binary.ByteOrder

	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}

	if order.Uint16(tiff[2:4]) != 42 {
		return 0
	}

	offset := int(order.Uint32(tiff[4:8]))
	if offset < 0 || offset+2 > len(tiff) {
		return 0
	}

	count := int(order.Uint16(tiff[offset : offset+2]))
	offset += 2

	for i := 0; i < count; i++ {
		entry := offset + i*12
		if entry+12 > len(tiff) {
			return 0
		}

		tag := order.Uint16(tiff[entry : entry+2])
		if tag != 0x0112 {
			continue
		}

		typ := order.Uint16(tiff[entry+2 : entry+4])

		n := order.Uint32(tiff[entry+4 : entry+8])
		if typ != 3 || n < 1 {
			return 0
		}

		return int(order.Uint16(tiff[entry+8 : entry+10]))
	}

	return 0
}

func applyOrientation(img image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return img
	}

	src := toRGBA(img)
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	var dst *image.RGBA

	switch orientation {
	case 2, 3, 4:
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	default:
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.RGBAAt(b.Min.X+x, b.Min.Y+y)
			dx, dy := orientedPoint(x, y, w, h, orientation)
			dst.SetRGBA(dx, dy, c)
		}
	}

	return dst
}

func orientedPoint(x, y, w, h, orientation int) (int, int) {
	switch orientation {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return h - 1 - y, x
	case 7:
		return h - 1 - y, w - 1 - x
	case 8:
		return y, w - 1 - x
	default:
		return x, y
	}
}

func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}

	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))

	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)))
		}
	}

	return dst
}
