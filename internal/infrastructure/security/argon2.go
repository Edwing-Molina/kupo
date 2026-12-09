// Package security implementa hashing Argon2id y gestión de tokens JWT HS256 / Refresh Tokens (ADR 0003).
package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Argon2Hasher implementa hashing de contraseñas con parámetros OWASP y semáforo anti-DoS de RAM/CPU.
type Argon2Hasher struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32

	semOnce sync.Once
	sem     chan struct{}
}

func (h *Argon2Hasher) acquire() func() {
	h.semOnce.Do(func() {
		h.sem = make(chan struct{}, 4) // máximo 4 hashes concurrentes (~256 MiB pico)
	})
	h.sem <- struct{}{}
	return func() { <-h.sem }
}

// NewArgon2Hasher retorna un Argon2Hasher con parámetros seguros (64 MiB, 3 iteraciones, paralelismo 2).
func NewArgon2Hasher() *Argon2Hasher {
	return &Argon2Hasher{
		Memory:      64 * 1024,
		Iterations:  3,
		Parallelism: 2,
		SaltLength:  16,
		KeyLength:   32,
	}
}

// Hash genera un hash Argon2id codificado en formato estándar PHC.
func (h *Argon2Hasher) Hash(password string) (string, error) {
	release := h.acquire()
	defer release()

	salt := make([]byte, h.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate argon2 salt: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, h.Iterations, h.Memory, h.Parallelism, h.KeyLength)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Key := base64.RawStdEncoding.EncodeToString(key)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.Memory, h.Iterations, h.Parallelism, b64Salt, b64Key), nil
}

// Verify comprueba una contraseña contra su hash PHC en tiempo constante.
func (h *Argon2Hasher) Verify(password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("invalid argon2id hash format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("incompatible argon2 version")
	}

	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, errors.New("invalid argon2 parameters")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("invalid argon2 salt")
	}
	expectedKey, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("invalid argon2 key")
	}

	release := h.acquire()
	defer release()

	computed := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expectedKey)))
	return subtle.ConstantTimeCompare(computed, expectedKey) == 1, nil
}
