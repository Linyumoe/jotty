package media

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func solid(w, h int, c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestProcessStaticVariants(t *testing.T) {
	src := pngBytes(t, solid(1200, 800, color.RGBA{210, 80, 90, 255}))
	p, err := Process(src, MaxOriginalBytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"thumb", "medium", "full"} {
		b := p.Files[v]
		if len(b) == 0 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
			t.Fatalf("variant %s is not WebP", v)
		}
	}
	if p.Kind != KindStatic || p.Width != 1200 || p.Height != 800 {
		t.Fatalf("bad metadata: %+v", p)
	}
	if p.DominantColor != "#D2505A" {
		t.Fatalf("dominant color = %s", p.DominantColor)
	}
	if p.TotalBytes <= 0 {
		t.Fatal("empty quota accounting")
	}
}

func TestProcessGIFKeepsAnimation(t *testing.T) {
	pal := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.White, color.Black})
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			pal.SetColorIndex(x, y, uint8((x+y)%2))
		}
	}
	var b bytes.Buffer
	if err := gif.Encode(&b, pal, &gif.Options{NumColors: 2}); err != nil {
		t.Fatal(err)
	}
	p, err := Process(b.Bytes(), MaxOriginalBytes)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != KindGIF {
		t.Fatal("GIF not detected")
	}
	if len(p.Files["thumb"]) == 0 || len(p.Files["full.gif"]) == 0 {
		t.Fatal("missing GIF variants")
	}
	if _, ok := p.Files["medium"]; ok {
		t.Fatal("GIF must not have medium variant")
	}
	if _, ok := p.Files["full"]; ok {
		t.Fatal("GIF full must be .gif")
	}
}

func TestProcessAvatarCrop(t *testing.T) {
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, solid(400, 200, color.RGBA{20, 120, 200, 255}), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	files, err := ProcessAvatar(jb.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"thumb", "medium"} {
		if len(files[v]) < 12 || string(files[v][:4]) != "RIFF" {
			t.Fatalf("avatar %s is not WebP", v)
		}
	}
	if len(files["thumb"]) == 0 || len(files["medium"]) == 0 {
		t.Fatal("missing avatar variants")
	}
}

func TestRejectsInvalidInput(t *testing.T) {
	if _, err := Process([]byte("not an image"), MaxOriginalBytes); err == nil {
		t.Fatal("accepted non-image")
	}
	if _, err := Process(bytes.Repeat([]byte("x"), MaxOriginalBytes+1), MaxOriginalBytes); err == nil {
		t.Fatal("accepted oversized input")
	}
	if !ValidateKey("0123456789abcdef0123456789abcdef") || ValidateKey("../evil") {
		t.Fatal("key validation broken")
	}
	if !ValidateVariant("image", "thumb") || ValidateVariant("avatar", "full") {
		t.Fatal("variant validation broken")
	}
}

func TestWriteAndRemoveFiles(t *testing.T) {
	dir := t.TempDir()
	key := "0123456789abcdef0123456789abcdef"
	total, err := WriteFiles(dir, "uploads", key, map[string][]byte{"thumb.webp": []byte("t"), "full.webp": []byte("f")})
	if err != nil || total != 2 {
		t.Fatalf("write: %v total=%d", err, total)
	}
	f, info, err := Open(dir, "uploads", key, "thumb")
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 1 {
		t.Fatalf("stat size %d", info.Size())
	}
	_ = f.Close()
	if err := MoveDir(dir, "uploads", "private_uploads", key); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "private_uploads", key, "thumb.webp")); err != nil {
		t.Fatal("move failed")
	}
	if err := RemoveDir(dir, "private_uploads", key); err != nil {
		t.Fatal(err)
	}
}
