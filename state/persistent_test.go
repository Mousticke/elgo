package state

import (
	"math/big"
	"math/rand"
	"testing"

	"elgo/crypto"
	"elgo/trie"
)

// Les mêmes opérations sur la map et sur le trie : mêmes racines.
func TestPersistentMatchesMap(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	ref := State{}
	p, err := Import(trie.MemDB{}, State{})
	if err != nil {
		t.Fatal(err)
	}
	var disk Backend = p

	for block := range 200 {
		a, b := NewDB(ref), NewDB(disk)
		for range 20 {
			addr := Address{byte(r.Intn(8))}
			slot := crypto.Hash{31: byte(r.Intn(4))}
			value := crypto.Hash{31: byte(r.Intn(3))}
			amount := big.NewInt(int64(r.Intn(100) + 1))
			snapA, snapB := a.Snapshot(), b.Snapshot()
			for _, db := range []*DB{a, b} {
				db.AddBalance(addr, amount)
				db.SetState(addr, slot, value)
				db.SetCode(addr, []byte{byte(block)})
			}
			if r.Intn(4) == 0 {
				a.Revert(snapA)
				b.Revert(snapB)
			}
			if a.GetState(addr, slot) != b.GetState(addr, slot) {
				t.Fatalf("bloc %d : stockage différent", block)
			}
		}
		if r.Intn(5) == 0 {
			victim := Address{byte(r.Intn(8))}
			for _, db := range []*DB{a, b} {
				db.Destroy(victim)
				db.Finalize()
			}
		}
		if ref.Root() != disk.Root() || disk.Err() != nil {
			t.Fatalf("bloc %d : racines différentes (%v)", block, disk.Err())
		}
		if disk, err = disk.Child(); err != nil {
			t.Fatal(err)
		}
	}
}
