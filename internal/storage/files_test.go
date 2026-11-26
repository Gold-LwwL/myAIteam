package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeJoinRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"../etc/passwd", "a/../../b", ".."} {
		if _, err := SafeJoin(root, bad); err == nil {
			t.Fatalf("expected traversal rejection for %q", bad)
		}
	}
}

func TestWriteFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	stored, err := WriteFile(root, filepath.Join("artifacts", "shot.png"), []byte("data"))
	if err != nil {
		t.Fatalf("write file: %v", err)
	}
	raw, err := os.ReadFile(stored)
	if err != nil || string(raw) != "data" {
		t.Fatalf("read back = %q err=%v", string(raw), err)
	}
	if !strings.HasPrefix(stored, root) {
		t.Fatalf("stored path %q outside root %q", stored, root)
	}
}

func TestWriteFileRejectsOversize(t *testing.T) {
	root := t.TempDir()
	big := make([]byte, MaxFileSize+1)
	if _, err := WriteFile(root, "big.bin", big); err == nil {
		t.Fatal("expected oversize rejection")
	}
}