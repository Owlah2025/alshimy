package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// The opaque-credential primitive shared by every unguessable first-party
// browser value the site mints: a 256-bit CSPRNG value a browser stores and the
// server recognizes by digest.

// OpaqueCredentialBytes is the security floor for a bearer-equivalent value.
const OpaqueCredentialBytes = 32

// newOpaquePlaintext is the generator itself.
//
// It returns a bare string so a caller that is going to wrap the value in its
// own domain type does not have to unwrap a config.Secret to do it — an
// Expose() that exists only to immediately re-wrap is a plaintext read the
// reviewed boundary should never have to account for. The two callers are
// NewOpaqueCredential above and the session credential minter, and both wrap
// the result before it leaves the package.
func newOpaquePlaintext() (string, error) {
	buffer := make([]byte, OpaqueCredentialBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

// DigestOpaqueCredential is the one-way transform applied before an opaque
// credential touches the database.
//
// A plain SHA-256, not a password hash, and that is deliberate rather than an
// oversight: these values are 256 bits of CSPRNG output with no structure to
// guess, so the slow-hash property that protects a human-chosen password buys
// nothing here while costing an Argon2id computation on every request that
// presents one.
func DigestOpaqueCredential(credential string) string {
	sum := sha256.Sum256([]byte(credential))
	return base64.RawStdEncoding.EncodeToString(sum[:])
}
