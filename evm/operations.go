package evm

import "github.com/holiman/uint256"

func (f *Frame) binary(op binaryOp) error {
	if err := f.useGas(op.gas); err != nil {
		return err
	}
	a, err := f.Stack.pop()
	if err != nil {
		return err
	}
	b, err := f.Stack.pop()
	if err != nil {
		return err
	}
	var z uint256.Int // vaut 0 au départ
	op.fn(&z, &a, &b)
	return f.Stack.push(z)
}

// unary couvre ISZERO et NOT.
func (f *Frame) unary(fn func(z, a *uint256.Int)) error {
	if err := f.useGas(3); err != nil {
		return err
	}
	a, err := f.Stack.pop()
	if err != nil {
		return err
	}
	var z uint256.Int
	fn(&z, &a)
	return f.Stack.push(z)
}

// modular couvre ADDMOD et MULMOD : (a op b) mod m.
func (f *Frame) modular(op byte) error {
	if err := f.useGas(8); err != nil {
		return err
	}
	a, err := f.Stack.pop()
	if err != nil {
		return err
	}
	b, err := f.Stack.pop()
	if err != nil {
		return err
	}
	m, err := f.Stack.pop()
	if err != nil {
		return err
	}
	var z uint256.Int
	if op == ADDMOD {
		z.AddMod(&a, &b, &m)
	} else {
		z.MulMod(&a, &b, &m)
	}
	return f.Stack.push(z)
}

// push empile les n octets qui suivent l'instruction (PUSH0 à PUSH32).
func (f *Frame) push(n int) error {
	cost := uint64(3)
	if n == 0 {
		cost = 2
	}
	if err := f.useGas(cost); err != nil {
		return err
	}
	// Les octets manquants à la fin du code valent 0.
	buf := make([]byte, n)
	if f.pc < len(f.Code) {
		copy(buf, f.Code[f.pc:])
	}
	f.pc += n

	var v uint256.Int
	v.SetBytes(buf)
	return f.Stack.push(v)
}

func (f *Frame) popOp() error {
	if err := f.useGas(2); err != nil {
		return err
	}
	_, err := f.Stack.pop()
	return err
}

// dup recopie le n-ième élément (1 = le sommet) au sommet.
func (f *Frame) dup(n int) error {
	if err := f.useGas(3); err != nil {
		return err
	}
	size := len(f.Stack.data)
	if size < n {
		return ErrStackUnderflow
	}
	return f.Stack.push(f.Stack.data[size-n])
}

// swap échange le sommet avec l'élément situé n places plus bas.
func (f *Frame) swap(n int) error {
	if err := f.useGas(3); err != nil {
		return err
	}
	d := f.Stack.data
	top := len(d) - 1
	if top < n {
		return ErrStackUnderflow
	}
	d[top], d[top-n] = d[top-n], d[top]
	return nil
}
