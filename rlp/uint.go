package rlp

import "errors"

var ErrNotUint = errors.New("rlp: ce n'est pas un uint64")

// Uint relit un entier encodé en RLP.
func (it Item) Uint() (uint64, error) {
	// Étape 1 : refuser ce qui ne peut pas être un uint64.
	if it.IsList || len(it.Data) > 8 {
		return 0, ErrNotUint
	}
	// Étape 2 : un zéro en tête n'est pas canonique.
	if len(it.Data) > 0 && it.Data[0] == 0 {
		return 0, ErrNonCanonical
	}
	// Étape 3 : ajouter les octets un par un.
	var u uint64
	for _, b := range it.Data {
		u = u<<8 | uint64(b)
	}
	return u, nil
}
