// Command image1080 把目录中的图片按设备类型转换为指定尺寸的 JPG/PNG。
package main

import (
	"errors"
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"image1080/internal/config"
	"image1080/internal/convert"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exeDir := filepath.Dir(exe)

	fs := flag.NewFlagSet("image1080", flag.ContinueOnError)
	fs.SetOutput(os.Stdout)

	cfgPath := fs.String("config", filepath.Join(exeDir, "config.json"), "配置文件路径（不存在时使用默认值）")
	showVer := fs.Bool("version", false, "显示版本")
	dir := fs.String("dir", "", "源目录（默认：exe 所在目录）")
	out := fs.String("out", "", "输出根目录（默认：源目录，图片进入 desktop/tablet/mobile 子目录）")
	profile := fs.String("profile", "", "设备类型: auto/desktop/tablet/mobile（默认 auto 自动识别）")
	fit := fs.String("fit", "", "缩放模式: cover/contain/stretch")
	format := fs.String("format", "", "输出格式: auto/jpg/png")
	maxMB := fs.Float64("max-mb", 0, "单张体积上限 MB")
	quality := fs.Int("quality", 0, "JPG 起始质量 1~100")
	bg := fs.String("bg", "", "背景色 RRGGBB/RRGGBBAA 或 R,G,B/R,G,B,A（默认透明）")
	recursive := fs.Bool("recursive", false, "递归处理子目录")
	skip := fs.Bool("skip-existing", false, "跳过已存在的输出文件")
	workers := fs.Int("workers", 0, "并发数（默认 CPU 核心数）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *showVer {
		fmt.Printf("image1080 %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return nil
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if *dir != "" {
		cfg.Dir = *dir
	}
	if *out != "" {
		cfg.Out = *out
	}
	if *profile != "" {
		cfg.Profile = config.Profile(*profile)
	}
	if *fit != "" {
		cfg.Fit = config.FitMode(*fit)
	}
	if *format != "" {
		cfg.Format = config.FormatMode(*format)
	}
	if *maxMB != 0 {
		cfg.MaxMB = *maxMB
	}
	if *quality != 0 {
		cfg.JPEGQuality = *quality
	}
	if *bg != "" {
		c, err := parseColor(*bg)
		if err != nil {
			return err
		}
		cfg.Background = c
	}
	if *recursive {
		cfg.Recursive = true
	}
	if *skip {
		cfg.SkipExisting = true
	}
	if *workers != 0 {
		cfg.Workers = *workers
	}
	cfg, err = cfg.Validate()
	if err != nil {
		return err
	}

	srcDir, outRoot, err := cfg.ResolveDirs(exeDir)
	if err != nil {
		return err
	}

	// 三种输出目录始终排除，避免重复处理。
	outDirs := make([]string, 0, 3)
	for _, p := range config.AllProfiles() {
		d := filepath.Join(outRoot, config.ProfileSpecs[p].Dir)
		outDirs = append(outDirs, d)
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("创建输出目录失败: %w", err)
		}
	}

	files, err := convert.Discover(srcDir, outDirs, cfg.Recursive)
	if err != nil {
		return err
	}
	jobs, counts := convert.ClassifyFiles(files, cfg.Profile, outRoot, cfg.Format)

	fmt.Println(strings.Repeat("=", 70))
	fmt.Printf("源目录  : %s\n", srcDir)
	fmt.Printf("输出根  : %s\n", outRoot)
	fmt.Printf("设备类型: %s   缩放: %s   格式: %s   上限: %.2fMB\n", cfg.Profile, cfg.Fit, cfg.Format, cfg.MaxMB)
	for _, p := range config.AllProfiles() {
		spec := config.ProfileSpecs[p]
		fmt.Printf("  %-8s %4dx%-4d -> %s\n", p, spec.Size.Width, spec.Size.Height, spec.Dir)
	}
	fmt.Printf("发现 %d 张图片，分类：", len(files))
	for _, p := range config.AllProfiles() {
		fmt.Printf("%s=%d  ", p, counts[p])
	}
	fmt.Println()
	fmt.Println(strings.Repeat("=", 70))

	opts := convert.Options{
		Fit:          convert.FitMode(cfg.Fit),
		Format:       convert.FormatMode(cfg.Format),
		MaxBytes:     int64(cfg.MaxMB * 1024 * 1024),
		JPEGQuality:  cfg.JPEGQuality,
		Background:   colorRGBA(cfg.Background),
		SkipExisting: cfg.SkipExisting,
		Workers:      cfg.Workers,
	}
	results := convert.ProcessAll(jobs, opts)

	ok, skipped, failed := 0, 0, 0
	for i, r := range results {
		switch {
		case r.Err != nil:
			failed++
			fmt.Printf("[%d/%d] 失败: %s (%v)\n", i+1, len(results), filepath.Base(r.Source), r.Err)
		case strings.Contains(r.Detail, "跳过"):
			skipped++
			fmt.Printf("[%d/%d] 跳过: %s\n", i+1, len(results), filepath.Base(r.Source))
		default:
			ok++
			fmt.Printf("[%d/%d] %-8s %s -> %s  %dx%d  %.2fMB  %s\n", i+1, len(results),
				r.Profile, filepath.Base(r.Source), filepath.Base(r.Dest),
				jobs[i].Size.Width, jobs[i].Size.Height, float64(r.Bytes)/(1024*1024), r.Detail)
		}
	}
	fmt.Println(strings.Repeat("-", 70))
	fmt.Printf("完成: 成功 %d，跳过 %d，失败 %d。\n", ok, skipped, failed)
	for _, p := range config.AllProfiles() {
		fmt.Printf("  %-8s -> %s\n", p, filepath.Join(outRoot, config.ProfileSpecs[p].Dir))
	}
	if failed > 0 {
		os.Exit(2)
	}
	return nil
}

func parseColor(s string) (config.RGB, error) {
	a := 255
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 8 {
		if rv, e1 := strconv.ParseUint(s[0:2], 16, 8); e1 == nil {
			if gv, e2 := strconv.ParseUint(s[2:4], 16, 8); e2 == nil {
				if bv, e3 := strconv.ParseUint(s[4:6], 16, 8); e3 == nil {
					if av, e4 := strconv.ParseUint(s[6:8], 16, 8); e4 == nil {
						return config.RGB{R: int(rv), G: int(gv), B: int(bv), A: int(av)}, nil
					}
				}
			}
		}
	}
	if len(s) == 6 {
		if rv, e1 := strconv.ParseUint(s[0:2], 16, 8); e1 == nil {
			if gv, e2 := strconv.ParseUint(s[2:4], 16, 8); e2 == nil {
				if bv, e3 := strconv.ParseUint(s[4:6], 16, 8); e3 == nil {
					return config.RGB{R: int(rv), G: int(gv), B: int(bv), A: a}, nil
				}
			}
		}
	}
	parts := strings.Split(s, ",")
	if len(parts) == 4 {
		if rv, e1 := strconv.Atoi(strings.TrimSpace(parts[0])); e1 == nil {
			if gv, e2 := strconv.Atoi(strings.TrimSpace(parts[1])); e2 == nil {
				if bv, e3 := strconv.Atoi(strings.TrimSpace(parts[2])); e3 == nil {
					if av, e4 := strconv.Atoi(strings.TrimSpace(parts[3])); e4 == nil {
						return config.RGB{R: rv, G: gv, B: bv, A: av}, nil
					}
				}
			}
		}
	}
	if len(parts) == 3 {
		if rv, e1 := strconv.Atoi(strings.TrimSpace(parts[0])); e1 == nil {
			if gv, e2 := strconv.Atoi(strings.TrimSpace(parts[1])); e2 == nil {
				if bv, e3 := strconv.Atoi(strings.TrimSpace(parts[2])); e3 == nil {
					return config.RGB{R: rv, G: gv, B: bv, A: a}, nil
				}
			}
		}
	}
	return config.RGB{}, fmt.Errorf("颜色格式应为 RRGGBB / RRGGBBAA / R,G,B / R,G,B,A，收到 %q", s)
}

func colorRGBA(c config.RGB) color.RGBA {
	return color.RGBA{R: uint8(c.R), G: uint8(c.G), B: uint8(c.B), A: uint8(c.A)}
}
