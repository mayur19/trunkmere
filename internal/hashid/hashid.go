// Package hashid defines content addresses. Every stored object (blob, tree,
// changeset) is named by the SHA-256 of its canonical encoding, so any tier
// that holds the bytes can answer a request for them and the client can
// verify what it received.
package hashid

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// Size is the length of an ID in bytes.
const Size = sha256.Size

// ID is a content address.
type ID [Size]byte

// Zero is the all-zero ID. It never names a real object.
var Zero ID

// Kind tags the object family that was hashed. The tag is part of the hashed
// bytes, so a blob and a tree with the same payload get different IDs.
type Kind byte

const (
	KindBlob      Kind = 'b'
	KindTree      Kind = 't'
	KindChangeset Kind = 'c'
)

// Of hashes payload under kind.
func Of(kind Kind, payload []byte) ID {
	h := sha256.New()
	h.Write([]byte{byte(kind), 0})
	h.Write(payload)
	var id ID
	copy(id[:], h.Sum(nil))
	return id
}

// String returns the lowercase hex form.
func (id ID) String() string { return hex.EncodeToString(id[:]) }

// Short returns the first 12 hex digits, for logs and the UI.
func (id ID) Short() string { return id.String()[:12] }

// IsZero reports whether id is the zero ID.
func (id ID) IsZero() bool { return id == Zero }

// Parse reads a 64-digit hex ID.
func Parse(s string) (ID, error) {
	var id ID
	if len(s) != 2*Size {
		return id, errors.New("hashid: want 64 hex digits")
	}
	if _, err := hex.Decode(id[:], []byte(s)); err != nil {
		return id, err
	}
	return id, nil
}
