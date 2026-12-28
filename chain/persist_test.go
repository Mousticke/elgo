package chain

import (
	"math/big"
	"path/filepath"
	"testing"

	"elgo/block"
	"elgo/diskdb"
	"elgo/state"
	"elgo/store"
)

func TestGenesisMismatch(t *testing.T) {
	dir := t.TempDir()
	open := func(timestamp uint64) error {
		s := state.State{}
		h := &block.Header{StateRoot: s.Root(), Difficulty: new(big.Int), BaseFee: new(big.Int), Timestamp: timestamp}
		c, err := New(big.NewInt(1), h, s)
		if err != nil {
			t.Fatal(err)
		}
		blocks, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer blocks.Close()
		db, err := diskdb.Open(filepath.Join(dir, "state.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		return c.Restore(blocks, db)
	}
	if err := open(1); err != nil {
		t.Fatal(err)
	}
	if err := open(1); err != nil {
		t.Errorf("même genesis refusé : %v", err)
	}
	if err := open(2); err == nil {
		t.Error("un autre genesis doit être refusé")
	}
}
