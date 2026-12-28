// Package chain garde en mémoire les blocs validés et leur état.
package chain

import (
	"errors"
	"fmt"
	"math/big"

	"elgo/block"
	"elgo/core"
	"elgo/crypto"
	"elgo/state"
	"elgo/store"
)

var ErrUnknownParent = errors.New("chain: parent inconnu")

type node struct {
	header *block.Header
	state  state.Backend
	block  *block.Block // nil pour le bloc 0
}

// Chain est un arbre de blocs : plusieurs enfants peuvent avoir le même parent.
type Chain struct {
	ID    *big.Int
	Head  crypto.Hash
	nodes map[crypto.Hash]node
	store *store.Store // nil : tout reste en mémoire
}

// New démarre une chaîne à partir de son bloc 0.
func New(id *big.Int, genesis *block.Header, s state.Backend) (*Chain, error) {
	if s.Root() != genesis.StateRoot {
		return nil, errors.New("chain: racine d'état du genesis incorrecte")
	}
	hash := genesis.Hash()
	return &Chain{ID: id, Head: hash, nodes: map[crypto.Hash]node{hash: {header: genesis, state: s}}}, nil
}

// Header renvoie l'en-tête d'un bloc connu, ou nil.
func (c *Chain) Header(hash crypto.Hash) *block.Header { return c.nodes[hash].header }

// Block renvoie un bloc inséré, ou nil.
func (c *Chain) Block(hash crypto.Hash) *block.Block { return c.nodes[hash].block }

// State renvoie l'état après un bloc connu. Ne pas le modifier.
func (c *Chain) State(hash crypto.Hash) state.Backend { return c.nodes[hash].state }

// Insert valide un bloc et l'ajoute. La tête ne change pas.
func (c *Chain) Insert(b *block.Block, size int) error {
	hash := b.Header.Hash()
	if _, ok := c.nodes[hash]; ok {
		return nil // déjà connu
	}
	parent, ok := c.nodes[b.Header.ParentHash]
	if !ok {
		return ErrUnknownParent
	}
	s, err := parent.state.Child()
	if err != nil {
		return fmt.Errorf("%w : %v", ErrStorage, err)
	}
	if err := core.Process(s, b, parent.header, size, c.env(parent.header)); err != nil {
		if serr := s.Err(); serr != nil {
			return fmt.Errorf("%w : %v", ErrStorage, serr)
		}
		return err
	}
	// Sur disque d'abord : on n'annonce "valide" que ce qui est enregistré.
	if c.store != nil {
		if err := c.store.Append(b.Encode()); err != nil {
			return fmt.Errorf("%w : %v", ErrStorage, err)
		}
	}
	c.nodes[hash] = node{b.Header, s, b}
	return nil
}

// Build construit un bloc au-dessus d'un bloc connu, sans l'ajouter.
func (c *Chain) Build(parentHash crypto.Hash, p core.Proposal, txs [][]byte) (*block.Block, [3][]byte, error) {
	parent, ok := c.nodes[parentHash]
	if !ok {
		return nil, [3][]byte{}, ErrUnknownParent
	}
	return core.Build(parent.state, parent.header, p, txs, c.env(parent.header))
}

// env donne accès aux hashs des ancêtres à partir d'un parent.
func (c *Chain) env(parent *block.Header) core.Chain {
	return core.Chain{ChainID: c.ID, BlockHash: func(number uint64) crypto.Hash {
		h := parent
		for h.Number > number {
			h = c.nodes[h.ParentHash].header
		}
		return h.Hash()
	}}
}
