package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/cache"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

const (
	// VariantThumb renders a 480px-wide JPEG thumbnail at quality 75.
	VariantThumb = "thumb"

	// VariantPreview renders a 1600px-wide JPEG preview at quality 82.
	VariantPreview = "preview"
)

type variantConfig struct {
	maxWidth int
	quality  int
}

var variantConfigs = map[string]variantConfig{
	VariantThumb:   {maxWidth: 480, quality: 75},
	VariantPreview: {maxWidth: 1600, quality: 82},
}

// RenderVariant generates (and caches for 12h) a resized, EXIF-oriented JPEG variant for m.
// Mirrors App\Actions\Media\RenderMediaVariant.
func RenderVariant(ctx context.Context, m medialibrary.Media, variant string) ([]byte, error) {
	cfg, ok := variantConfigs[variant]
	if !ok {
		variant = VariantThumb
		cfg = variantConfigs[VariantThumb]
	}

	key := fmt.Sprintf("media-variant:%s:%d:%d", variant, m.ID, m.Size)
	if cached, found, err := cache.Get[[]byte](ctx, key); err == nil && found && len(cached) > 0 {
		return cached, nil
	}

	disk := m.Disk
	if disk == "" {
		disk = PrivateDisk
	}
	raw, err := storage.From(ctx).Disk(disk).Get(ctx, m.OriginalPath)
	if err != nil || len(raw) == 0 {
		return nil, err
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil
	}

	if strings.EqualFold(m.MIMEType, "image/jpeg") {
		src = applyEXIFOrientation(src, exifOrientation(raw))
	}

	if src.Bounds().Dx() > cfg.maxWidth {
		src = scaleToWidth(src, cfg.maxWidth)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: cfg.quality}); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if len(out) == 0 {
		return nil, nil
	}

	_ = cache.Put(ctx, key, out, 12*time.Hour)
	return out, nil
}

// VariantResponse returns a cached JPEG variant response or falls back to streaming the original privately.
func VariantResponse(ctx context.Context, m medialibrary.Media, variant string) *web.Response {
	if _, ok := variantConfigs[variant]; !ok {
		variant = VariantThumb
	}

	rendered, err := RenderVariant(ctx, m, variant)
	if err == nil && len(rendered) > 0 {
		return web.Stream(func(w io.Writer) error {
			_, writeErr := w.Write(rendered)
			return writeErr
		}).
			WithHeader("Content-Type", "image/jpeg").
			WithHeader("Content-Disposition", fmt.Sprintf(`inline; filename="%s-%d.jpg"`, variant, m.ID)).
			WithHeader("Cache-Control", "private, max-age=3600").
			WithHeader("X-Content-Type-Options", "nosniff")
	}

	return StreamMedia(ctx, m, true)
}

func scaleToWidth(src image.Image, maxWidth int) image.Image {
	b := src.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= maxWidth || srcW <= 0 || srcH <= 0 {
		return src
	}

	dstW := maxWidth
	dstH := max(1, (srcH*dstW)/srcW)
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))

	for y := range dstH {
		sy := (float64(y)+0.5)*float64(srcH)/float64(dstH) - 0.5
		y0 := int(sy)
		if y0 < 0 {
			y0 = 0
		}
		y1 := min(srcH-1, y0+1)
		fy := sy - float64(y0)
		if fy < 0 {
			fy = 0
		}

		for x := range dstW {
			sx := (float64(x)+0.5)*float64(srcW)/float64(dstW) - 0.5
			x0 := int(sx)
			if x0 < 0 {
				x0 = 0
			}
			x1 := min(srcW-1, x0+1)
			fx := sx - float64(x0)
			if fx < 0 {
				fx = 0
			}

			r00, g00, b00, a00 := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()

			blend := func(c00, c10, c01, c11 uint32) uint8 {
				top := float64(c00)*(1-fx) + float64(c10)*fx
				bot := float64(c01)*(1-fx) + float64(c11)*fx
				val := (top*(1-fy) + bot*fy) / 257.0
				if val < 0 {
					return 0
				}
				if val > 255 {
					return 255
				}
				return uint8(val + 0.5)
			}

			dst.SetRGBA(x, y, color.RGBA{
				R: blend(r00, r10, r01, r11),
				G: blend(g00, g10, g01, g11),
				B: blend(b00, b10, b01, b11),
				A: blend(a00, a10, a01, a11),
			})
		}
	}

	return dst
}

func applyEXIFOrientation(src image.Image, orientation uint16) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	switch orientation {
	case 3: // Rotate 180
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(w-1-x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 6: // Rotate 90 CW
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(h-1-y, x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 8: // Rotate 90 CCW (270 CW)
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return src
	}
}

func exifOrientation(raw []byte) uint16 {
	if len(raw) < 12 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}

	pos := 2
	for pos+4 <= len(raw) {
		if raw[pos] != 0xFF {
			return 1
		}
		marker := raw[pos+1]
		pos += 2
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		if pos+2 > len(raw) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(raw) {
			return 1
		}
		if marker == 0xE1 && segLen >= 16 && string(raw[pos+2:pos+8]) == "Exif\x00\x00" {
			return parseTIFFOrientation(raw[pos+8 : pos+segLen])
		}
		pos += segLen
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) uint16 {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[0:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 0x002A {
		return 1
	}
	ifdOffset := int(order.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	entryCount := int(order.Uint16(tiff[ifdOffset : ifdOffset+2]))
	for i := range entryCount {
		entry := ifdOffset + 2 + i*12
		if entry+12 > len(tiff) {
			return 1
		}
		if order.Uint16(tiff[entry:entry+2]) == 0x0112 {
			return order.Uint16(tiff[entry+8 : entry+10])
		}
	}
	return 1
}
