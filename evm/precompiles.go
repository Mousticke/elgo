package evm

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"

	"elgo/crypto"
	"elgo/state"

	"golang.org/x/crypto/ripemd160"
)

var ErrPrecompileInput = errors.New("evm: entrée de précompilé invalide")

// RunPrecompile exécute un précompilé et renvoie sa sortie et le gas restant.
// En cas d'erreur, tout le gas est perdu.
func RunPrecompile(addr state.Address, input []byte, gas uint64) ([]byte, uint64, error) {
	words := uint64((len(input) + 31) / 32)
	var cost uint64
	var run func() []byte

	switch n := int(addr[18])<<8 | int(addr[19]); n {
	case 0x01:
		cost, run = 3000, func() []byte { return ecrecover(input) }
	case 0x02:
		cost, run = 60+12*words, func() []byte { h := sha256.Sum256(input); return h[:] }
	case 0x03:
		cost, run = 600+120*words, func() []byte {
			h := ripemd160.New()
			h.Write(input)
			return h.Sum(make([]byte, 12)) // 12 zéros puis 20 octets
		}
	case 0x04:
		cost, run = 15+3*words, func() []byte { return append([]byte(nil), input...) }
	case 0x05:
		m, err := parseModexp(input)
		if err != nil {
			return nil, 0, err
		}
		cost, run = m.gas(), m.run
	case 0x100:
		cost, run = 6900, func() []byte { return p256Verify(input) }
	default:
		return nil, 0, fmt.Errorf("%w : précompilé 0x%x", ErrUnsupported, n)
	}

	if gas < cost {
		return nil, 0, ErrOutOfGas
	}
	return run(), gas - cost, nil
}

// rightPad complète l'entrée avec des zéros jusqu'à au moins n octets.
func rightPad(in []byte, n int) []byte {
	out := make([]byte, max(n, len(in)))
	copy(out, in)
	return out
}

// ecrecover renvoie l'adresse du signataire, ou rien si la signature est fausse.
func ecrecover(input []byte) []byte {
	in := rightPad(input, 128)
	v := new(big.Int).SetBytes(in[32:64])
	if !v.IsUint64() || (v.Uint64() != 27 && v.Uint64() != 28) {
		return nil
	}
	r := new(big.Int).SetBytes(in[64:96])
	s := new(big.Int).SetBytes(in[96:128])
	addr, err := crypto.Ecrecover(crypto.Hash(in[:32]), r, s, byte(v.Uint64()-27))
	if err != nil {
		return nil
	}
	out := make([]byte, 32)
	copy(out[12:], addr[:])
	return out
}

// p256Verify vérifie une signature sur la courbe P-256 (EIP-7951).
func p256Verify(in []byte) []byte {
	if len(in) != 160 {
		return nil
	}
	num := func(i int) *big.Int { return new(big.Int).SetBytes(in[32*i : 32*i+32]) }
	r, s, x, y := num(1), num(2), num(3), num(4)
	curve := elliptic.P256()
	p := curve.Params().P
	if x.Cmp(p) >= 0 || y.Cmp(p) >= 0 || !curve.IsOnCurve(x, y) {
		return nil
	}
	if !ecdsa.Verify(&ecdsa.PublicKey{Curve: curve, X: x, Y: y}, in[:32], r, s) {
		return nil
	}
	out := make([]byte, 32)
	out[31] = 1
	return out
}
