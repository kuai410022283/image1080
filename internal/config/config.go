package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// FitMode 决定图片如何适配 1920x1080 画布。
type FitMode string

const (
	FitCover   FitMode = "cover"   // 等比缩放后居中裁剪填满；不变形、无留边
	FitContain FitMode = "contain" // 等比缩放后居中留边；完整显示、不变形（默认）
	FitStretch FitMode = "stretch" // 直接拉伸铺满；可能变形
)

// FormatMode 决定输出格式。
type FormatMode string

const (
	FormatAuto FormatMode = "auto" // 保留：兼容旧配置；默认已改为 PNG
	FormatJPG  FormatMode = "jpg"
	FormatPNG  FormatMode = "png" // 默认：支持透明留边
)

// RGBA 是 0~255 范围的颜色；A=0 表示透明。
type RGB struct {
	R int `json:"r"`
	G int `json:"g"`
	B int `json:"b"`
	A int `json:"a"`
}

// Config 是完整的运行配置。
type Config struct {
	Dir          string     `json:"dir"`           // 源目录；空表示可执行文件所在目录
	Out          string     `json:"out"`           // 输出根目录；空表示 源目录
	Profile      Profile    `json:"profile"`       // auto/desktop/tablet/mobile，默认 auto
	Fit          FitMode    `json:"fit"`           // cover / contain / stretch
	Format       FormatMode `json:"format"`        // auto / jpg / png
	MaxMB        float64    `json:"max_mb"`        // 单张体积上限（MB）
	JPEGQuality  int        `json:"jpeg_quality"`  // JPG 起始质量 1~100，超限会自动下调
	Background   RGB        `json:"background"`    // contain 留边色 / JPG 透明背景色
	Recursive    bool       `json:"recursive"`     // 是否递归子目录
	SkipExisting bool       `json:"skip_existing"` // 已存在同名输出文件时跳过
	Workers      int        `json:"workers"`       // 并发数；<=0 表示 CPU 核心数
}

// Default 返回推荐默认值。
func Default() Config {
	return Config{
		Profile:     ProfileAuto,
		Fit:         FitContain,
		Format:      FormatPNG,
		MaxMB:       5,
		JPEGQuality: 95,
		Background:  RGB{0, 0, 0, 0}, // 透明留边
		Workers:     runtime.NumCPU(),
	}
}

// Validate 检查配置是否合法并返回规范化后的副本。
func (c Config) Validate() (Config, error) {
	switch c.Profile {
	case ProfileAuto, ProfileDesktop, ProfileTablet, ProfileMobile:
	default:
		return c, fmt.Errorf("无效的 profile: %q（可选 auto/desktop/tablet/mobile）", c.Profile)
	}
	switch c.Fit {
	case FitCover, FitContain, FitStretch:
	default:
		return c, fmt.Errorf("无效的 fit: %q（可选 cover/contain/stretch）", c.Fit)
	}
	switch c.Format {
	case FormatAuto, FormatJPG, FormatPNG:
	default:
		return c, fmt.Errorf("无效的 format: %q（可选 auto/jpg/png）", c.Format)
	}
	if c.MaxMB <= 0 || c.MaxMB > 100 {
		return c, fmt.Errorf("max_mb 必须在 (0, 100] 之间，当前为 %v", c.MaxMB)
	}
	if c.JPEGQuality < 1 || c.JPEGQuality > 100 {
		return c, fmt.Errorf("jpeg_quality 必须在 1~100 之间，当前为 %d", c.JPEGQuality)
	}
	if !validByte(c.Background.R) || !validByte(c.Background.G) || !validByte(c.Background.B) || !validByte(c.Background.A) {
		return c, fmt.Errorf("background 各通道必须在 0~255 之间")
	}
	if c.Workers <= 0 {
		c.Workers = runtime.NumCPU()
	}
	return c, nil
}

func validByte(v int) bool { return v >= 0 && v <= 255 }

// Load 从 config.json 读取配置；文件不存在时返回默认配置。
// 只设置文件中显式出现的字段，因此命令行参数可以覆盖配置文件。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("读取配置失败: %w", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg, fmt.Errorf("配置文件不是合法 JSON: %w", err)
	}
	allowed := map[string]bool{
		"dir": true, "out": true, "profile": true, "fit": true, "format": true, "max_mb": true,
		"jpeg_quality": true, "background": true, "recursive": true,
		"skip_existing": true, "workers": true,
	}
	for k := range raw {
		if !allowed[k] {
			return cfg, fmt.Errorf("配置文件含未知字段 %q", k)
		}
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("配置字段类型错误: %w", err)
	}
	return cfg.Validate()
}

// ResolveDirs 确定最终的源目录与输出目录。
func (c Config) ResolveDirs(exeDir string) (src, out string, err error) {
	src = c.Dir
	if strings.TrimSpace(src) == "" {
		src = exeDir
	}
	src, err = filepath.Abs(src)
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", "", fmt.Errorf("源目录不可用: %w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("源路径不是目录: %s", src)
	}

	out = c.Out
	if strings.TrimSpace(out) == "" {
		out = src // 输出根目录为源目录，具体图片进入 desktop/tablet/mobile 子目录
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return "", "", err
	}
	return src, out, nil
}
