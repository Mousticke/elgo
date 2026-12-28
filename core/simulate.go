package core

import (
	"math/big"

	"elgo/block"
	"elgo/state"
	"elgo/tx"
)

// Call décrit un appel à simuler.
type Call struct {
	From  state.Address
	To    *[20]byte // nil : déploiement
	Gas   uint64    // 0 : le maximum
	Value *big.Int
	Data  []byte
}

// Simulate exécute un appel sur une copie de l'état, sans frais ni signature.
func Simulate(s state.Backend, h *block.Header, c Call, chain Chain) (*Result, error) {
	w, err := s.Child()
	if err != nil {
		return nil, err
	}
	if c.Gas == 0 || c.Gas > maxTxGas {
		c.Gas = maxTxGas
	}
	if c.Value == nil {
		c.Value = new(big.Int)
	}
	env := envFor(h, chain)
	env.BaseFee = new(big.Int)
	env.GasAvailable = c.Gas
	res, err := Apply(w, tx.Unsigned(c.From, c.To, state.NewDB(w).Nonce(c.From), c.Gas, c.Value, c.Data), env)
	if serr := w.Err(); serr != nil {
		return nil, serr
	}
	return res, err
}

// EstimateGas cherche par dichotomie la plus petite limite qui réussit.
// Si l'appel échoue même au maximum, son résultat est renvoyé.
func EstimateGas(s state.Backend, h *block.Header, c Call, chain Chain) (uint64, *Result, error) {
	c.Gas = maxTxGas
	res, err := Simulate(s, h, c, chain)
	if err != nil || !res.Success {
		return 0, res, err
	}
	low, high := uint64(txBaseGas-1), uint64(maxTxGas) // low échoue, high réussit
	for low+1 < high {
		c.Gas = low + (high-low)/2
		r, err := Simulate(s, h, c, chain)
		if err == nil && r.Success {
			high = c.Gas
		} else {
			low = c.Gas
		}
	}
	return high, res, nil
}

// Replay réexécute un bloc déjà validé pour retrouver le résultat de chaque
// transaction : les reçus ne sont pas enregistrés.
func Replay(parent state.Backend, b *block.Block, chain Chain) ([]*Result, error) {
	w, err := parent.Child()
	if err != nil {
		return nil, err
	}
	h := b.Header
	x, err := execute(w, envFor(h, chain), h.ParentHash, h.ParentBeaconRoot, b.Transactions, b.Withdrawals, false)
	if serr := w.Err(); serr != nil {
		return nil, serr
	}
	if err != nil {
		return nil, err
	}
	return x.results, nil
}

// NextBaseFee est le prix de base du bloc qui suivra h.
func NextBaseFee(h *block.Header) *big.Int { return nextBaseFee(h) }
