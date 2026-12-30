// Package media procesa, valida, redimensiona y recomprime imágenes de marca en Go stdlib puro (ADR 0009).
package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"

	appbusiness "cupones-app/internal/application/business"
	domainbusiness "cupones-app/internal/domain/business"
)

const (
	// MaxImageUploadBytes es el tamaño máximo aceptado en crudo antes de decodificar (2 MiB).
	MaxImageUploadBytes = 2 << 20
	// MaxImageDimension es el máximo ancho o alto permitido anti-decompression bomb.
	MaxImageDimension = 4096
	// MaxImagePixels es el máximo total de píxeles permitido (16 MP).
	MaxImagePixels int64 = 16_000_000

	maxLogoSize   = 660
	maxHeroWidth  = 1032
	maxHeroHeight = 336

	logoJPEGQuality = 82
	heroJPEGQuality = 80
	maxConcurrency  = 2
)

// Processor valida, elimina EXIF, recorta, redimensiona bilinealmente y recomprime imágenes en memoria.
type Processor struct {
	sem chan struct{}
}

// NewProcessor construye un procesador de imágenes con semáforo anti-OOM (máx. 2 concurrentes).
func NewProcessor() *Processor {
	return &Processor{
		sem: make(chan struct{}, maxConcurrency),
	}
}

// Process valida magic bytes, dimensiones y genera una imagen optimizada sin EXIF ni payloads poliglotas.
func (p *Processor) Process(ctx context.Context, kind domainbusiness.AssetKind, raw []byte, bgHex string) (appbusiness.ProcessedImage, error) {
	if len(raw) == 0 {
		return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
	}
	if len(raw) > MaxImageUploadBytes {
		return appbusiness.ProcessedImage{}, appbusiness.ErrImageTooLarge
	}

	// Adquirir slot del semáforo respetando cancelación del contexto (ADR 0009).
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-ctx.Done():
		return appbusiness.ProcessedImage{}, ctx.Err()
	}

	// 1. Validar cabecera y dimensiones ANTES de decodificar píxeles (anti-decompression bomb).
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
	}
	if format != "jpeg" && format != "png" {
		return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension ||
		int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
		return appbusiness.ProcessedImage{}, appbusiness.ErrImageDimensionsExceeded
	}

	// 2. Decodificar píxeles completos (descarta EXIF/GPS/comentarios/poliglotas).
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
	}

	switch kind {
	case domainbusiness.AssetLogo:
		return processLogo(src)
	case domainbusiness.AssetHero:
		return processHero(src, parseBGColor(bgHex))
	default:
		return appbusiness.ProcessedImage{}, domainbusiness.ErrInvalidAssetKind
	}
}

func processLogo(src image.Image) (appbusiness.ProcessedImage, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	side := w
	if h < side {
		side = h
	}
	cropX := b.Min.X + (w-side)/2
	cropY := b.Min.Y + (h-side)/2
	cropRect := image.Rect(cropX, cropY, cropX+side, cropY+side)

	// Sin upscaling: solo reducir si supera 660x660.
	target := side
	if target > maxLogoSize {
		target = maxLogoSize
	}
	dst := resampleBilinear(src, cropRect, target, target)

	if hasTransparency(dst) {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, dst); err != nil {
			return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
		}
		return appbusiness.ProcessedImage{
			Data:        buf.Bytes(),
			ContentType: "image/png",
			Extension:   "png",
		}, nil
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: logoJPEGQuality}); err != nil {
		return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
	}
	return appbusiness.ProcessedImage{
		Data:        buf.Bytes(),
		ContentType: "image/jpeg",
		Extension:   "jpg",
	}, nil
}

