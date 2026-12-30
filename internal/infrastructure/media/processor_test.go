package media_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"sync"
	"testing"

	appbusiness "cupones-app/internal/application/business"
	domainbusiness "cupones-app/internal/domain/business"
	"cupones-app/internal/infrastructure/media"
)

func makePNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestProcessor_LogoAndHeroOptimization(t *testing.T) {
	t.Parallel()

	proc := media.NewProcessor()

	// 1. Opaque large logo (1200x800) -> downscaled square 660x660 JPEG (no alpha).
	rawBigLogo := makeJPEG(t, 1200, 800, color.RGBA{R: 15, G: 118, B: 110, A: 255})
	outLogo, err := proc.Process(context.Background(), domainbusiness.AssetLogo, rawBigLogo, "#0F766E")
	if err != nil {
		t.Fatalf("process big logo err: %v", err)
	}
	if outLogo.ContentType != "image/jpeg" || outLogo.Extension != "jpg" {
		t.Fatalf("expected jpeg for opaque logo, got %s/%s", outLogo.ContentType, outLogo.Extension)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(outLogo.Data))
	if err != nil || cfg.Width != 660 || cfg.Height != 660 {
		t.Fatalf("expected 660x660 logo, got %dx%d err=%v", cfg.Width, cfg.Height, err)
	}

	// 2. Small transparent PNG logo (200x200) -> kept as 200x200 PNG (no upscaling, preserves alpha).
	rawAlphaLogo := makePNG(t, 200, 200, color.NRGBA{R: 20, G: 180, B: 160, A: 128})
	outAlpha, err := proc.Process(context.Background(), domainbusiness.AssetLogo, rawAlphaLogo, "#0F766E")
	if err != nil {
		t.Fatalf("process alpha logo err: %v", err)
	}
	if outAlpha.ContentType != "image/png" || outAlpha.Extension != "png" {
		t.Fatalf("expected png for transparent logo, got %s/%s", outAlpha.ContentType, outAlpha.Extension)
	}
	cfgAlpha, _, err := image.DecodeConfig(bytes.NewReader(outAlpha.Data))
	if err != nil || cfgAlpha.Width != 200 || cfgAlpha.Height != 200 {
		t.Fatalf("expected no upscaling (200x200), got %dx%d", cfgAlpha.Width, cfgAlpha.Height)
	}

	// 3. Large hero with transparency (2000x1000) -> cropped/scaled 1032x336 JPEG composed onto brand color.
	rawHero := makePNG(t, 2000, 1000, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	outHero, err := proc.Process(context.Background(), domainbusiness.AssetHero, rawHero, "#0F766E")
	if err != nil {
		t.Fatalf("process hero err: %v", err)
	}
	if outHero.ContentType != "image/jpeg" || outHero.Extension != "jpg" {
		t.Fatalf("expected jpeg hero, got %s/%s", outHero.ContentType, outHero.Extension)
	}
	cfgHero, _, err := image.DecodeConfig(bytes.NewReader(outHero.Data))
	if err != nil || cfgHero.Width != 1032 || cfgHero.Height != 336 {
		t.Fatalf("expected 1032x336 hero, got %dx%d err=%v", cfgHero.Width, cfgHero.Height, err)
	}
}

func TestProcessor_SecurityGuards(t *testing.T) {
	t.Parallel()

	proc := media.NewProcessor()

	// SVG rejected.
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if _, err := proc.Process(context.Background(), domainbusiness.AssetLogo, svg, "#0F766E"); !errors.Is(err, appbusiness.ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage for SVG, got %v", err)
	}

	// Oversized (> 2 MiB) rejected.
	tooBig := make([]byte, media.MaxImageUploadBytes+1)
	if _, err := proc.Process(context.Background(), domainbusiness.AssetLogo, tooBig, "#0F766E"); !errors.Is(err, appbusiness.ErrImageTooLarge) {
		t.Fatalf("expected ErrImageTooLarge, got %v", err)
	}

	// Decompression bomb (> 4096px) rejected by DecodeConfig before pixel allocation.
	bomb := makePNG(t, 4097, 10, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	if _, err := proc.Process(context.Background(), domainbusiness.AssetLogo, bomb, "#0F766E"); !errors.Is(err, appbusiness.ErrImageDimensionsExceeded) {
		t.Fatalf("expected ErrImageDimensionsExceeded for >4096px, got %v", err)
	}

	// Megapixel bomb (4001x4001 = 16,008,001 px > 16 MP with both sides <= 4096) rejected via IHDR before decode.
	pngHeader := make([]byte, 33)
	copy(pngHeader[0:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	binary.BigEndian.PutUint32(pngHeader[8:12], 13)
	copy(pngHeader[12:16], []byte("IHDR"))
	binary.BigEndian.PutUint32(pngHeader[16:20], 4001)
	binary.BigEndian.PutUint32(pngHeader[20:24], 4001)
	pngHeader[24] = 8 // bit depth
	pngHeader[25] = 2 // color type RGB
	binary.BigEndian.PutUint32(pngHeader[29:33], crc32.ChecksumIEEE(pngHeader[12:29]))
	if _, err := proc.Process(context.Background(), domainbusiness.AssetLogo, pngHeader, "#0F766E"); !errors.Is(err, appbusiness.ErrImageDimensionsExceeded) {
		t.Fatalf("expected ErrImageDimensionsExceeded for 4001x4001 (>16MP), got %v", err)
	}

	// Corrupt / plain text renamed to .png rejected.
	if _, err := proc.Process(context.Background(), domainbusiness.AssetLogo, []byte("not really a png"), "#0F766E"); !errors.Is(err, appbusiness.ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage for plain text payload, got %v", err)
	}

	// Concurrent processing exercises semaphore cap=2 safely under -race.
	sample := makePNG(t, 120, 120, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := proc.Process(context.Background(), domainbusiness.AssetLogo, sample, "#0F766E")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Process err: %v", err)
		}
	}
}
