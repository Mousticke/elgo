// Package diskdb enregistre les nœuds des tries dans une base bbolt.
package diskdb

import (
	"time"

	"elgo/crypto"
	"elgo/trie"

	bolt "go.etcd.io/bbolt"
)

var (
	nodes   = []byte("nodes") // hash -> nœud
	meta    = []byte("meta")  // informations générales
	rootKey = []byte("root")  // dernière racine enregistrée
)

// DB implémente trie.Database. Les écritures sont gardées en mémoire
// jusqu'à Flush, qui les valide toutes ensemble.
type DB struct {
	bolt    *bolt.DB
	pending map[crypto.Hash][]byte
}

// Vérification à la compilation que DB respecte bien l'interface.
var _ trie.Database = (*DB)(nil)

func Open(path string) (*DB, error) {
	// Timeout : échouer si un autre processus utilise déjà la base.
	b, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	err = b.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{nodes, meta} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Close()
		return nil, err
	}
	return &DB{b, map[crypto.Hash][]byte{}}, nil
}

// Close abandonne ce qui n'a pas été validé par Flush.
func (db *DB) Close() error { return db.bolt.Close() }

func (db *DB) Get(hash crypto.Hash) (out []byte, err error) {
	if v, ok := db.pending[hash]; ok {
		return v, nil
	}
	err = db.bolt.View(func(tx *bolt.Tx) error {
		v := tx.Bucket(nodes).Get(hash[:])
		if v == nil {
			return trie.ErrMissingNode
		}
		// La mémoire de bbolt n'est valable que dans la transaction : on copie.
		out = append([]byte(nil), v...)
		return nil
	})
	return out, err
}

func (db *DB) Put(hash crypto.Hash, encoded []byte) error {
	db.pending[hash] = append([]byte(nil), encoded...)
	return nil
}

// Flush écrit les nœuds ET la nouvelle racine dans une seule transaction :
// après une coupure, on retrouve soit tout, soit l'ancienne version.
func (db *DB) Flush(root crypto.Hash) error {
	err := db.bolt.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(nodes)
		for hash, v := range db.pending {
			if err := b.Put(hash[:], v); err != nil {
				return err
			}
		}
		return tx.Bucket(meta).Put(rootKey, root[:])
	})
	if err == nil {
		clear(db.pending)
	}
	return err
}

// Root renvoie la dernière racine validée (false si la base est neuve).
func (db *DB) Root() (root crypto.Hash, found bool, err error) {
	err = db.bolt.View(func(tx *bolt.Tx) error {
		if v := tx.Bucket(meta).Get(rootKey); len(v) == len(root) {
			root, found = crypto.Hash(v), true
		}
		return nil
	})
	return root, found, err
}
