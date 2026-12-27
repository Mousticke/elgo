package state

import (
	"maps"
	"math/big"
)

// Copy duplique l'état, pour pouvoir abandonner un bloc invalide.
func (s State) Copy() State {
	out := make(State, len(s))
	for addr, a := range s {
		c := *a
		if a.Balance != nil {
			c.Balance = new(big.Int).Set(a.Balance)
		}
		c.Storage = maps.Clone(a.Storage)
		out[addr] = &c
	}
	return out
}
