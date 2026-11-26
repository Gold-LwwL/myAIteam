// Package storage provides filesystem helpers for project artifacts such as
// screenshots, logs and test data. All paths are confined to a configured root.
package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MaxFileSize is the maximum accepted attachment size (64 MiB).
const MaxFileSize = 64 << 20

// SafeJoin returns root joined with rel, rejecting any path that escapes root.
// A leading separator is added before cleaning so "../" segments cannot climb
// above the storage root.
func SafeJoin(root, rel string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	// Reject explicit parent segments outright, then confine to the root.
	for _, seg := range strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/") {
		if seg == ".." {
			return "", fmt.Errorf("path %q escapes storage root", rel)
		}
	}
	target := filepath.Join(rootAbs, filepath.FromSlash(filepath.Clean(rel)))
	if target != rootAbs && !strings.HasPrefix(target, rootAbs+string(os.PathSeparator)) {
		return "", fmt.Errorf("path %q escapes storage root", rel)
	}
	return target, nil
}

// WriteFile writes data under root at rel (traversal-safe) and returns the
// absolute stored path.
func WriteFile(root, rel string, data []byte) (string, error) {
	target, err := SafeJoin(root, rel)
	if err != nil {
		return "", err
	}
	if len(data) > MaxFileSize {
		return "", fmt.Errorf("file exceeds maximum size of %d bytes", MaxFileSize)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return target, nil
}