package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"strings"
)

func decodeB64(s string) ([]byte, error) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// ParseKey reads the public update key (base64 of 32 bytes), as
// `atlas-sign keygen` prints it for ATLAS_UPDATE_KEY.
func ParseKey(s string) (ed25519.PublicKey, error) {
	b, err := decodeB64(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("update: the update key should be base64 of %d bytes (from atlas-sign keygen)", ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

// ParsePrivate reads the private signing key (base64 of the 32-byte seed).
func ParsePrivate(s string) (ed25519.PrivateKey, error) {
	b, err := decodeB64(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.SeedSize {
		return nil, fmt.Errorf("update: the signing key should be base64 of a %d-byte seed (from atlas-sign keygen)", ed25519.SeedSize)
	}
	return ed25519.NewKeyFromSeed(b), nil
}
