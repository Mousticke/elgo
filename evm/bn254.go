package evm

import (
	"math/big"

	"github.com/consensys/gnark-crypto/ecc/bn254"
)

// Courbe BN254 (précompilés 0x06 à 0x08), utilisée par les preuves zk.

func bnG1(in []byte) (p bn254.G1Affine, ok bool) {
	ok = p.X.SetBytesCanonical(in[:32]) == nil &&
		p.Y.SetBytesCanonical(in[32:64]) == nil && p.IsOnCurve()
	return p, ok
}

// G2 : la partie imaginaire vient en premier.
func bnG2(in []byte) (p bn254.G2Affine, ok bool) {
	ok = p.X.A1.SetBytesCanonical(in[:32]) == nil &&
		p.X.A0.SetBytesCanonical(in[32:64]) == nil &&
		p.Y.A1.SetBytesCanonical(in[64:96]) == nil &&
		p.Y.A0.SetBytesCanonical(in[96:128]) == nil &&
		p.IsOnCurve() && p.IsInSubGroup()
	return p, ok
}

func bnEncode(p *bn254.G1Affine) []byte {
	x, y := p.X.Bytes(), p.Y.Bytes()
	return append(x[:], y[:]...)
}

func bnAdd(input []byte) ([]byte, error) {
	in := rightPad(input, 128)
	a, ok1 := bnG1(in[0:64])
	b, ok2 := bnG1(in[64:128])
	if !ok1 || !ok2 {
		return nil, ErrPrecompileInput
	}
	return bnEncode(a.Add(&a, &b)), nil
}

func bnMul(input []byte) ([]byte, error) {
	in := rightPad(input, 96)
	p, ok := bnG1(in[0:64])
	if !ok {
		return nil, ErrPrecompileInput
	}
	return bnEncode(p.ScalarMultiplication(&p, new(big.Int).SetBytes(in[64:96]))), nil
}

func bnPairing(in []byte) ([]byte, error) {
	if len(in)%192 != 0 {
		return nil, ErrPrecompileInput
	}
	var g1 []bn254.G1Affine
	var g2 []bn254.G2Affine
	for ; len(in) > 0; in = in[192:] {
		p, ok1 := bnG1(in[0:64])
		q, ok2 := bnG2(in[64:192])
		if !ok1 || !ok2 {
			return nil, ErrPrecompileInput
		}
		g1, g2 = append(g1, p), append(g2, q)
	}
	ok := true // aucune paire : vrai
	if len(g1) > 0 {
		var err error
		if ok, err = bn254.PairingCheck(g1, g2); err != nil {
			return nil, ErrPrecompileInput
		}
	}
	return boolWord(ok), nil
}

func boolWord(v bool) []byte {
	out := make([]byte, 32)
	if v {
		out[31] = 1
	}
	return out
}
