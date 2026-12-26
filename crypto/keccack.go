// Package crypto regroupe les fonctions cryptographiques du client.
package crypto

import "golang.org/x/crypto/sha3"

// Hash est une empreinte de 32 octets.
type Hash [32]byte

// Keccak256 calcule l'empreinte de tous les morceaux mis bout à bout.
func Keccak256(data ...[]byte) Hash {
	h := sha3.NewLegacyKeccak256()
	for _, d := range data {
		h.Write(d)
	}
	var out Hash
	h.Sum(out[:0])
	return out
}
