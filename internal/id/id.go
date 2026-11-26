// Package id generates stable, globally unique identifiers for business
// entities such as projects, agents, tasks, bugs and events.
package id

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"
)

// New returns a 128-bit UUID v4 string (hex encoded, 32 characters).
// It never panics: if the system CSPRNG is unavailable a time-based
// fallback is used instead.
func New() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand should not fail on any supported platform, but be
		// defensive and fall back to a time-based value rather than crash.
		return hex.EncodeToString([]byte(
			time.Now().UTC().Format(time.RFC3339Nano) + strconv.Itoa(time.Now().Nanosecond()),
		))
	}
	// Set the RFC 4122 version (4) and variant bits.
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:])
}
