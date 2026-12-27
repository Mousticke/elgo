package evm

import "github.com/holiman/uint256"

const (
	STOP       = 0x00
	ADD        = 0x01
	MUL        = 0x02
	SUB        = 0x03
	DIV        = 0x04
	SDIV       = 0x05
	MOD        = 0x06
	SMOD       = 0x07
	ADDMOD     = 0x08
	MULMOD     = 0x09
	SIGNEXTEND = 0x0b
	LT         = 0x10
	GT         = 0x11
	SLT        = 0x12
	SGT        = 0x13
	EQ         = 0x14
	ISZERO     = 0x15
	AND        = 0x16
	OR         = 0x17
	XOR        = 0x18
	NOT        = 0x19
	BYTE       = 0x1a
	SHL        = 0x1b
	SHR        = 0x1c
	SAR        = 0x1d
	POP        = 0x50
	PUSH0      = 0x5f
	PUSH1      = 0x60
	PUSH2      = 0x61
	PUSH32     = 0x7f
	DUP1       = 0x80
	DUP16      = 0x8f
	SWAP1      = 0x90
	SWAP16     = 0x9f
)

// binaryOp dépile a (le sommet) puis b, et empile z.
type binaryOp struct {
	gas uint64
	fn  func(z, a, b *uint256.Int)
}

var binaryOps = map[byte]binaryOp{
	ADD:        {3, func(z, a, b *uint256.Int) { z.Add(a, b) }},
	MUL:        {5, func(z, a, b *uint256.Int) { z.Mul(a, b) }},
	SUB:        {3, func(z, a, b *uint256.Int) { z.Sub(a, b) }},
	DIV:        {5, func(z, a, b *uint256.Int) { z.Div(a, b) }}, // x/0 = 0
	SDIV:       {5, func(z, a, b *uint256.Int) { z.SDiv(a, b) }},
	MOD:        {5, func(z, a, b *uint256.Int) { z.Mod(a, b) }},
	SMOD:       {5, func(z, a, b *uint256.Int) { z.SMod(a, b) }},
	SIGNEXTEND: {5, func(z, a, b *uint256.Int) { z.ExtendSign(b, a) }},
	LT:         {3, func(z, a, b *uint256.Int) { setBool(z, a.Lt(b)) }},
	GT:         {3, func(z, a, b *uint256.Int) { setBool(z, a.Gt(b)) }},
	SLT:        {3, func(z, a, b *uint256.Int) { setBool(z, a.Slt(b)) }},
	SGT:        {3, func(z, a, b *uint256.Int) { setBool(z, a.Sgt(b)) }},
	EQ:         {3, func(z, a, b *uint256.Int) { setBool(z, a.Eq(b)) }},
	AND:        {3, func(z, a, b *uint256.Int) { z.And(a, b) }},
	OR:         {3, func(z, a, b *uint256.Int) { z.Or(a, b) }},
	XOR:        {3, func(z, a, b *uint256.Int) { z.Xor(a, b) }},
	BYTE:       {3, func(z, a, b *uint256.Int) { z.Set(b).Byte(a) }},
	// Pour les décalages, a est le nombre de bits et b la valeur.
	SHL: {3, func(z, a, b *uint256.Int) {
		if a.LtUint64(256) {
			z.Lsh(b, uint(a.Uint64()))
		}
	}},
	SHR: {3, func(z, a, b *uint256.Int) {
		if a.LtUint64(256) {
			z.Rsh(b, uint(a.Uint64()))
		}
	}},
	SAR: {3, func(z, a, b *uint256.Int) {
		n := uint(256) // au-delà, seul le signe reste
		if a.LtUint64(256) {
			n = uint(a.Uint64())
		}
		z.SRsh(b, n)
	}},
}

func setBool(z *uint256.Int, v bool) {
	if v {
		z.SetOne()
	}
}
