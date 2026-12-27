package evm

import "testing"

// Chaque programme doit laisser "want" au sommet de la pile.
func TestOperations(t *testing.T) {
	cases := []struct {
		name string
		code []byte
		want uint64
	}{
		{"mul", []byte{PUSH1, 2, PUSH1, 3, MUL}, 6},
		{"sub : sommet moins suivant", []byte{PUSH1, 3, PUSH1, 10, SUB}, 7},
		{"division par zéro", []byte{PUSH0, PUSH1, 10, DIV}, 0},
		{"lt", []byte{PUSH1, 5, PUSH1, 3, LT}, 1},
		{"iszero", []byte{PUSH0, ISZERO}, 1},
		{"shl", []byte{PUSH1, 1, PUSH1, 4, SHL}, 16},
		{"byte", []byte{PUSH1, 0xab, PUSH1, 31, BYTE}, 0xab},
		{"addmod", []byte{PUSH1, 5, PUSH1, 4, PUSH1, 3, ADDMOD}, 2},
		{"mulmod par zéro", []byte{PUSH0, PUSH1, 4, PUSH1, 3, MULMOD}, 0},
		{"push2 tronqué", []byte{PUSH2, 1}, 256},
		{"dup", []byte{PUSH1, 7, PUSH1, 8, DUP1 + 1}, 7},
		{"swap", []byte{PUSH1, 7, PUSH1, 8, SWAP1}, 7},
		{"pop", []byte{PUSH1, 7, PUSH1, 8, POP}, 7},
	}
	for _, c := range cases {
		f := Frame{Code: c.code, Gas: 1000}
		if err := f.Run(); err != nil {
			t.Errorf("%s : %v", c.name, err)
			continue
		}
		top, err := f.Stack.pop()
		if err != nil || !top.IsUint64() || top.Uint64() != c.want {
			t.Errorf("%s : obtenu %v, attendu %d", c.name, top, c.want)
		}
	}
}

func TestMulGas(t *testing.T) {
	f := Frame{Code: []byte{PUSH1, 2, PUSH1, 3, MUL}, Gas: 100}
	if err := f.Run(); err != nil || f.Gas != 89 {
		t.Errorf("gas %d (%v), attendu 89", f.Gas, err)
	}
}
