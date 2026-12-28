// Package txpool garde les transactions en attente d'un bloc.
package txpool

import (
	"errors"
	"math/big"

	"elgo/crypto"
	"elgo/state"
	"elgo/tx"
)

const (
	maxPending = 1000
	maxTxSize  = 128 * 1024
)

type entry struct {
	hash crypto.Hash
	raw  []byte
}

// Pool conserve les transactions dans leur ordre d'arrivée.
type Pool struct{ entries []entry }

// Add fait les vérifications peu coûteuses avant d'accepter une transaction.
func (p *Pool) Add(raw []byte, s state.Backend, chainID *big.Int) (crypto.Hash, error) {
	if len(raw) > maxTxSize || len(p.entries) >= maxPending {
		return crypto.Hash{}, errors.New("txpool: transaction trop grosse ou file pleine")
	}
	t, err := tx.Decode(raw)
	if err != nil {
		return crypto.Hash{}, err
	}
	if t.Type == 3 {
		return crypto.Hash{}, errors.New("txpool: blobs pas encore gérés")
	}
	if t.ChainID == nil || t.ChainID.Cmp(chainID) != 0 {
		return crypto.Hash{}, errors.New("txpool: mauvais chainId")
	}
	from, err := t.Sender()
	if err != nil {
		return crypto.Hash{}, err
	}
	account := s.Account(state.Address(from))
	cost := new(big.Int).SetUint64(t.Gas)
	cost.Mul(cost, t.MaxFee).Add(cost, t.Value)
	if account == nil || account.Balance == nil || account.Balance.Cmp(cost) < 0 {
		return crypto.Hash{}, errors.New("txpool: solde insuffisant")
	}
	if t.Nonce < account.Nonce {
		return crypto.Hash{}, errors.New("txpool: nonce déjà utilisé")
	}
	for _, e := range p.entries {
		if e.hash == t.Hash {
			return t.Hash, nil // déjà là
		}
	}
	p.entries = append(p.entries, entry{t.Hash, append([]byte(nil), raw...)})
	return t.Hash, nil
}

// Get renvoie une transaction en attente.
func (p *Pool) Get(hash crypto.Hash) ([]byte, bool) {
	for _, e := range p.entries {
		if e.hash == hash {
			return e.raw, true
		}
	}
	return nil, false
}

// Pending renvoie les transactions triées pour que les nonces se suivent.
func (p *Pool) Pending() [][]byte {
	type item struct {
		nonce uint64
		raw   []byte
	}
	queues := map[[20]byte][]item{}
	var order [][20]byte
	for _, e := range p.entries {
		t, err := tx.Decode(e.raw)
		if err != nil {
			continue
		}
		from, err := t.Sender()
		if err != nil {
			continue
		}
		q, seen := queues[from]
		if !seen {
			order = append(order, from)
		}
		i := len(q)
		for i > 0 && q[i-1].nonce > t.Nonce {
			i--
		}
		q = append(q[:i], append([]item{{t.Nonce, e.raw}}, q[i:]...)...)
		queues[from] = q
	}
	var out [][]byte
	for _, from := range order {
		for _, it := range queues[from] {
			out = append(out, it.raw)
		}
	}
	return out
}

// Prune retire les transactions dont le nonce est dépassé.
func (p *Pool) Prune(s state.Backend) {
	kept := p.entries[:0]
	for _, e := range p.entries {
		t, err := tx.Decode(e.raw)
		if err != nil {
			continue
		}
		from, err := t.Sender()
		if err != nil {
			continue
		}
		if a := s.Account(state.Address(from)); a == nil || t.Nonce >= a.Nonce {
			kept = append(kept, e)
		}
	}
	p.entries = kept
}
