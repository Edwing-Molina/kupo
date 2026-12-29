package apple

import (
	"archive/zip"
	"bytes"
	"crypto/sha1" //nolint:gosec // Excepción documentada en ERS RNF12 / ADR 0007: Apple PassKit exige SHA-1 en manifest.json.
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"time"

	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"
)

// PackagerConfig contiene los metadatos institucionales para emitir .pkpass firmados.
type PackagerConfig struct {
	PassTypeID    string
	TeamID        string
	WebServiceURL string
}

// Packager construye archivos .pkpass firmados completamente en memoria (anti-Zip Slip).
type Packager struct {
	cfg    PackagerConfig
	signer *PKCS7Signer
}

// NewPackager crea un empaquetador .pkpass de Apple Wallet.
func NewPackager(cfg PackagerConfig, signer *PKCS7Signer) *Packager {
	cfg.WebServiceURL = strings.TrimRight(strings.TrimSpace(cfg.WebServiceURL), "/")
	return &Packager{cfg: cfg, signer: signer}
}

// PassTypeID retorna el Pass Type Identifier configurado (p. ej. pass.com.kupo.loyalty).
func (p *Packager) PassTypeID() string {
	return p.cfg.PassTypeID
}

type passField struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	Value         string `json:"value"`
	ChangeMessage string `json:"changeMessage,omitempty"`
}

type passBarcode struct {
	Format          string `json:"format"`
	Message         string `json:"message"`
	MessageEncoding string `json:"messageEncoding"`
	AltText         string `json:"altText,omitempty"`
}

type passLocation struct {
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	RelevantText string  `json:"relevantText,omitempty"`
}

type storeCardPayload struct {
	PrimaryFields   []passField `json:"primaryFields"`
	SecondaryFields []passField `json:"secondaryFields,omitempty"`
	AuxiliaryFields []passField `json:"auxiliaryFields,omitempty"`
	BackFields      []passField `json:"backFields,omitempty"`
}

type applePassJSON struct {
	FormatVersion       int              `json:"formatVersion"`
	PassTypeIdentifier  string           `json:"passTypeIdentifier"`
	SerialNumber        string           `json:"serialNumber"`
	TeamIdentifier      string           `json:"teamIdentifier"`
	OrganizationName    string           `json:"organizationName"`
	Description         string           `json:"description"`
	LogoText            string           `json:"logoText"`
	BackgroundColor     string           `json:"backgroundColor"`
	ForegroundColor     string           `json:"foregroundColor"`
	LabelColor          string           `json:"labelColor"`
	WebServiceURL       string           `json:"webServiceURL,omitempty"`
	AuthenticationToken string           `json:"authenticationToken,omitempty"`
	Barcodes            []passBarcode    `json:"barcodes"`
	Locations           []passLocation   `json:"locations,omitempty"`
	StoreCard           storeCardPayload `json:"storeCard"`
}

// BuildPKPass arma pass.json, PNGs, manifest.json (SHA-1) y signature (RFC 5652) en un ZIP plano en memoria.
func (p *Packager) BuildPKPass(snapshot domainwallet.PassSnapshot, serialNumber, authToken string) ([]byte, error) {
	snap := domainwallet.NormalizeSnapshot(snapshot)

	passDoc := p.buildPassJSON(snap, serialNumber, authToken)
	passBytes, err := json.Marshal(passDoc)
	if err != nil {
		return nil, fmt.Errorf("marshal pass.json: %w", err)
	}

	bg := parseHexRGB(snap.BrandColor)
	icon1x, err := renderBrandPNG(29, 29, bg)
	if err != nil {
		return nil, fmt.Errorf("render icon.png: %w", err)
	}
	icon2x, err := renderBrandPNG(58, 58, bg)
	if err != nil {
		return nil, fmt.Errorf("render icon@2x.png: %w", err)
	}
	logo1x, err := renderBrandPNG(160, 50, bg)
	if err != nil {
		return nil, fmt.Errorf("render logo.png: %w", err)
	}
	logo2x, err := renderBrandPNG(320, 100, bg)
	if err != nil {
		return nil, fmt.Errorf("render logo@2x.png: %w", err)
	}

	// Nombres fijos y planos en el ZIP (prevención total de Zip Slip).
	files := []struct {
		name string
		data []byte
	}{
		{name: "pass.json", data: passBytes},
		{name: "icon.png", data: icon1x},
		{name: "icon@2x.png", data: icon2x},
		{name: "logo.png", data: logo1x},
		{name: "logo@2x.png", data: logo2x},
	}

	manifest := make(map[string]string, len(files))
	for _, f := range files {
		sum := sha1.Sum(f.data) //nolint:gosec // Requerido por Apple PassKit manifest.json (ERS RNF12).
		manifest[f.name] = hex.EncodeToString(sum[:])
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("marshal manifest.json: %w", err)
	}

	signTime := snap.UpdatedAt
	if signTime.IsZero() {
		signTime = time.Now().UTC()
	}
	signatureBytes, err := p.signer.SignDetached(manifestBytes, signTime)
	if err != nil {
		return nil, fmt.Errorf("sign pkpass manifest: %w", err)
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	writeEntry := func(name string, content []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	}

	for _, f := range files {
		if err := writeEntry(f.name, f.data); err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("zip entry %s: %w", f.name, err)
		}
	}
	if err := writeEntry("manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		return nil, fmt.Errorf("zip manifest.json: %w", err)
	}
	if err := writeEntry("signature", signatureBytes); err != nil {
		_ = zw.Close()
		return nil, fmt.Errorf("zip signature: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close pkpass zip: %w", err)
	}

	return zipBuf.Bytes(), nil
}

