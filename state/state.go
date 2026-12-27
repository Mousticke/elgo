package state

import (
	"elgo/crypto"
	"elgo/trie"
)

// State est l'ensemble des comptes, pour l'instant gardé en mémoire.
type State map[Address]*Account

// Root reconstruit le trie d'état et renvoie sa racine.
// C'est simple mais lent : nous l'optimiserons plus tard.
func (s State) Root() crypto.Hash {
	var t trie.Trie
	for addr, account := range s {
		key := crypto.Keccak256(addr[:])
		t.Put(key[:], account.encode())
	}
	return t.Hash()
}
