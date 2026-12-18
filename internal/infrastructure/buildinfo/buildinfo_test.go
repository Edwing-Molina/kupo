package buildinfo_test

import (
	"testing"

	"cupones-app/internal/infrastructure/buildinfo"
)

func TestCurrent(t *testing.T) {
	t.Parallel()

	info := buildinfo.Current()
	if info.Version == "" {
		t.Fatal("expected non-empty Version")
	}
	if info.Commit == "" {
		t.Fatal("expected non-empty Commit")
	}
	if info.BuildDate == "" {
		t.Fatal("expected non-empty BuildDate")
	}
}