func (p *Packager) buildPassJSON(snap domainwallet.PassSnapshot, serialNumber, authToken string) applePassJSON {
	bg := parseHexRGB(snap.BrandColor)
	bgRGB := fmt.Sprintf("rgb(%d, %d, %d)", bg.R, bg.G, bg.B)

	stampsText := fmt.Sprintf("%d / %d", snap.ActiveStamps, snap.StampsGoal)
	couponsCountText := fmt.Sprintf("%d disponibles", len(snap.ActiveCoupons))
	if len(snap.ActiveCoupons) == 1 {
		couponsCountText = "1 disponible"
	}

	secondary := []passField{
		{
			Key:   "reward",
			Label: "RECOMPENSA",
			Value: nonEmpty(snap.RewardSummary, "Premio especial"),
		},
		{
			Key:           "coupons_count",
			Label:         "CUPONES",
			Value:         couponsCountText,
			ChangeMessage: "Ahora tienes %@ en cupones",
		},
	}

	var auxiliary []passField
	if snap.CustomerName != "" {
		auxiliary = append(auxiliary, passField{
			Key:   "member",
			Label: "CLIENTE",
			Value: snap.CustomerName,
		})
	}
	if strings.TrimSpace(snap.LastEventMessage) != "" {
		// Plantilla constante del sistema (SEC-09): nunca interpolar texto de usuario dentro de changeMessage.
		auxiliary = append(auxiliary, passField{
			Key:           "last_event",
			Label:         "AVISO",
			Value:         snap.LastEventMessage,
			ChangeMessage: "%@",
		})
	}

	back := make([]passField, 0, len(snap.ActiveCoupons)+2)
	if snap.Location != nil && snap.Location.Address != "" {
		back = append(back, passField{
			Key:   "address",
			Label: "UBICACIÓN DEL LOCAL",
			Value: snap.Location.Address,
		})
	}
	if len(snap.ActiveCoupons) == 0 {
		back = append(back, passField{
			Key:   "coupons_empty",
			Label: "CUPONES ACTIVOS",
			Value: "No tienes cupones activos en este momento. ¡Sigue acumulando sellos!",
		})
	} else {
		for i, c := range snap.ActiveCoupons {
			kind := "Campaña"
			if c.IsPersonal {
				kind = "Premio personal"
			}
			back = append(back, passField{
				Key:   "coupon_" + strconv.Itoa(i),
				Label: fmt.Sprintf("%s (%s)", c.Code, kind),
				Value: fmt.Sprintf("%s — Vence: %s UTC", c.BenefitLabel, c.ExpiresAt.UTC().Format("2006-01-02 15:04")),
			})
		}
	}

	var locations []passLocation
	if snap.Location != nil && snap.Location.Coordinates != nil {
		locations = []passLocation{
			{
				Latitude:     snap.Location.Coordinates.Latitude,
				Longitude:    snap.Location.Coordinates.Longitude,
				RelevantText: snap.Location.EffectiveRelevantText(snap.BusinessName),
			},
		}
	}

	doc := applePassJSON{
		FormatVersion:      1,
		PassTypeIdentifier: p.cfg.PassTypeID,
		SerialNumber:       serialNumber,
		TeamIdentifier:     p.cfg.TeamID,
		OrganizationName:   snap.BusinessName,
		Description:        fmt.Sprintf("Tarjeta de sellos Kupo — %s", snap.BusinessName),
		LogoText:           snap.BusinessName,
		BackgroundColor:    bgRGB,
		ForegroundColor:    "rgb(255, 255, 255)",
		LabelColor:         "rgb(226, 232, 240)",
		Barcodes: []passBarcode{
			{
				Format:          "PKBarcodeFormatQR",
				Message:         snap.CustomerQRToken,
				MessageEncoding: "iso-8859-1",
				AltText:         "Muestra este QR en mostrador",
			},
		},
		Locations: locations,
		StoreCard: storeCardPayload{
			PrimaryFields: []passField{
				{
					Key:           "stamps",
					Label:         "SELLOS",
					Value:         stampsText,
					ChangeMessage: "Tu progreso de sellos ahora es %@",
				},
			},
			SecondaryFields: secondary,
			AuxiliaryFields: auxiliary,
			BackFields:      back,
		},
	}

	if p.cfg.WebServiceURL != "" && authToken != "" {
		doc.WebServiceURL = p.cfg.WebServiceURL
		doc.AuthenticationToken = authToken
	}

	return doc
}

func parseHexRGB(c vo.BrandColor) color.RGBA {
	hexStr := strings.TrimPrefix(c.String(), "#")
	if len(hexStr) != 6 {
		return color.RGBA{R: 15, G: 118, B: 110, A: 255}
	}
	r, err1 := strconv.ParseUint(hexStr[0:2], 16, 8)
	g, err2 := strconv.ParseUint(hexStr[2:4], 16, 8)
	b, err3 := strconv.ParseUint(hexStr[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return color.RGBA{R: 15, G: 118, B: 110, A: 255}
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func renderBrandPNG(width, height int, bg color.RGBA) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := range height {
		for x := range width {
			if x == 0 || y == 0 || x == width-1 || y == height-1 {
				img.Set(x, y, white)
			} else {
				img.Set(x, y, bg)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
