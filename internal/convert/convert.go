// Package convert 实现图片识别、按设备类型分类、缩放到目标尺寸、编码与体积控制。
package convert

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/disintegration/imaging"

	"image1080/internal/config"
)

// 支持的输入扩展名（自动识别）。
var InputExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".jpe": true, ".jfif": true,
	".webp": true, ".bmp": true, ".gif": true, ".tif": true, ".tiff": true,
	".tga": true, ".ico": true,
}

type FitMode string

const (
	FitCover   FitMode = "cover"
	FitContain FitMode = "contain"
	FitStretch FitMode = "stretch"
)

type FormatMode = config.FormatMode

const (
	FormatAuto = config.FormatAuto
	FormatJPG  = config.FormatJPG
	FormatPNG  = config.FormatPNG
)

type Result struct {
	Source  string
	Dest    string
	Bytes   int64
	Detail  string
	Profile config.Profile
	Err     error
}

// Job 描述一张待转换图片及其目标设备类型与输出路径。
type Job struct {
	Source  string
	Dest    string
	Profile config.Profile
	Size    config.Size
}

type Options struct {
	Fit          FitMode
	Format       FormatMode
	MaxBytes     int64
	JPEGQuality  int
	Background   color.RGBA
	SkipExisting bool
	Workers      int
}

// Discover 查找源目录下所有受支持图片；排除所有输出子目录中的文件。
func Discover(src string, outDirs []string, recursive bool) ([]string, error) {
	excluded := make(map[string]bool, len(outDirs))
	for _, d := range outDirs {
		abs, err := filepath.Abs(d)
		if err == nil {
			excluded[filepath.Clean(abs)] = true
		}
	}
	var files []string
	walk := func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !InputExts[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil
		}
		if excluded[filepath.Clean(filepath.Dir(abs))] {
			return nil
		}
		files = append(files, path)
		return nil
	}
	if recursive {
		if err := filepath.Walk(src, walk); err != nil {
			return nil, err
		}
	} else {
		entries, err := os.ReadDir(src)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			p := filepath.Join(src, e.Name())
			if info, err := os.Stat(p); err == nil {
				_ = walk(p, info, nil)
			}
		}
	}
	sort.Strings(files)
	return files, nil
}

// ClassifyFiles 读取每张图的宽高并按 profile 分类。
// profile 为 auto 时按宽高比自动分类；否则只保留匹配 profile 的图片（过滤其它设备类型）。
// 返回 jobs 与分类统计。
func ClassifyFiles(files []string, profile config.Profile, outRoot string, format FormatMode) ([]Job, map[config.Profile]int) {
	counts := map[config.Profile]int{}
	ext := ".png"
	if format == FormatJPG {
		ext = ".jpg"
	}

	// 按目标输出目录分组，先为 .png 源文件分配原名，避免同名 .jpg 抢用
	type item struct {
		src    string
		p      config.Profile
		base   string
		srcExt string
	}
	var items []item
	for _, src := range files {
		w, h, err := ImageSize(src)
		if err != nil {
			continue // 无法读取尺寸的图片在转换阶段报错
		}
		// 始终按原图宽高比自动分类，再按 profile 过滤：
		// auto 保留全部；指定类型时只保留实际属于该类型的图片。
		p := config.Classify(w, h)
		if profile != config.ProfileAuto && p != profile {
			continue
		}
		base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		items = append(items, item{src, p, base, strings.TrimPrefix(strings.ToLower(filepath.Ext(src)), ".")})
	}
	// 排序：先按目标目录，再让 .png 源文件优先（保留原名）
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].p != items[j].p {
			return config.ProfileSpecs[items[i].p].Dir < config.ProfileSpecs[items[j].p].Dir
		}
		iPNG := items[i].srcExt == "png"
		jPNG := items[j].srcExt == "png"
		if iPNG != jPNG {
			return iPNG
		}
		return items[i].src < items[j].src
	})

	used := map[string]bool{}
	var jobs []Job
	for _, it := range items {
		spec := config.ProfileSpecs[it.p]
		outDir := filepath.Join(outRoot, spec.Dir)
		name := it.base + ext
		if used[filepath.Join(spec.Dir, name)] {
			name = it.base + "_" + it.srcExt + ext
			for suffix := 2; used[filepath.Join(spec.Dir, name)]; suffix++ {
				name = fmt.Sprintf("%s_%s%d%s", it.base, it.srcExt, suffix, ext)
			}
		}
		key := filepath.Join(spec.Dir, name)
		used[key] = true
		counts[it.p]++
		jobs = append(jobs, Job{Source: it.src, Dest: filepath.Join(outDir, name), Profile: it.p, Size: spec.Size})
	}
	return jobs, counts
}

