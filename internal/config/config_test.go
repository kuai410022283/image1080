package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxMB != 5 || cfg.Fit != FitContain || cfg.Format != FormatPNG || cfg.Profile != ProfileAuto {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadValidOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"fit":"contain","format":"jpg","max_mb":2.5,"background":{"r":255,"g":255,"b":0,"a":255},"recursive":true}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Fit != FitContain || cfg.Format != FormatJPG || cfg.MaxMB != 2.5 || !cfg.Recursive {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.Background.R != 255 || cfg.Background.B != 0 || cfg.Background.A != 255 {
		t.Fatalf("background not loaded: %+v", cfg.Background)
	}
}

func TestValidateRejectsInvalid(t *testing.T) {
	c := Default()
	c.MaxMB = -1
	if _, err := c.Validate(); err == nil {
		t.Fatal("expected error for negative max_mb")
	}
	c = Default()
	c.JPEGQuality = 101
	if _, err := c.Validate(); err == nil {
		t.Fatal("expected error for jpeg_quality > 100")
	}
}

func TestResolveDirsDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	src, out, err := cfg.ResolveDirs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if src != dir || out != dir {
		t.Fatalf("src=%s out=%s", src, out)
	}
}
