package convert

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// encodePNG 先尝试无损压缩；若超限则量化为索引色 PNG（仍保持精确尺寸）。
func encodePNG(img image.Image, maxBytes int64) ([]byte, error) {
	data, err := encodePNGLossless(img)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) <= maxBytes {
		return data, nil
	}

	src := img
	if _, ok := src.(*image.Paletted); !ok {
		rgba := image.NewNRGBA(src.Bounds())
		draw.Draw(rgba, rgba.Bounds(), src, src.Bounds().Min, draw.Src)
		src = rgba
	}

	// 收集不透明像素的颜色直方图，用于构造代表性调色板
	hist := buildHistogram(src)
	for _, colors := range []int{256, 128, 64, 32, 16, 8, 4} {
		p := quantizeFromHistogram(src, hist, colors)
		out, err := encodePNGLossless(p)
		if err != nil {
			return nil, err
		}
		if int64(len(out)) <= maxBytes {
			return out, nil
		}
	}
	return nil, fmt.Errorf("即使量化到 4 色仍超过 %d 字节", maxBytes)
}

func encodePNGLossless(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := &png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// colorKey 把 RGBA 量化到 5-6-5 位空间作为直方图键。
type colorKey uint32

func keyOf(c color.Color) colorKey {
	r, g, b, a := c.RGBA()
	return colorKey(uint32(r>>11)<<10 | uint32(g>>10)<<5 | uint32(b>>11) | uint32(a>>15)<<15)
}

type colorBucket struct {
	key   colorKey
	count int
	sumR  uint64
	sumG  uint64
	sumB  uint64
}

func buildHistogram(img image.Image) []colorBucket {
	b := img.Bounds()
	counts := make(map[colorKey]*colorBucket)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.At(x, y)
			_, _, _, a := c.RGBA()
			if a < 0x8000 {
				continue // 透明像素用固定透明索引处理
			}
			k := keyOf(c)
			bucket := counts[k]
			if bucket == nil {
				bucket = &colorBucket{key: k}
				counts[k] = bucket
			}
			r, g, bb, _ := c.RGBA()
			bucket.count++
			bucket.sumR += uint64(r)
			bucket.sumG += uint64(g)
			bucket.sumB += uint64(bb)
		}
	}
	buckets := make([]colorBucket, 0, len(counts))
	for _, v := range counts {
		buckets = append(buckets, *v)
	}
	return buckets
}

// quantizeFromHistogram 用出现频率最高的颜色构造调色板，带 Floyd–Steinberg 误差扩散。
func quantizeFromHistogram(src image.Image, hist []colorBucket, colors int) *image.Paletted {
	if colors > 256 {
		colors = 256
	}
	bounds := src.Bounds()
	n := colors - 1 // 最后一个索引给透明
	if n < 1 {
		n = 1
	}

	// 按频次排序（高频颜色优先进入调色板）
	sortBuckets(hist)
	palette := make([]color.Color, 0, colors)
	for i := 0; i < n && i < len(hist); i++ {
		b := hist[i]
		cnt := uint64(b.count)
		palette = append(palette, color.NRGBA{
			R: uint8(b.sumR / cnt / 257),
			G: uint8(b.sumG / cnt / 257),
			B: uint8(b.sumB / cnt / 257),
			A: 255,
		})
	}
	transparentIdx := len(palette)
	palette = append(palette, color.NRGBA{A: 0})

	// 缓存调色板颜色的 RGBA 值以加速最近色查找
	palRGBA := make([][4]uint32, len(palette))
	for i, c := range palette {
		palRGBA[i][0], palRGBA[i][1], palRGBA[i][2], palRGBA[i][3] = c.RGBA()
	}

	out := image.NewPaletted(bounds, palette)
	// 在 NRGBA 浮点误差缓冲区上做误差扩散
	buf := image.NewNRGBA64(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := src.At(x, y).RGBA()
			buf.SetNRGBA64(x, y, color.NRGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)})
		}
	}

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := buf.NRGBA64At(x, y)
			r, g, b, a := c.R, c.G, c.B, c.A
			if a < 0x8000 {
				out.SetColorIndex(x, y, uint8(transparentIdx))
				continue
			}
			idx, pr, pg, pb := nearestPalette(r, g, b, palRGBA[:transparentIdx])
			out.SetColorIndex(x, y, uint8(idx))
			// Floyd–Steinberg 误差扩散
			er, eg, eb := int32(r)-int32(pr), int32(g)-int32(pg), int32(b)-int32(pb)
			diffuse(buf, x+1, y, er, eg, eb, 7)
			diffuse(buf, x-1, y+1, er, eg, eb, 3)
			diffuse(buf, x, y+1, er, eg, eb, 5)
			diffuse(buf, x+1, y+1, er, eg, eb, 1)
		}
	}
	return out
}

func diffuse(buf *image.NRGBA64, x, y int, er, eg, eb int32, weight int32) {
	b := buf.Bounds()
	if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
		return
	}
	c := buf.NRGBA64At(x, y)
	if c.A < 0x8000 {
		return
	}
	c.R = clamp16(int32(c.R) + er*weight/16)
	c.G = clamp16(int32(c.G) + eg*weight/16)
	c.B = clamp16(int32(c.B) + eb*weight/16)
	buf.SetNRGBA64(x, y, c)
}

func clamp16(v int32) uint16 {
	if v < 0 {
		return 0
	}
	if v > 0xffff {
		return 0xffff
	}
	return uint16(v)
}

func nearestPalette(r, g, b uint16, pal [][4]uint32) (idx int, pr, pg, pb uint32) {
	best := uint64(1<<64 - 1)
	for i, c := range pal {
		dr := int64(r) - int64(c[0]>>8)
		dg := int64(g) - int64(c[1]>>8)
		db := int64(b) - int64(c[2]>>8)
		dist := uint64(dr*dr + dg*dg + db*db)
		if dist < best {
			best, idx, pr, pg, pb = dist, i, c[0], c[1], c[2]
		}
	}
	return
}

func sortBuckets(b []colorBucket) {
	for i := 1; i < len(b); i++ {
		for j := i; j > 0 && b[j].count > b[j-1].count; j-- {
			b[j], b[j-1] = b[j-1], b[j]
		}
	}
}
