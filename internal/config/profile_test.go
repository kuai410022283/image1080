package config

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		w, h int
		want Profile
	}{
		{1920, 1080, ProfileDesktop},
		{1850, 914, ProfileDesktop}, // 用户现有横图
		{2560, 1440, ProfileDesktop},
		{1600, 1200, ProfileTablet},
		{1024, 768, ProfileTablet},
		{750, 1624, ProfileMobile},
		{1080, 1920, ProfileMobile},
		{1170, 2532, ProfileMobile},
		{500, 500, ProfileTablet}, // 接近方形归平板
	}
	for _, c := range cases {
		got := Classify(c.w, c.h)
		if got != c.want {
			t.Errorf("Classify(%d,%d) = %s, want %s", c.w, c.h, got, c.want)
		}
	}
}

func TestProfileSpecs(t *testing.T) {
	expected := map[Profile]Size{
		ProfileDesktop: {1920, 1080},
		ProfileTablet:  {1600, 1200},
		ProfileMobile:  {750, 1624},
	}
	for p, want := range expected {
		spec, ok := ProfileSpecs[p]
		if !ok {
			t.Fatalf("missing spec for %s", p)
		}
		if spec.Size != want || spec.Profile != p {
			t.Errorf("spec %s = %+v, want size %v", p, spec, want)
		}
	}
}

func TestAspectDistanceNearest(t *testing.T) {
	// 16:9 图与 desktop 的距离应小于与 tablet 的距离
	dDesktop := AspectDistance(1920, 1080, ProfileDesktop)
	dTablet := AspectDistance(1920, 1080, ProfileTablet)
	if !(dDesktop < dTablet) {
		t.Errorf("desktop distance %f should be < tablet distance %f", dDesktop, dTablet)
	}
}
