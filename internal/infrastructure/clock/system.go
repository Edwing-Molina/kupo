// Package clock implementa reloj UTC real y generadores criptográficos de UUIDs y tokens opacos.
package clock

import (
	"crypto/rand"
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"
)

const tokenAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // sin 0/O/1/I para lectura humana fácil

// SystemClock retorna el instante actual del sistema siempre en UTC.
type SystemClock struct{}

// Now devuelve time.Now().UTC().
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

// UUIDGenerator genera identificadores UUIDv4 criptográficamente aleatorios.
type UUIDGenerator struct{}

// NewID retorna un nuevo UUIDv4 en formato string.
func (UUIDGenerator) NewID() (string, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// CryptoTokenGenerator genera sufijos alfanuméricos aleatorios seguros con crypto/rand.
type CryptoTokenGenerator struct{}

// NewToken genera una cadena aleatoria de longitud `length` usando caracteres sin ambigüedad visual.
func (CryptoTokenGenerator) NewToken(length int) (string, error) {
	if length <= 0 {
		return "", errors.New("token length must be positive")
	}
	maxIdx := big.NewInt(int64(len(tokenAlphabet)))
	buf := make([]byte, length)
	for i := range length {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		buf[i] = tokenAlphabet[n.Int64()]
	}
	return string(buf), nil
}
