package evm

import (
	"errors"
	"testing"

	"elgo/crypto"
	"elgo/state"
)

func newFrame(s state.State, code ...byte) *Frame {
	return &Frame{Code: code, Gas: 100_000, State: state.NewDB(s), Address: state.Address{1}}
}

func TestStore(t *testing.T) {
	s := state.State{}
	f := newFrame(s, PUSH1, 7, PUSH0, SSTORE)
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	if got := s[state.Address{1}].Storage[crypto.Hash{}]; got != (crypto.Hash{31: 7}) {
		t.Errorf("case 0 : %x", got)
	}
	// 3 + 2 + 2100 (première fois) + 20000 (création)
	if used := 100_000 - f.Gas; used != 22105 {
		t.Errorf("gas utilisé %d, attendu 22105", used)
	}
}

func TestRevert(t *testing.T) {
	s := state.State{}
	before := s.Root()
	f := newFrame(s, PUSH1, 7, PUSH0, SSTORE, PUSH0, PUSH0, REVERT)

	if err := f.Run(); !errors.Is(err, ErrReverted) {
		t.Fatalf("obtenu %v", err)
	}
	if s.Root() != before {
		t.Error("la racine d'état doit être inchangée")
	}
	if f.Gas == 0 {
		t.Error("REVERT doit conserver le gas restant")
	}
}

func TestClearRefund(t *testing.T) {
	s := state.State{{1}: {Storage: map[crypto.Hash]crypto.Hash{{}: {31: 7}}}}
	f := newFrame(s, PUSH0, PUSH0, SSTORE)
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	if f.State.Refund != 4800 {
		t.Errorf("remboursement %d, attendu 4800", f.State.Refund)
	}
}
