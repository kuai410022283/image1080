package config

import "math"

// Profile 表示目标设备类型。auto 表示按原图宽高比自动分类。
type Profile string

const (
	ProfileAuto    Profile = "auto"
	ProfileDesktop Profile = "desktop"
	ProfileTablet  Profile = "tablet"
	ProfileMobile  Profile = "mobile"
)

// Size 是目标像素尺寸。
type Size struct {
	Width  int
	Height int
}

// ProfileSpec 描述某设备类型的输出目录与目标尺寸。
type ProfileSpec struct {
	Profile Profile
	Dir     string
	Size    Size
}

// ProfileSpecs 是三种设备类型的固定规格。
var ProfileSpecs = map[Profile]ProfileSpec{
	ProfileDesktop: {ProfileDesktop, "desktop", Size{1920, 1080}},
	ProfileTablet:  {ProfileTablet, "tablet", Size{1600, 1200}},
	ProfileMobile:  {ProfileMobile, "mobile", Size{750, 1624}},
}

// AllProfiles 按固定顺序返回三种设备类型（不含 auto）。
func AllProfiles() []Profile {
	return []Profile{ProfileDesktop, ProfileTablet, ProfileMobile}
}

// 分类阈值：三种目标宽高比的对数中点。
// 用对数距离判断，比例缩放对称且数值稳定。
const (
	desktopTabletBoundary = 1.5396 // ln(1.7778) 与 ln(1.3333) 的中点
	tabletMobileBoundary  = 0.7847 // ln(1.3333) 与 ln(0.4618) 的中点
)

// Classify 根据原图宽高比判断其所属设备类型。
// 竖屏图（比例 < 0.785）归为手机；横屏图再按 4:3 / 16:9 区分平板与桌面。
// 这样桌面、平板处理时会自然过滤掉手机端尺寸的图片。
func Classify(w, h int) Profile {
	if w <= 0 || h <= 0 {
		return ProfileAuto
	}
	r := float64(w) / float64(h)
	switch {
	case r < tabletMobileBoundary:
		return ProfileMobile
	case r < desktopTabletBoundary:
		return ProfileTablet
	default:
		return ProfileDesktop
	}
}

// AspectDistance 返回原图宽高比与目标宽高比的对数距离，用于调试/排序。
func AspectDistance(w, h int, p Profile) float64 {
	spec, ok := ProfileSpecs[p]
	if !ok || w <= 0 || h <= 0 {
		return math.Inf(1)
	}
	target := math.Log(float64(spec.Size.Width) / float64(spec.Size.Height))
	actual := math.Log(float64(w) / float64(h))
	d := actual - target
	if d < 0 {
		d = -d
	}
	return d
}
