package evm

import (
	"errors"
	"testing"
)

func TestAdd(t *testing.T) {
	f := Frame{Code: []byte{PUSH1, 2, PUSH1, 3, ADD, STOP}, Gas: 100}
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	top, err := f.Stack.pop()
	if err != nil || top.Uint64() != 5 {
		t.Errorf("obtenu %v (%v), attendu 5", top, err)
	}
	if f.Gas != 91 {
		t.Errorf("gas restant %d, attendu 91", f.Gas)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name string
		code []byte
		gas  uint64
		want error
	}{
		{"pile vide", []byte{ADD}, 100, ErrStackUnderflow},
		{"gas insuffisant", []byte{PUSH1, 1}, 2, ErrOutOfGas},
		{"opcode inconnu", []byte{0xfe}, 100, ErrInvalidOpcode},
	}
	for _, c := range cases {
		f := Frame{Code: c.code, Gas: c.gas}
		if err := f.Run(); !errors.Is(err, c.want) || f.Gas != 0 {
			t.Errorf("%s : %v, gas %d", c.name, err, f.Gas)
		}
	}
}
