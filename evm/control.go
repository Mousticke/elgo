package evm

import (
	"errors"

	"github.com/holiman/uint256"
)

const (
	MLOAD    = 0x51
	MSTORE   = 0x52
	MSTORE8  = 0x53
	JUMP     = 0x56
	JUMPI    = 0x57
	PC       = 0x58
	MSIZE    = 0x59
	GAS      = 0x5a
	JUMPDEST = 0x5b
	RETURN   = 0xf3
)

var ErrInvalidJump = errors.New("evm: destination de saut invalide")

// findJumpDests repère les JUMPDEST qui sont de vraies instructions,
// et non des données d'un PUSH.
func findJumpDests(code []byte) []bool {
	dests := make([]bool, len(code))
	for i := 0; i < len(code); i++ {
		switch op := code[i]; {
		case op == JUMPDEST:
			dests[i] = true
		case op >= PUSH1 && op <= PUSH32:
			i += int(op-PUSH1) + 1 // on saute les données
		}
	}
	return dests
}

func (f *Frame) jumpTo(dest uint256.Int) error {
	if f.jumpDests == nil {
		f.jumpDests = findJumpDests(f.Code)
	}
	if !dest.IsUint64() || dest.Uint64() >= uint64(len(f.Code)) || !f.jumpDests[dest.Uint64()] {
		return ErrInvalidJump
	}
	f.pc = int(dest.Uint64())
	return nil
}

func (f *Frame) jump() error {
	if err := f.useGas(8); err != nil {
		return err
	}
	dest, err := f.Stack.pop()
	if err != nil {
		return err
	}
	return f.jumpTo(dest)
}

// jumpi saute seulement si la condition n'est pas nulle.
func (f *Frame) jumpi() error {
	if err := f.useGas(10); err != nil {
		return err
	}
	dest, err := f.Stack.pop()
	if err != nil {
		return err
	}
	cond, err := f.Stack.pop()
	if err != nil {
		return err
	}
	if cond.IsZero() {
		return nil
	}
	return f.jumpTo(dest)
}

// pushValue paie 2 gas puis empile une information sur l'exécution.
func (f *Frame) pushValue(value func() uint64) error {
	if err := f.useGas(2); err != nil {
		return err
	}
	return f.Stack.push(*uint256.NewInt(value()))
}

// doReturn termine l'exécution et renvoie une zone de la mémoire.
func (f *Frame) doReturn() error {
	offset, err := f.Stack.pop()
	if err != nil {
		return err
	}
	size, err := f.Stack.pop()
	if err != nil {
		return err
	}
	data, err := f.expand(offset, size)
	if err != nil {
		return err
	}
	f.Output = append([]byte(nil), data...)
	f.halted = true
	return nil
}
