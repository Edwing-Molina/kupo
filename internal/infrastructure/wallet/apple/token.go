// Package apple implementa generación/firma .pkpass (RFC 5652), derivación HMAC de tokens y cliente APNs HTTP/2.
package apple

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

const appleAuthTokenDomain = "kupo:apple-pass:v1:"

// ErrInvalidTokenSecret indica que WALLET_TOKEN_SECRET tiene menos de 32 bytes.
var ErrInvalidTokenSecret = errors.New("wallet token secret must be at least 32 bytes")

// HMACTokenDeriver deriva y verifica authenticationToken de PassKit sin persistir secretos en texto claro (ADR 0007).
type HMACTokenDeriver struct {
	secret []byte
}

// NewHMACTokenDeriver valida la longitud mínima del secreto y construye el derivador.
func NewHMACTokenDeriver(secret string) (*HMACTokenDeriver, error) {
	if len(secret) < 32 {
		return nil, ErrInvalidTokenSecret
	}
	return &HMACTokenDeriver{secret: []byte(secret)}, nil
}

// DeriveToken produce un authenticationToken determinista de 43 caracteres Base64URL (>= 16 exigido por Apple).
func (d *HMACTokenDeriver) DeriveToken(serialNumber string, salt []byte) string {
	mac := hmac.New(sha256.New, d.secret)
	mac.Write([]byte(appleAuthTokenDomain))
	mac.Write([]byte(serialNumber))
	mac.Write([]byte(":"))
	mac.Write(salt)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyToken valida un token recibido en Authorization: ApplePass en tiempo constante con hmac.Equal.
func (d *HMACTokenDeriver) VerifyToken(provided, serialNumber string, salt []byte) bool {
	if provided == "" || serialNumber == "" || len(salt) == 0 {
		return false
	}
	expected := d.DeriveToken(serialNumber, salt)
	return hmac.Equal([]byte(provided), []byte(expected))
}
