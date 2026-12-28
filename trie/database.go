package trie

import (
	"errors"

	"elgo/crypto"
)

var (
	ErrMissingNode = errors.New("trie: nœud introuvable")
	ErrBadNode     = errors.New("trie: nœud illisible")
)

// Database range les nœuds d'après le hash de leur contenu.
type Database interface {
	Get(hash crypto.Hash) ([]byte, error)
	Put(hash crypto.Hash, encoded []byte) error
}

// MemDB est la version en mémoire, pour les tests.
type MemDB map[crypto.Hash][]byte

func (m MemDB) Get(hash crypto.Hash) ([]byte, error) {
	if b, ok := m[hash]; ok {
		return b, nil
	}
	return nil, ErrMissingNode
}

func (m MemDB) Put(hash crypto.Hash, encoded []byte) error {
	m[hash] = encoded
	return nil
}
