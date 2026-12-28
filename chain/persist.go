package chain

import (
	"bytes"
	"errors"
	"fmt"

	"elgo/block"
	"elgo/crypto"
	"elgo/store"
)

// ErrStorage distingue une panne de disque d'un bloc invalide.
var ErrStorage = errors.New("chain: écriture sur disque impossible")

// Restore rejoue les blocs enregistrés, puis enregistre les suivants.
// Il faut l'appeler juste après New.
func (c *Chain) Restore(s *store.Store) error {
	// Le dossier doit appartenir au même genesis.
	genesis := c.Head
	saved, err := s.Get("genesis")
	if err != nil {
		return err
	}
	if saved == nil {
		if err := s.Put("genesis", genesis[:]); err != nil {
			return err
		}
	} else if !bytes.Equal(saved, genesis[:]) {
		return errors.New("chain: ce dossier de données vient d'un autre genesis")
	}

	err = s.Load(func(raw []byte) error {
		b, err := block.Decode(raw)
		if err != nil {
			return err
		}
		// Chaque bloc est revérifié en entier.
		if err := c.Insert(b, len(raw)); err != nil {
			return fmt.Errorf("bloc %d enregistré refusé : %w", b.Header.Number, err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	head, err := s.Get("head")
	if err != nil {
		return err
	}
	if len(head) == 32 && c.Header(crypto.Hash(head)) != nil {
		c.Head = crypto.Hash(head)
	}
	c.store = s // à partir d'ici, on écrit
	return nil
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
