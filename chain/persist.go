package chain

import (
	"bytes"
	"errors"
	"fmt"

	"elgo/block"
	"elgo/crypto"
	"elgo/state"
	"elgo/store"
	"elgo/trie"
)

// ErrStorage distingue une panne de disque d'un bloc invalide.
var ErrStorage = errors.New("chain: problème de stockage sur disque")

// Database garde les nœuds des tries ; Flush les valide d'un seul coup.
type Database interface {
	trie.Database
	Flush(root crypto.Hash) error
}

// Restore retrouve les blocs enregistrés SANS les réexécuter : leur état est
// déjà dans la base. Il faut l'appeler juste après New.
func (c *Chain) Restore(blocks *store.Store, db Database) error {
	// Le dossier doit appartenir au même genesis.
	genesis := c.Head
	saved, err := blocks.Get("genesis")
	if err != nil {
		return err
	}
	if saved == nil {
		if err := blocks.Put("genesis", genesis[:]); err != nil {
			return err
		}
	} else if !bytes.Equal(saved, genesis[:]) {
		return errors.New("chain: ce dossier de données vient d'un autre genesis")
	}

	err = blocks.Load(func(raw []byte) error {
		b, err := block.Decode(raw)
		if err != nil {
			return err
		}
		h := b.Header
		if _, ok := c.nodes[h.ParentHash]; !ok {
			return ErrUnknownParent
		}
		// La racine doit être présente, sinon la base est incomplète.
		if h.StateRoot != new(trie.Trie).Hash() {
			if _, err := db.Get(h.StateRoot); err != nil {
				return fmt.Errorf("%w : état du bloc %d absent", ErrStorage, h.Number)
			}
		}
		c.nodes[h.Hash()] = node{h, state.OpenPersistent(db, h.StateRoot), b}
		return nil
	})
	if err != nil {
		return err
	}

	head, err := blocks.Get("head")
	if err != nil {
		return err
	}
	if len(head) == 32 && c.Header(crypto.Hash(head)) != nil {
		c.Head = crypto.Hash(head)
	}
	c.store, c.db = blocks, db // à partir d'ici, on écrit
	return nil
}

// save écrit d'abord l'état, puis le bloc : un bloc enregistré a toujours
// son état. Il renvoie un état neuf, avec un cache vide.
func (c *Chain) save(b *block.Block, s state.Backend) (state.Backend, error) {
	if c.store == nil {
		return s, nil
	}
	root := b.Header.StateRoot
	if err := c.db.Flush(root); err != nil {
		return nil, fmt.Errorf("%w : %v", ErrStorage, err)
	}
	if err := c.store.Append(b.Encode()); err != nil {
		return nil, fmt.Errorf("%w : %v", ErrStorage, err)
	}
	return state.OpenPersistent(c.db, root), nil
}

// SetHead change la tête de chaîne et s'en souvient.
func (c *Chain) SetHead(hash crypto.Hash) error {
	if c.store != nil && hash != c.Head {
		if err := c.store.Put("head", hash[:]); err != nil {
			return fmt.Errorf("%w : %v", ErrStorage, err)
		}
	}
	c.Head = hash
	return nil
}
