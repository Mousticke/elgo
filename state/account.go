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
	Balance *big.Int                    // en wei ; nil vaut 0
	Code    []byte                      // vide pour un compte ordinaire
	Storage map[crypto.Hash]crypto.Hash // cases connues ou modifiées

	storage *trie.Trie  // nil : tout est dans Storage
	fail    func(error) // signale une erreur de lecture
}

// slot lit une case, au besoin depuis le trie de stockage.
func (a *Account) slot(slot crypto.Hash) (value crypto.Hash) {
	if v, ok := a.Storage[slot]; ok || a.storage == nil {
		return v
	}
	key := crypto.Keccak256(slot[:])
	raw, err := a.storage.Lookup(key[:])
	if err == nil && raw != nil {
		var item rlp.Item
		if item, err = rlp.Decode(raw); err == nil && len(item.Data) <= 32 {
			copy(value[32-len(item.Data):], item.Data)
		}
	}
	if err != nil {
		a.fail(err)
		return value
	}
	if a.Storage == nil {
		a.Storage = map[crypto.Hash]crypto.Hash{}
	}
	a.Storage[slot] = value
	return value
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
	return a.encodeWith(a.storageRoot(), crypto.Keccak256(a.Code))
}

func (a *Account) encodeWith(storage, code crypto.Hash) []byte {
	var balance []byte
	if a.Balance != nil {
		balance = a.Balance.Bytes()
	}
	return rlp.EncodeList(
		rlp.EncodeUint(a.Nonce),
		rlp.EncodeBytes(balance),
		rlp.EncodeBytes(storage[:]),
		rlp.EncodeBytes(code[:]),
	)
}
