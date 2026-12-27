package evm

import (
	"github.com/consensys/gnark-crypto/ecc"
	bls "github.com/consensys/gnark-crypto/ecc/bls12-381"
	"github.com/consensys/gnark-crypto/ecc/bls12-381/fp"
	"github.com/consensys/gnark-crypto/ecc/bls12-381/fr"
)

// Courbe BLS12-381 (précompilés 0x0b à 0x11, EIP-2537).
const (
	fpLen = 64  // 16 zéros puis 48 octets
	g1Len = 128 // x, y
	g2Len = 256 // x0, x1, y0, y1
)

// readFp lit un élément du corps ; les 16 octets de tête doivent être nuls.
func readFp(e *fp.Element, in []byte) bool {
	for _, b := range in[:16] {
		if b != 0 {
			return false
		}
	}
	return e.SetBytesCanonical(in[16:fpLen]) == nil
}

// subgroup demande en plus la vérification du sous-groupe (MSM et pairing).
func readG1(in []byte, subgroup bool) (p bls.G1Affine, ok bool) {
	ok = readFp(&p.X, in) && readFp(&p.Y, in[fpLen:]) &&
		p.IsOnCurve() && (!subgroup || p.IsInSubGroup())
	return p, ok
}

func readG2(in []byte, subgroup bool) (p bls.G2Affine, ok bool) {
	ok = readFp(&p.X.A0, in) && readFp(&p.X.A1, in[fpLen:]) &&
		readFp(&p.Y.A0, in[2*fpLen:]) && readFp(&p.Y.A1, in[3*fpLen:]) &&
		p.IsOnCurve() && (!subgroup || p.IsInSubGroup())
	return p, ok
}

func writeFp(out []byte, elements ...*fp.Element) []byte {
	for _, e := range elements {
		b := e.Bytes()
		out = append(append(out, make([]byte, 16)...), b[:]...)
	}
	return out
}

func writeG1(p *bls.G1Affine) []byte { return writeFp(nil, &p.X, &p.Y) }

func writeG2(p *bls.G2Affine) []byte { return writeFp(nil, &p.X.A0, &p.X.A1, &p.Y.A0, &p.Y.A1) }

func blsG1Add(in []byte) ([]byte, error) {
	if len(in) != 2*g1Len {
		return nil, ErrPrecompileInput
	}
	a, ok1 := readG1(in, false)
	b, ok2 := readG1(in[g1Len:], false)
	if !ok1 || !ok2 {
		return nil, ErrPrecompileInput
	}
	return writeG1(a.Add(&a, &b)), nil
}

func blsG2Add(in []byte) ([]byte, error) {
	if len(in) != 2*g2Len {
		return nil, ErrPrecompileInput
	}
	a, ok1 := readG2(in, false)
	b, ok2 := readG2(in[g2Len:], false)
	if !ok1 || !ok2 {
		return nil, ErrPrecompileInput
	}
	return writeG2(a.Add(&a, &b)), nil
}

// MSM : la somme des point[i] * scalaire[i].
func blsG1MSM(in []byte) ([]byte, error) {
	const size = g1Len + 32
	if len(in) == 0 || len(in)%size != 0 {
		return nil, ErrPrecompileInput
	}
	var points []bls.G1Affine
	var scalars []fr.Element
	for ; len(in) > 0; in = in[size:] {
		p, ok := readG1(in, true)
		if !ok {
			return nil, ErrPrecompileInput
		}
		var s fr.Element
		s.SetBytes(in[g1Len:size])
		points, scalars = append(points, p), append(scalars, s)
	}
	var sum bls.G1Affine
	if _, err := sum.MultiExp(points, scalars, ecc.MultiExpConfig{}); err != nil {
		return nil, ErrPrecompileInput
	}
	return writeG1(&sum), nil
}

func blsG2MSM(in []byte) ([]byte, error) {
	const size = g2Len + 32
	if len(in) == 0 || len(in)%size != 0 {
		return nil, ErrPrecompileInput
	}
	var points []bls.G2Affine
	var scalars []fr.Element
	for ; len(in) > 0; in = in[size:] {
		p, ok := readG2(in, true)
		if !ok {
			return nil, ErrPrecompileInput
		}
		var s fr.Element
		s.SetBytes(in[g2Len:size])
		points, scalars = append(points, p), append(scalars, s)
	}
	var sum bls.G2Affine
	if _, err := sum.MultiExp(points, scalars, ecc.MultiExpConfig{}); err != nil {
		return nil, ErrPrecompileInput
	}
	return writeG2(&sum), nil
}

func blsPairing(in []byte) ([]byte, error) {
	const size = g1Len + g2Len
	if len(in) == 0 || len(in)%size != 0 {
		return nil, ErrPrecompileInput
	}
	var g1 []bls.G1Affine
	var g2 []bls.G2Affine
	for ; len(in) > 0; in = in[size:] {
		p, ok1 := readG1(in, true)
		q, ok2 := readG2(in[g1Len:], true)
		if !ok1 || !ok2 {
			return nil, ErrPrecompileInput
		}
		g1, g2 = append(g1, p), append(g2, q)
	}
	ok, err := bls.PairingCheck(g1, g2)
	if err != nil {
		return nil, ErrPrecompileInput
	}
	return boolWord(ok), nil
}

func blsMapG1(in []byte) ([]byte, error) {
	var u fp.Element
	if len(in) != fpLen || !readFp(&u, in) {
		return nil, ErrPrecompileInput
	}
	p := bls.MapToG1(u)
	return writeG1(&p), nil
}

func blsMapG2(in []byte) ([]byte, error) {
	var u bls.G2Affine // on réutilise sa coordonnée X comme élément de Fp2
	if len(in) != 2*fpLen || !readFp(&u.X.A0, in) || !readFp(&u.X.A1, in[fpLen:]) {
		return nil, ErrPrecompileInput
	}
	p := bls.MapToG2(u.X)
	return writeG2(&p), nil
}
