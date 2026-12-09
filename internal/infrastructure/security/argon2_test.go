package security_test

import (
	"testing"

	"cupones-app/internal/infrastructure/security"
)

func TestArgon2Hasher(t *testing.T) {
	t.Parallel()

	// Parámetros ligeros solo para acelerar pruebas unitarias
	h := &security.Argon2Hasher{
		Memory:      16 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}

	encoded, err := h.Hash("my-secret-password")
	if err != nil {
		t.Fatalf("Hash err: %v", err)
	}

	ok, err := h.Verify("my-secret-password", encoded)
	if err != nil || !ok {
		t.Fatalf("Verify valid password got ok=%v err=%v", ok, err)
	}

	ok, err = h.Verify("wrong-password", encoded)
	if err != nil || ok {
		t.Fatalf("Verify wrong password got ok=%v err=%v", ok, err)
	}

	if _, err := h.Verify("pw", "invalid-format"); err == nil {
		t.Fatalf("expected error for malformed hash")
	}

	// Constructor por defecto OWASP
	def := security.NewArgon2Hasher()
	if def.Memory != 64*1024 || def.Iterations != 3 {
		t.Fatalf("unexpected OWASP defaults: %+v", def)
	}
}
