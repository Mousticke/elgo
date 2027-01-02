package discv4

import (
	"encoding/hex"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

// secp256k1ID vérifie que le texte est bien une clé publique.
func secp256k1ID(text string) (id ID, err error) {
	b, err := hex.DecodeString(text)
	if err != nil {
		return id, err
	}
	if _, err := secp256k1.ParsePubKey(append([]byte{4}, b...)); err != nil {
		return id, err
	}
	copy(id[:], b)
	return id, nil
}