// ImageSize 只读取图片头部获取宽高，不解码整张图。
func ImageSize(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, fmt.Errorf("无法识别图片尺寸: %w", err)
	}
	return cfg.Width, cfg.Height, nil
}

// ProcessAll 并发处理全部任务，按输入顺序返回结果。
func ProcessAll(jobs []Job, opts Options) []Result {
	results := make([]Result, len(jobs))
	if len(jobs) == 0 {
		return results
	}
	workers := opts.Workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	ch := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				results[i] = ProcessOne(jobs[i], opts)
			}
		}()
	}
	for i := range jobs {
		ch <- i
	}
	close(ch)
	wg.Wait()
	return results
}

// ProcessOne 处理单张图片：解码 -> 适配尺寸 -> 编码压缩 -> 写盘。
func ProcessOne(job Job, opts Options) Result {
	r := Result{Source: job.Source, Dest: job.Dest, Profile: job.Profile}
	f, err := os.Open(job.Source)
	if err != nil {
		r.Err = err
		return r
	}
	img, err := decodeImage(f)
	_ = f.Close()
	if err != nil {
		r.Err = err
		return r
	}

	// auto 为旧配置兼容：现在统一输出 PNG。
	format := opts.Format
	if format == FormatAuto {
		format = FormatPNG
	}

	fitted := fit(img, job.Size, opts.Fit, opts.Background)
	var data []byte
	if format == FormatJPG {
		data, err = encodeJPEG(fitted, opts.MaxBytes, opts.JPEGQuality, opts.Background)
		r.Detail = "JPG"
	} else {
		data, err = encodePNG(fitted, opts.MaxBytes)
		r.Detail = "PNG"
	}
	if err != nil {
		r.Err = err
		return r
	}

	if opts.SkipExisting {
		if _, statErr := os.Stat(r.Dest); statErr == nil {
			r.Detail += " 跳过(已存在)"
			return r
		}
	}
	if err = os.WriteFile(r.Dest, data, 0o644); err != nil {
		r.Err = err
		return r
	}
	r.Bytes = int64(len(data))
	return r
}

func decodeImage(r io.Reader) (image.Image, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("无法识别图片: %w", err)
	}
	return img, nil
}

// fit 始终返回精确的 tw x th 图像。
func fit(img image.Image, size config.Size, mode FitMode, bg color.RGBA) *image.RGBA {
	tw, th := size.Width, size.Height
	bounds := img.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	switch mode {
	case FitStretch:
		resized := imaging.Resize(img, tw, th, imaging.Lanczos)
		out := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(out, out.Bounds(), resized, resized.Bounds().Min, draw.Src)
		return out
	case FitContain:
		scale := math.Min(float64(tw)/float64(sw), float64(th)/float64(sh))
		nw, nh := maxInt(1, round(float64(sw)*scale)), maxInt(1, round(float64(sh)*scale))
		resized := imaging.Resize(img, nw, nh, imaging.Lanczos)
		canvas := image.NewRGBA(image.Rect(0, 0, tw, th))
		// bg.A==0 时保持透明留边；否则填充指定颜色
		if bg.A > 0 {
			draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
		}
		off := image.Point{(tw - nw) / 2, (th - nh) / 2}
		draw.Draw(canvas, image.Rectangle{off, off.Add(image.Pt(nw, nh))}, resized, image.Point{}, draw.Over)
		return canvas
	default: // cover
		resized := imaging.Fill(img, tw, th, imaging.Center, imaging.Lanczos)
		out := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(out, out.Bounds(), resized, resized.Bounds().Min, draw.Src)
		return out
	}
}

// encodeJPEG 逐步降低质量直到满足体积上限；透明区域合成到 bg 指定的背景色。
func encodeJPEG(img image.Image, maxBytes int64, quality int, bg color.RGBA) ([]byte, error) {
	opaque := image.NewRGBA(img.Bounds())
	draw.Draw(opaque, opaque.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	draw.Draw(opaque, opaque.Bounds(), img, img.Bounds().Min, draw.Over)

	for q := quality; q >= 15; q -= 5 {
		data, err := encodeJPEGAtQuality(opaque, q)
		if err != nil {
			return nil, err
		}
		if int64(len(data)) <= maxBytes {
			return data, nil
		}
	}
	data, err := encodeJPEGAtQuality(opaque, 10)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("即使最低质量仍超过 %d 字节", maxBytes)
	}
	return data, nil
}

func encodeJPEGAtQuality(img image.Image, q int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func round(v float64) int { return int(math.Round(v)) }
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
