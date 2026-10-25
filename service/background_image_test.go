// @muw-owned
package service

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func solidImage(c color.NRGBA, w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// 纯红：色相 0；纯绿：120；纯蓝：240。
func TestExtractHueFromImagePrimaryColors(t *testing.T) {
	tests := []struct {
		name string
		c    color.NRGBA
		want int
	}{
		{"red", color.NRGBA{R: 255, A: 255}, 0},
		{"green", color.NRGBA{G: 255, A: 255}, 120},
		{"blue", color.NRGBA{B: 255, A: 255}, 240},
	}
	for _, tc := range tests {
		got := ExtractHueFromImage(solidImage(tc.c, 16, 16))
		if got < 0 {
			t.Fatalf("%s: expected a hue, got %d", tc.name, got)
		}
		diff := got - tc.want
		if diff < 0 {
			diff = -diff
		}
		if diff > 2 && diff < 358 {
			t.Fatalf("%s: hue %d, want ~%d", tc.name, got, tc.want)
		}
	}
}

// 纯灰取不到颜色：返回 -1，让前端回落预设色相。
func TestExtractHueFromImageGrayReturnsMinusOne(t *testing.T) {
	assert.Equal(t, -1, ExtractHueFromImage(solidImage(color.NRGBA{R: 128, G: 128, B: 128, A: 255}, 16, 16)))
	assert.Equal(t, -1, ExtractHueFromImage(solidImage(color.NRGBA{A: 255}, 8, 8)))
}

// 站内路径：不搬文件，只校验存在性并算色相。
func TestLocalizeBackgroundImageKeepsLocalPath(t *testing.T) {
	dir := t.TempDir()
	original := common.UploadDir
	common.UploadDir = dir
	t.Cleanup(func() { common.UploadDir = original })

	require.NoError(t, os.MkdirAll(filepath.Join(dir, "images"), 0o755))
	img := solidImage(color.NRGBA{R: 255, A: 255}, 8, 8)
	writePNG(t, filepath.Join(dir, "images", "local.png"), img)

	gotURL, hue, err := LocalizeBackgroundImage("/uploads/images/local.png", 1)
	require.NoError(t, err)
	assert.Equal(t, "/uploads/images/local.png", gotURL)
	assert.Equal(t, 0, hue)
}

func TestLocalizeBackgroundImageRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	original := common.UploadDir
	common.UploadDir = dir
	t.Cleanup(func() { common.UploadDir = original })

	_, _, err := LocalizeBackgroundImage("/uploads/../secret.png", 1)
	require.Error(t, err)

	_, _, err = LocalizeBackgroundImage("file:///etc/passwd", 1)
	require.Error(t, err)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	require.NoError(t, err)
	defer f.Close()
	require.NoError(t, png.Encode(f, img))
}
