// Package media implements the server-side image pipeline for Jotty M3:
// format/pixel validation, high-quality WebP variant generation (thumb/medium/
// full), dominant-colour extraction, animated-GIF handling, and square-cropped
// WebP avatars. Everything is pure Go (no cgo) so cross builds stay single-file.
package media

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"path/filepath"
	"sort"
	"strings"

	webpgo "github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
)

const (
	// MaxOriginalBytes is the per-image input cap (SPEC §3.6 / §9 #1).
	MaxOriginalBytes = 10 << 20
	// MaxAvatarBytes is the per-avatar input cap (SPEC §3.6 / §9 #14).
	MaxAvatarBytes = 5 << 20
	// MaxGIFBytes is the cap for keeping an animated GIF original.
	MaxGIFBytes = 5 << 20
	// MaxPixels is the decoded pixel budget (40 megapixels).
	MaxPixels = 40_000_000

	ThumbEdge  = 480
	MediumEdge = 1080
	FullEdge   = 2048

	AvatarThumb = 96
	AvatarMed   = 256
)

var (
	ErrTooLarge   = errors.New("media: input too large")
	ErrMaxPixels  = errors.New("media: image exceeds pixel limit")
	ErrFormat     = errors.New("media: unsupported image format")
	ErrDecode     = errors.New("media: cannot decode image")
	ErrBadVariant = errors.New("media: unknown variant")
)

// detectFormat identifies the real format by magic bytes, never by the
// client-supplied filename or Content-Type.
func detectFormat(data []byte) string {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "jpeg"
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "png"
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return "gif"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp"
	}
	return ""
}

// Kind is the detected image kind.
type Kind int

const (
	KindStatic Kind = iota
	KindGIF
)

// Processed holds the generated variants plus metadata for one uploaded image.
type Processed struct {
	// Files maps a variant name (thumb/medium/full or full.gif) to its bytes.
	Files map[string][]byte
	Kind  Kind
	// Mime is the sanitised input MIME (image/jpeg|image/png|image/webp|image/gif).
	Mime string
	// Width/Height are the original decoded dimensions.
	Width, Height int
	// DominantColor is a #RRGGBB placeholder derived from the image.
	DominantColor string
	// TotalBytes is the sum of all generated variant byte lengths (quota usage).
	TotalBytes int64
}

// Inspect validates and identifies an uploaded image without keeping EXIF.
func Inspect(data []byte, capBytes int64) (format string, w, h int, kind Kind, err error) {
	if capBytes <= 0 {
		capBytes = MaxOriginalBytes
	}
	if int64(len(data)) > capBytes {
		return "", 0, 0, 0, ErrTooLarge
	}
	f := detectFormat(data)
	if f == "" {
		return "", 0, 0, 0, ErrFormat
	}
	var cfg image.Config
	if f == "webp" {
		cfg, err = webpgo.DecodeConfig(bytes.NewReader(data))
	} else {
		cfg, _, err = image.DecodeConfig(bytes.NewReader(data))
	}
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("%w: %v", ErrDecode, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return "", 0, 0, 0, ErrMaxPixels
	}
	kind = KindStatic
	if f == "gif" {
		kind = KindGIF
	}
	return f, cfg.Width, cfg.Height, kind, nil
}

// Process decodes, resizes and encodes one uploaded image. JPEG/PNG/WebP are
// re-encoded to WebP at three edges; GIF keeps the dynamic original as
// full.gif plus a static WebP thumb (no medium/full WebP), per SPEC §3.6.
func Process(data []byte, capBytes int64) (*Processed, error) {
	format, w, h, kind, err := Inspect(data, capBytes)
	if err != nil {
		return nil, err
	}
	decoded, err := decodeImage(data, format)
	if err != nil {
		return nil, err
	}
	p := &Processed{Kind: kind, Mime: "image/" + format, Width: w, Height: h, Files: map[string][]byte{}}
	p.DominantColor = dominantColor(decoded)

	if kind == KindGIF {
		if int64(len(data)) > MaxGIFBytes {
			return nil, ErrTooLarge
		}
		// Static thumbnail from the first frame; keep dynamic bytes untouched.
		p.Files["thumb"] = encodeWebP(resize(decoded, ThumbEdge), 72)
		p.Files["full.gif"] = append([]byte(nil), data...)
	} else {
		// Never upscale: a small image keeps its natural size in each tier.
		p.Files["thumb"] = encodeWebP(resize(decoded, ThumbEdge), 72)
		p.Files["medium"] = encodeWebP(resize(decoded, MediumEdge), 78)
		p.Files["full"] = encodeWebP(resize(decoded, FullEdge), 80)
	}
	for _, b := range p.Files {
		p.TotalBytes += int64(len(b))
	}
	return p, nil
}