func processHero(src image.Image, bg color.RGBA) (appbusiness.ProcessedImage, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	// Recorte centrado a relación oficial de Google Wallet Hero (1032:336 = 3.0714:1).
	const targetRatio = float64(maxHeroWidth) / float64(maxHeroHeight)
	srcRatio := float64(w) / float64(h)

	var cropW, cropH int
	if srcRatio > targetRatio {
		cropH = h
		cropW = int(math.Round(float64(h) * targetRatio))
		if cropW > w {
			cropW = w
		}
	} else {
		cropW = w
		cropH = int(math.Round(float64(w) / targetRatio))
		if cropH > h {
			cropH = h
		}
	}
	if cropW < 1 {
		cropW = 1
	}
	if cropH < 1 {
		cropH = 1
	}
	cropX := b.Min.X + (w-cropW)/2
	cropY := b.Min.Y + (h-cropH)/2
	cropRect := image.Rect(cropX, cropY, cropX+cropW, cropY+cropH)

	// Sin upscaling agresivo: escalar hacia abajo a 1032x336 si supera las dimensiones máximas.
	dstW, dstH := cropW, cropH
	if dstW > maxHeroWidth || dstH > maxHeroHeight {
		dstW = maxHeroWidth
		dstH = maxHeroHeight
	}

	dst := resampleBilinear(src, cropRect, dstW, dstH)
	flattened := flattenOnBackground(dst, bg)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flattened, &jpeg.Options{Quality: heroJPEGQuality}); err != nil {
		return appbusiness.ProcessedImage{}, appbusiness.ErrInvalidImage
	}
	return appbusiness.ProcessedImage{
		Data:        buf.Bytes(),
		ContentType: "image/jpeg",
		Extension:   "jpg",
	}, nil
}

// resampleBilinear realiza un reescalado bilineal limpio en Go stdlib puro (sin CGO ni deps externas).
func resampleBilinear(src image.Image, srcRect image.Rectangle, dstW, dstH int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	srcW := srcRect.Dx()
	srcH := srcRect.Dy()

	// Preconvertir la región de recorte a NRGBA para acceso rápido O(1) sin interfaz por píxel.
	cropped := image.NewNRGBA(image.Rect(0, 0, srcW, srcH))
	for y := range srcH {
		for x := range srcW {
			cropped.Set(x, y, src.At(srcRect.Min.X+x, srcRect.Min.Y+y))
		}
	}
	if srcW == dstW && srcH == dstH {
		return cropped
	}

	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for dy := range dstH {
		sy := (float64(dy)+0.5)*scaleY - 0.5
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		wy := sy - float64(y0)
		if y0 < 0 {
			y0 = 0
		}
		if y1 >= srcH {
			y1 = srcH - 1
		}

		for dx := range dstW {
			sx := (float64(dx)+0.5)*scaleX - 0.5
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			wx := sx - float64(x0)
			if x0 < 0 {
				x0 = 0
			}
			if x1 >= srcW {
				x1 = srcW - 1
			}

			c00 := cropped.NRGBAAt(x0, y0)
			c10 := cropped.NRGBAAt(x1, y0)
			c01 := cropped.NRGBAAt(x0, y1)
			c11 := cropped.NRGBAAt(x1, y1)

			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: bilerp(c00.R, c10.R, c01.R, c11.R, wx, wy),
				G: bilerp(c00.G, c10.G, c01.G, c11.G, wx, wy),
				B: bilerp(c00.B, c10.B, c01.B, c11.B, wx, wy),
				A: bilerp(c00.A, c10.A, c01.A, c11.A, wx, wy),
			})
		}
	}
	return dst
}

func bilerp(c00, c10, c01, c11 uint8, wx, wy float64) uint8 {
	top := float64(c00)*(1-wx) + float64(c10)*wx
	bot := float64(c01)*(1-wx) + float64(c11)*wx
	val := math.Round(top*(1-wy) + bot*wy)
	if val < 0 {
		return 0
	}
	if val > 255 {
		return 255
	}
	return uint8(val)
}

func hasTransparency(img *image.NRGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A < 255 {
				return true
			}
		}
	}
	return false
}

func flattenOnBackground(img *image.NRGBA, bg color.RGBA) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			alpha := float64(c.A) / 255.0
			inv := 1.0 - alpha
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(math.Round(float64(c.R)*alpha + float64(bg.R)*inv)),
				G: uint8(math.Round(float64(c.G)*alpha + float64(bg.G)*inv)),
				B: uint8(math.Round(float64(c.B)*alpha + float64(bg.B)*inv)),
				A: 255,
			})
		}
	}
	return out
}

func parseBGColor(raw string) color.RGBA {
	hexStr := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(hexStr) != 6 {
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	r, err1 := strconv.ParseUint(hexStr[0:2], 16, 8)
	g, err2 := strconv.ParseUint(hexStr[2:4], 16, 8)
	b, err3 := strconv.ParseUint(hexStr[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}
