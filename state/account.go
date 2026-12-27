// Package state représente les comptes et calcule la racine d'état.
package state

import (
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
	"elgo/trie"
)

// Address est une adresse Ethereum de 20 octets.
type Address [20]byte

// Account est un compte. La valeur zéro est un compte vide.
type Account struct {
	Nonce   uint64
	Balance *big.Int // en wei ; nil vaut 0
	Code    []byte   // vide pour un compte ordinaire
	Storage map[crypto.Hash]crypto.Hash
}

// storageRoot construit le trie de stockage du compte.
func (a *Account) storageRoot() crypto.Hash {
	var t trie.Trie
	for slot, value := range a.Storage {
		// Un entier s'écrit sans zéros en tête.
		trimmed := new(big.Int).SetBytes(value[:]).Bytes()
		if len(trimmed) == 0 {
			continue // une case à zéro n'existe pas dans le trie
		}
		key := crypto.Keccak256(slot[:])
		t.Put(key[:], rlp.EncodeBytes(trimmed))
	}
	return t.Hash()
}

// encode produit le RLP [nonce, solde, racine de stockage, hash du code].
func (a *Account) encode() []byte {
	var balance []byte
	if a.Balance != nil {
		balance = a.Balance.Bytes()
	}
	storage := a.storageRoot()
	code := crypto.Keccak256(a.Code)

	return rlp.EncodeList(
		rlp.EncodeUint(a.Nonce),
		rlp.EncodeBytes(balance),
		rlp.EncodeBytes(storage[:]),
		rlp.EncodeBytes(code[:]),
	)
}
