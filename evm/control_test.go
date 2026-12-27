package evm

import (
	"errors"
	"testing"

	"github.com/holiman/uint256"
)

func TestLoopSum(t *testing.T) {
	code := []byte{
		PUSH0,     // somme = 0
		PUSH1, 10, // i = 10
		JUMPDEST,                    // position 3 : début de la boucle
		DUP1, SWAP1 + 1, ADD, SWAP1, // somme += i
		PUSH1, 1, SWAP1, SUB, // i -= 1
		DUP1, PUSH1, 3, JUMPI, // si i != 0, on recommence
		POP,
		PUSH0, MSTORE, // mémoire[0:32] = somme
		PUSH1, 32, PUSH0, RETURN,
	}
	f := Frame{Code: code, Gas: 10_000}
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	got := new(uint256.Int).SetBytes(f.Output)
	if len(f.Output) != 32 || got.Uint64() != 55 {
		t.Errorf("obtenu %x, attendu 55", f.Output)
	}
}

func TestMemoryGas(t *testing.T) {
	f := Frame{Code: []byte{PUSH1, 1, PUSH0, MSTORE}, Gas: 100}
	// PUSH1 (3) + PUSH0 (2) + MSTORE (3) + un mot de mémoire (3)
	if err := f.Run(); err != nil || f.Gas != 89 || len(f.Memory) != 32 {
		t.Errorf("gas %d, mémoire %d, erreur %v", f.Gas, len(f.Memory), err)
	}
}

func TestInvalidJump(t *testing.T) {
	// La position 1 contient l'octet de JUMPDEST, mais c'est une donnée de PUSH1.
	f := Frame{Code: []byte{PUSH1, JUMPDEST, PUSH1, 1, JUMP}, Gas: 100}
	if err := f.Run(); !errors.Is(err, ErrInvalidJump) {
		t.Errorf("obtenu %v", err)
	}
}
