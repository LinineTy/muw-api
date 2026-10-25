// @muw-owned
package service

import (
	"image"
	"image/color"
	"math"
)

// 与前端 web-next/src/lib/glass-accent-hue.ts 保持同一套算法：只取「色相」，
// 丢掉近灰、近黑近白的像素，按「彩度 × 中明度偏好」加权做环形均值。
// 前端之所以要这份服务端实现：跨域外链壁纸的像素读不到（画布被污染），
// 而服务端拉回来落地后就能算，管理页保存时顺带存下色相，前端直接读，
// 既不会先闪一下默认蓝，也省掉浏览器里的取色开销。
const (
	hueSampleSize   = 64
	hueMinChroma    = 24.0 // 0~255 的 max-min
	hueMinLightness = 0.12
	hueMaxLightness = 0.92
)

// ExtractHueFromImage 返回图片主色相（0~359）；纯灰/纯黑白等取不到颜色时返回 -1。
func ExtractHueFromImage(img image.Image) int {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width == 0 || height == 0 {
		return -1
	}

	var sumX, sumY, totalWeight float64
	for gy := 0; gy < hueSampleSize; gy++ {
		for gx := 0; gx < hueSampleSize; gx++ {
			sx := bounds.Min.X + (gx*width+hueSampleSize/2)/hueSampleSize
			sy := bounds.Min.Y + (gy*height+hueSampleSize/2)/hueSampleSize
			if sx >= bounds.Max.X {
				sx = bounds.Max.X - 1
			}
			if sy >= bounds.Max.Y {
				sy = bounds.Max.Y - 1
			}
			c := color.NRGBAModel.Convert(img.At(sx, sy)).(color.NRGBA)
			if c.A < 128 {
				continue
			}
			r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
			maxC := math.Max(r, math.Max(g, b))
			minC := math.Min(r, math.Min(g, b))
			chroma := (maxC - minC) * 255
			if chroma < hueMinChroma {
				continue
			}
			lightness := (maxC + minC) / 2
			if lightness < hueMinLightness || lightness > hueMaxLightness {
				continue
			}
			hue := hueFromRGB(maxC, minC, r, g, b)
			midTone := 1 - math.Abs(lightness-0.5)*1.4
			weight := chroma * math.Max(0.05, midTone)
			rad := hue * math.Pi / 180
			sumX += math.Cos(rad) * weight
			sumY += math.Sin(rad) * weight
			totalWeight += weight
		}
	}

	if totalWeight <= 0 {
		return -1
	}
	hue := math.Atan2(sumY, sumX) * 180 / math.Pi
	if hue < 0 {
		hue += 360
	}
	return int(math.Round(hue)) % 360
}

func hueFromRGB(maxC, minC, r, g, b float64) float64 {
	delta := maxC - minC
	var hue float64
	switch maxC {
	case r:
		hue = math.Mod((g-b)/delta, 6)
	case g:
		hue = (b-r)/delta + 2
	default:
		hue = (r-g)/delta + 4
	}
	hue *= 60
	if hue < 0 {
		hue += 360
	}
	return hue
}
