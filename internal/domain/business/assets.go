package business

import (
	"errors"
	"strings"
)

// ErrInvalidAssetKind indica un tipo de imagen distinto de logo o hero (RF20).
var ErrInvalidAssetKind = errors.New("invalid business asset kind")

// AssetKind identifica los tipos de imagen de marca permitidos por negocio (RF20).
type AssetKind string

// Tipos de asset visual de marca soportados en v2.1.
const (
	AssetLogo AssetKind = "logo"
	AssetHero AssetKind = "hero"
)

// ParseAssetKind valida y normaliza el tipo de asset ("logo" o "hero").
func ParseAssetKind(raw string) (AssetKind, error) {
	switch AssetKind(strings.ToLower(strings.TrimSpace(raw))) {
	case AssetLogo:
		return AssetLogo, nil
	case AssetHero:
		return AssetHero, nil
	default:
		return "", ErrInvalidAssetKind
	}
}
