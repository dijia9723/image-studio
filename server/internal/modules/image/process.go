package image

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/HugoSmits86/nativewebp"
	_ "golang.org/x/image/webp"

	"image-studio/server/internal/shared/util"
)

var ErrUnsupportedFormat = errors.New("unsupported export format")

// ExportAsset 是处理后待导出的图片。
type ExportAsset struct {
	Data []byte
	Name string
	Ext  string
	MIME string
}

// Process 按目标格式处理图片，original 表示直接使用原文件。
func (s *Service) Process(ctx context.Context, id int64, format string, quality int) (ExportAsset, error) {
	item, err := s.Get(ctx, id)
	if err != nil {
		return ExportAsset{}, err
	}
	if !util.WithinDir(s.dir, item.Path) {
		return ExportAsset{}, os.ErrNotExist
	}
	name := item.FileName
	if name == "" {
		name = fmt.Sprintf("image-%d.%s", item.ID, item.Format)
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	target := normalizeFormat(format)
	if target == "" {
		return ExportAsset{}, ErrUnsupportedFormat
	}
	if target == "original" {
		data, err := os.ReadFile(item.Path)
		if err != nil {
			return ExportAsset{}, err
		}
		if ext == "" {
			ext = strings.ToLower(item.Format)
		}
		return ExportAsset{Data: data, Name: name, Ext: ext, MIME: mimeByExt(ext)}, nil
	}
	source, err := decodeFile(item.Path)
	if err != nil {
		return ExportAsset{}, err
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" {
		base = fmt.Sprintf("image-%d", item.ID)
	}
	return encodeExport(source, base, target, quality)
}

func encodeExport(source image.Image, base, target string, quality int) (ExportAsset, error) {
	var buf bytes.Buffer
	var ext string
	switch target {
	case "jpeg":
		if err := jpeg.Encode(&buf, flatten(source), &jpeg.Options{Quality: clampQuality(quality)}); err != nil {
			return ExportAsset{}, err
		}
		ext = "jpg"
	case "png":
		if err := png.Encode(&buf, source); err != nil {
			return ExportAsset{}, err
		}
		ext = "png"
	case "webp":
		if err := nativewebp.Encode(&buf, source, nil); err != nil {
			return ExportAsset{}, err
		}
		ext = "webp"
	default:
		return ExportAsset{}, ErrUnsupportedFormat
	}
	return ExportAsset{Data: buf.Bytes(), Name: base + "." + ext, Ext: ext, MIME: mimeByExt(ext)}, nil
}

func normalizeFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "original", "source", "auto":
		return "original"
	case "jpg", "jpeg":
		return "jpeg"
	case "png":
		return "png"
	case "webp":
		return "webp"
	default:
		return ""
	}
}

func decodeFile(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	source, _, err := image.Decode(file)
	return source, err
}

// flatten 把透明区域铺到白底上，避免 JPEG 导出出现黑底。
func flatten(source image.Image) image.Image {
	bounds := source.Bounds()
	target := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(target, target.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(target, target.Bounds(), source, bounds.Min, draw.Over)
	return target
}

func clampQuality(quality int) int {
	if quality < 1 {
		return 90
	}
	if quality > 100 {
		return 100
	}
	return quality
}

func mimeByExt(ext string) string {
	switch strings.ToLower(ext) {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "webp":
		return "image/webp"
	case "gif":
		return "image/gif"
	default:
		return "application/octet-stream"
	}
}