// ProcessAvatar centre-crops the input to a square and emits 96/256 WebP only
// (the original is never written). GIF uses its first frame.
func ProcessAvatar(data []byte) (files map[string][]byte, err error) {
	format, _, _, _, err := Inspect(data, MaxAvatarBytes)
	if err != nil {
		return nil, err
	}
	src, err := decodeImage(data, format)
	if err != nil {
		return nil, err
	}
	square := centreCrop(src)
	files = map[string][]byte{
		"thumb":  encodeWebP(resize(square, AvatarThumb), 80),
		"medium": encodeWebP(resize(square, AvatarMed), 80),
	}
	return files, nil
}

func decodeImage(data []byte, format string) (image.Image, error) {
	switch format {
	case "jpeg":
		return jpeg.Decode(bytes.NewReader(data))
	case "png":
		return png.Decode(bytes.NewReader(data))
	case "gif":
		return gif.Decode(bytes.NewReader(data))
	case "webp":
		return webpgo.Decode(bytes.NewReader(data), webpgo.Options{AutoRotate: true})
	default:
		return nil, ErrFormat
	}
}

// resize scales the long edge down to at most edge; small images are unchanged.
func resize(src image.Image, edge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	long := w
	if h > long {
		long = h
	}
	if long <= edge {
		return src
	}
	nw := int(math.Round(float64(w) * float64(edge) / float64(long)))
	nh := int(math.Round(float64(h) * float64(edge) / float64(long)))
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func centreCrop(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	side := w
	if h < side {
		side = h
	}
	if side <= 0 {
		return src
	}
	x0 := b.Min.X + (w-side)/2
	y0 := b.Min.Y + (h-side)/2
	return src.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(image.Rect(x0, y0, x0+side, y0+side))
}

func encodeWebP(img image.Image, quality int) []byte {
	var buf bytes.Buffer
	// Re-encoding through RGBA strips EXIF and any embedded metadata.
	rgba := image.NewRGBA(img.Bounds())
	xdraw.CatmullRom.Scale(rgba, rgba.Bounds(), img, img.Bounds(), draw.Src, nil)
	if err := webpgo.Encode(&buf, rgba, webpgo.Options{Quality: quality, Method: 4}); err != nil {
		return nil
	}
	return buf.Bytes()
}

// dominantColor buckets the image into a small palette and returns the most
// common bucket's average as #RRGGBB, used as the loading placeholder.
func dominantColor(img image.Image) string {
	b := img.Bounds()
	type bucket struct{ r, g, b, n int64 }
	counts := map[[3]int]*bucket{}
	stepX := b.Dx() / 24
	if stepX < 1 {
		stepX = 1
	}
	stepY := b.Dy() / 24
	if stepY < 1 {
		stepY = 1
	}
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r, g, bl, _ := img.At(x, y).RGBA()
			r8, g8, b8 := uint8(r>>8), uint8(g>>8), uint8(bl>>8)
			key := [3]int{int(r8 >> 4), int(g8 >> 4), int(b8 >> 4)}
			bk := counts[key]
			if bk == nil {
				bk = &bucket{}
				counts[key] = bk
			}
			bk.r += int64(r8)
			bk.g += int64(g8)
			bk.b += int64(b8)
			bk.n++
		}
	}
	if len(counts) == 0 {
		return "#6750A4"
	}
	keys := make([][3]int, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return counts[keys[i]].n > counts[keys[j]].n })
	top := counts[keys[0]]
	if top.n == 0 {
		return "#6750A4"
	}
	return fmt.Sprintf("#%02X%02X%02X", uint8(top.r/top.n), uint8(top.g/top.n), uint8(top.b/top.n))
}

// ValidateKey accepts only 32-hex base keys used in media paths.
func ValidateKey(key string) bool {
	if len(key) != 32 {
		return false
	}
	for _, c := range key {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ValidateVariant restricts on-disk paths to the documented variant set.
func ValidateVariant(kind, variant string) bool {
	switch kind {
	case "image":
		return variant == "thumb" || variant == "medium" || variant == "full" || variant == "full.gif"
	case "avatar":
		return variant == "thumb" || variant == "medium"
	}
	return false
}

// VariantFile returns the on-disk file name for a variant.
func VariantFile(variant string) string {
	if variant == "full.gif" {
		return "full.gif"
	}
	return variant + ".webp"
}

// SafeName rejects path separators in any segment used to build a media path.
func SafeName(s string) bool {
	return s != "" && !strings.ContainsAny(s, `/\\`) && s != "." && s != ".." && filepath.Base(s) == s
}

// ContentType maps a variant to its HTTP content type.
func ContentType(variant string) string {
	if variant == "full.gif" {
		return "image/gif"
	}
	return "image/webp"
}
