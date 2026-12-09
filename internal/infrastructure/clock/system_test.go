package clock_test

import (
	"testing"
	"time"

	infraclock "cupones-app/internal/infrastructure/clock"
)

func TestSystemClockAndGenerators(t *testing.T) {
	t.Parallel()

	now := infraclock.SystemClock{}.Now()
	if now.Location() != time.UTC {
		t.Fatalf("expected UTC location, got %v", now.Location())
	}

	id1, err := infraclock.UUIDGenerator{}.NewID()
	if err != nil || len(id1) != 36 {
		t.Fatalf("NewID got=%q err=%v", id1, err)
	}
	id2, err := infraclock.UUIDGenerator{}.NewID()
	if err != nil || id1 == id2 {
		t.Fatalf("expected unique UUIDs, got %q and %q", id1, id2)
	}

	tokGen := infraclock.CryptoTokenGenerator{}
	tok, err := tokGen.NewToken(8)
	if err != nil || len(tok) != 8 {
		t.Fatalf("NewToken(8) got=%q err=%v", tok, err)
	}
	if _, err := tokGen.NewToken(0); err == nil {
		t.Fatalf("expected error for length 0")
	}
}
