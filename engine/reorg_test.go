package engine

import (
	"bytes"
	"math/big"
	"os"
	"testing"

	"elgo/chain"
	"elgo/core"
	"elgo/crypto"
	"elgo/genesis"
	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

// newAPI part du genesis du réseau local.
func newAPI(t *testing.T) *API {
	data, err := os.ReadFile("../devnet/genesis.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := genesis.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	header, err := genesis.Header(data, s.Root())
	if err != nil {
		t.Fatal(err)
	}
	c, err := chain.New(big.NewInt(32382), header, s)
	if err != nil {
		t.Fatal(err)
	}
	return New(c)
}

// branch construit n blocs sur le genesis ; id distingue les branches.
func branch(t *testing.T, n int, id byte, txs ...[]byte) [][]byte {
	c := newAPI(t).chain
	var out [][]byte
	parent := c.Head
	for i := range n {
		header := c.Header(parent)
		b, _, err := c.Build(parent, core.Proposal{
			Timestamp: header.Timestamp + 1, Random: crypto.Hash{id}, GasLimit: header.GasLimit,
		}, txs)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && len(b.Transactions) != len(txs) {
			t.Fatal("transaction écartée")
		}
		raw := b.Encode()
		if err := c.Insert(b, len(raw)); err != nil {
			t.Fatal(err)
		}
		parent = b.Header.Hash()
		out, txs = append(out, raw), nil
	}
	return out
}

type fakePeer [][]byte // les blocs 1, 2, 3...

func (p fakePeer) Blocks(from, n uint64) ([][]byte, error) {
	if from > uint64(len(p)) {
		return nil, nil
	}
	return p[from-1 : min(int(from-1+n), len(p))], nil
}

func follow(t *testing.T, a *API, peer fakePeer, cursor uint64) uint64 {
	for range 20 {
		next, received, err := a.syncStep(peer, cursor)
		if err != nil {
			t.Fatal(err)
		}
		cursor = next
		if received == 0 {
			break
		}
	}
	return cursor
}

func TestReorg(t *testing.T) {
	// Un transfert de 0 wei signé avec la clé de développement.
	str, num := rlp.EncodeBytes, rlp.EncodeUint
	fields := [][]byte{num(32382), num(0), num(1), num(100_000_000_000), num(21000),
		str(make([]byte, 20)), num(0), str(nil), rlp.EncodeList()}
	hash := crypto.Keccak256([]byte{2}, rlp.EncodeList(fields...))
	sig := ecdsa.SignCompact(secp256k1.PrivKeyFromBytes([]byte{1}), hash[:], false)
	trim := func(b []byte) []byte { return str(new(big.Int).SetBytes(b).Bytes()) }
	fields = append(fields, num(uint64(sig[0]-27)), trim(sig[1:33]), trim(sig[33:]))
	raw := append([]byte{2}, rlp.EncodeList(fields...)...)

	short := branch(t, 20, 'a', raw) // la transaction est dans la branche courte
	long := branch(t, 25, 'b')

	a := newAPI(t)
	cursor := follow(t, a, short, 1)
	if _, waiting := a.Tx(crypto.Keccak256(raw)); a.Local().Number != 20 || waiting {
		t.Fatalf("après la première branche : bloc %d", a.Local().Number)
	}
	follow(t, a, long, cursor) // le pair change de branche
	if a.Local().Number != 25 {
		t.Fatalf("la branche longue n'est pas suivie : bloc %d", a.Local().Number)
	}
	if _, waiting := a.Tx(crypto.Keccak256(raw)); !waiting {
		t.Error("la transaction abandonnée doit revenir en attente")
	}
}
