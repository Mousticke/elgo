package chain

import (
	"elgo/block"
	"elgo/core"
	"elgo/crypto"
)

// Canonical renvoie le hash du bloc numéro n de la branche principale.
func (c *Chain) Canonical(n uint64) (crypto.Hash, bool) {
	hash := c.Head
	h := c.Header(hash)
	if n > h.Number {
		return crypto.Hash{}, false
	}
	for h.Number > n {
		hash = h.ParentHash
		h = c.Header(hash)
	}
	return hash, true
}

// FindTransaction cherche dans la branche principale, du plus récent au plus
// ancien. Simple mais lent : un vrai client tient un index.
func (c *Chain) FindTransaction(hash crypto.Hash) (*block.Block, int, bool) {
	for n := c.nodes[c.Head]; n.block != nil; n = c.nodes[n.header.ParentHash] {
		for i, raw := range n.block.Transactions {
			if crypto.Keccak256(raw) == hash {
				return n.block, i, true
			}
		}
	}
	return nil, 0, false
}

// Results donne le résultat de chaque transaction d'un bloc.
func (c *Chain) Results(b *block.Block) ([]*core.Result, error) {
	parent := c.nodes[b.Header.ParentHash]
	return core.Replay(parent.state, b, c.env(parent.header))
}

// Call et EstimateGas travaillent sur l'état après le bloc hash.
func (c *Chain) Call(hash crypto.Hash, call core.Call) (*core.Result, error) {
	n := c.nodes[hash]
	return core.Simulate(n.state, n.header, call, c.env(n.header))
}

func (c *Chain) EstimateGas(hash crypto.Hash, call core.Call) (uint64, *core.Result, error) {
	n := c.nodes[hash]
	return core.EstimateGas(n.state, n.header, call, c.env(n.header))
}
