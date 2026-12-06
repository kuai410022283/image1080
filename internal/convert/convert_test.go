package convert

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"image1080/internal/config"
)

func TestFitProducesExactSizeForAllProfiles(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 123, 456))
	bg := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	for _, p := range config.AllProfiles() {
		size := config.ProfileSpecs[p].Size
		for _, mode := range []FitMode{FitCover, FitContain, FitStretch} {
			got := fit(src, size, mode, bg)
			if got.Bounds().Dx() != size.Width || got.Bounds().Dy() != size.Height {
				t.Errorf("fit %s/%s: got %v, want %dx%d", p, mode, got.Bounds(), size.Width, size.Height)
			}
		}
	}
}

func TestFitContainTransparent(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1000, 10))
	draw.Draw(src, src.Bounds(), &image.Uniform{C: color.RGBA{R: 255, A: 255}}, image.Point{}, draw.Src)
	size := config.ProfileSpecs[config.ProfileDesktop].Size
	got := fit(src, size, FitContain, color.RGBA{A: 0})
	if c := got.At(0, 0).(color.RGBA); c.A != 0 {
		t.Errorf("corner alpha = %d, want 0 (transparent)", c.A)
	}
}

func TestEncodeJPEGRespectsLimit(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 251), G: uint8(y % 241), B: uint8((x + y) % 233), A: 255})
		}
	}
	for _, limit := range []int64{5 * 1024 * 1024, 200 * 1024} {
		data, err := encodeJPEG(img, limit, 95, color.RGBA{})
		if err != nil {
			t.Fatalf("encodeJPEG limit=%d: %v", limit, err)
		}
		if int64(len(data)) > limit {
			t.Errorf("JPEG %d bytes exceeds limit %d", len(data), limit)
		}
	}
}

func TestEncodePNGRespectsLimit(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(x % 251), G: uint8(y % 241), B: uint8((x + y) % 233), A: 255})
		}
	}
	limit := int64(300 * 1024)
	data, err := encodePNG(img, limit)
	if err != nil {
		t.Fatalf("encodePNG: %v", err)
	}
	if int64(len(data)) > limit {
		t.Errorf("PNG %d bytes exceeds limit %d", len(data), limit)
	}
	parsed, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if parsed.Bounds().Dx() != 800 || parsed.Bounds().Dy() != 600 {
		t.Errorf("decoded size %v", parsed.Bounds())
	}
}

func TestDiscoverExcludesAllOutputDirs(t *testing.T) {
	dir := t.TempDir()
	dirs := []string{}
	for _, p := range config.AllProfiles() {
		d := filepath.Join(dir, config.ProfileSpecs[p].Dir)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, d)
		writeTestPNG(t, filepath.Join(d, "already_"+string(p)+".png"))
	}
	writeTestPNG(t, filepath.Join(dir, "in.png"))
	files, err := Discover(dir, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "in.png" {
		t.Fatalf("Discover returned %v, want only in.png", files)
	}
}

func TestProcessOneEndToEndAllProfiles(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "photo.png")
	writeTestPNG(t, src)

	for _, p := range config.AllProfiles() {
		spec := config.ProfileSpecs[p]
		dest := filepath.Join(dir, spec.Dir, "photo.png")
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			t.Fatal(err)
		}
		r := ProcessOne(Job{Source: src, Dest: dest, Profile: p, Size: spec.Size}, Options{
			Fit: FitContain, Format: FormatPNG,
			MaxBytes: 5 * 1024 * 1024, JPEGQuality: 95,
			Background: color.RGBA{}, Workers: 1,
		})
		if r.Err != nil {
			t.Fatalf("%s: %v", p, r.Err)
		}
		f, err := os.Open(r.Dest)
		if err != nil {
			t.Fatal(err)
		}
		img, format, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if format != "png" {
			t.Errorf("%s format = %s, want png", p, format)
		}
		if img.Bounds().Dx() != spec.Size.Width || img.Bounds().Dy() != spec.Size.Height {
			t.Errorf("%s size = %v, want %dx%d", p, img.Bounds(), spec.Size.Width, spec.Size.Height)
		}
	}
}

func TestClassifyFilesAutoAndFilter(t *testing.T) {
	dir := t.TempDir()
	writeSizedPNG(t, filepath.Join(dir, "wide.png"), 1600, 900)    // 桌面
	writeSizedPNG(t, filepath.Join(dir, "square.png"), 1000, 1000) // 平板
	writeSizedPNG(t, filepath.Join(dir, "tall.png"), 600, 1300)    // 手机
	files := []string{
		filepath.Join(dir, "wide.png"),
		filepath.Join(dir, "square.png"),
		filepath.Join(dir, "tall.png"),
	}

	jobsAuto, countsAuto := ClassifyFiles(files, config.ProfileAuto, dir, FormatPNG)
	if len(jobsAuto) != 3 || countsAuto[config.ProfileDesktop] != 1 || countsAuto[config.ProfileTablet] != 1 || countsAuto[config.ProfileMobile] != 1 {
		t.Fatalf("auto classify: jobs=%d counts=%v", len(jobsAuto), countsAuto)
	}
	for _, j := range jobsAuto {
		spec := config.ProfileSpecs[j.Profile]
		if j.Size != spec.Size {
			t.Errorf("job %s: size %v want %v", j.Source, j.Size, spec.Size)
		}
	}

	jobsMobile, counts := ClassifyFiles(files, config.ProfileMobile, dir, FormatPNG)
	if len(jobsMobile) != 1 || counts[config.ProfileMobile] != 1 {
		t.Fatalf("mobile filter: jobs=%d counts=%v", len(jobsMobile), counts)
	}
	if filepath.Base(jobsMobile[0].Source) != "tall.png" {
		t.Errorf("mobile filter selected %s, want tall.png", jobsMobile[0].Source)
	}
}

func writeTestPNG(t *testing.T, path string) { writeSizedPNG(t, path, 64, 48) }

func writeSizedPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 200, G: 100, B: 50, A: 255}}, image.Point{}, draw.Src)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
