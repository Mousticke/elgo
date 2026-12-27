package evm

import (
	"elgo/crypto"
	"elgo/state"

	"github.com/holiman/uint256"
)

const (
	EXP          = 0x0a
	KECCAK256    = 0x20
	ADDRESS      = 0x30
	ORIGIN       = 0x32
	CALLER       = 0x33
	CALLVALUE    = 0x34
	CALLDATALOAD = 0x35
	CALLDATASIZE = 0x36
	CALLDATACOPY = 0x37
	CODESIZE     = 0x38
	CODECOPY     = 0x39
	GASPRICE     = 0x3a
	LOG0         = 0xa0
	LOG4         = 0xa4
)

// pushWord paie 2 gas puis empile un mot.
func (f *Frame) pushWord(b []byte) error {
	if err := f.useGas(2); err != nil {
		return err
	}
	var v uint256.Int
	v.SetBytes(b)
	return f.Stack.push(v)
}

// padded renvoie size octets de src à partir de offset, complétés par des zéros.
func padded(src []byte, offset uint256.Int, size int) []byte {
	out := make([]byte, size)
	if offset.IsUint64() && offset.Uint64() < uint64(len(src)) {
		copy(out, src[offset.Uint64():])
	}
	return out
}

func (f *Frame) calldataload() error {
	if err := f.useGas(3); err != nil {
		return err
	}
	offset, err := f.Stack.pop()
	if err != nil {
		return err
	}
	var v uint256.Int
	v.SetBytes(padded(f.Input, offset, 32))
	return f.Stack.push(v)
}

// copyToMemory sert à CALLDATACOPY et CODECOPY.
func (f *Frame) copyToMemory(src []byte) error {
	if err := f.useGas(3); err != nil {
		return err
	}
	var args [3]uint256.Int // destination, source, taille
	for i := range args {
		v, err := f.Stack.pop()
		if err != nil {
			return err
		}
		args[i] = v
	}
	dst, err := f.expand(args[0], args[2])
	if err != nil {
		return err
	}
	if err := f.useGas(3 * uint64((len(dst)+31)/32)); err != nil {
		return err
	}
	copy(dst, padded(src, args[1], len(dst)))
	return nil
}

// popRegion dépile une position et une taille, et renvoie la mémoire visée.
func (f *Frame) popRegion() ([]byte, error) {
	offset, err := f.Stack.pop()
	if err != nil {
		return nil, err
	}
	size, err := f.Stack.pop()
	if err != nil {
		return nil, err
	}
	return f.expand(offset, size)
}

func (f *Frame) keccak() error {
	data, err := f.popRegion()
	if err != nil {
		return err
	}
	if err := f.useGas(30 + 6*uint64((len(data)+31)/32)); err != nil {
		return err
	}
	h := crypto.Keccak256(data)
	var v uint256.Int
	v.SetBytes(h[:])
	return f.Stack.push(v)
}

// log émet un événement avec n "topics" (mots indexés).
func (f *Frame) log(n int) error {
	if f.static {
		return ErrWriteProtection
	}
	data, err := f.popRegion()
	if err != nil {
		return err
	}
	l := state.Log{Address: f.Address, Data: append([]byte(nil), data...)}
	for range n {
		topic, err := f.Stack.pop()
		if err != nil {
			return err
		}
		l.Topics = append(l.Topics, crypto.Hash(topic.Bytes32()))
	}
	if err := f.useGas(375*uint64(n+1) + 8*uint64(len(data))); err != nil {
		return err
	}
	f.State.AddLog(l)
	return nil
}

func (f *Frame) exp() error {
	base, err := f.Stack.pop()
	if err != nil {
		return err
	}
	exponent, err := f.Stack.pop()
	if err != nil {
		return err
	}
	if err := f.useGas(10 + 50*uint64(exponent.ByteLen())); err != nil {
		return err
	}
	var z uint256.Int
	z.Exp(&base, &exponent)
	return f.Stack.push(z)
}
