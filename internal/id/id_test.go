package id

import (
	"encoding/hex"
	"testing"
)

func TestNewIsUniqueAndHexy(t *testing.T) {
	seen := make(map[string]bool, 2000)
	for i := 0; i < 2000; i++ {
		got := New()
		if len(got) == 0 || seen[got] {
			t.Fatalf("unexpected id %q", got)
		}
		seen[got] = true
		// 128-bit UUID v4 hex encoded: 32 hex characters.
		if len(got) != 32 {
			t.Fatalf("expected 32 hex chars, got %q (%d)", got, len(got))
		}
		if _, err := hex.DecodeString(got); err != nil {
			t.Fatalf("id %q is not hex: %v", got, err)
		}
	}
}
