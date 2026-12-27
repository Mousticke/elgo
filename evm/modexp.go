package evm

import "math/big"

// modexp calcule base^exp mod m (précompilé 0x05).
type modexp struct {
	baseLen, expLen, modLen uint64
	data                    []byte // tout ce qui suit les trois longueurs
}

func parseModexp(input []byte) (m modexp, err error) {
	header := rightPad(input, 96)
	var lens [3]uint64
	for i := range lens {
		v := new(big.Int).SetBytes(header[32*i : 32*i+32])
		if !v.IsUint64() || v.Uint64() > 1024 { // EIP-7823
			return m, ErrPrecompileInput
		}
		lens[i] = v.Uint64()
	}
	m.baseLen, m.expLen, m.modLen = lens[0], lens[1], lens[2]
	if len(input) > 96 {
		m.data = input[96:]
	}
	return m, nil
}

// part lit un nombre de size octets, complété par des zéros à droite.
func (m modexp) part(offset, size uint64) *big.Int {
	out := make([]byte, size)
	if offset < uint64(len(m.data)) {
		copy(out, m.data[offset:])
	}
	return new(big.Int).SetBytes(out)
}

// gas suit les règles d'Osaka (EIP-7883).
func (m modexp) gas() uint64 {
	complexity := uint64(16)
	if longest := max(m.baseLen, m.modLen); longest > 32 {
		words := (longest + 7) / 8
		complexity = 2 * words * words
	}
	head := m.part(m.baseLen, min(m.expLen, 32))
	var iterations uint64
	if bits := head.BitLen(); bits > 0 {
		iterations = uint64(bits - 1)
	}
	if m.expLen > 32 {
		iterations += 16 * (m.expLen - 32)
	}
	return max(500, complexity*max(iterations, 1))
}

func (m modexp) run() []byte {
	out := make([]byte, m.modLen)
	mod := m.part(m.baseLen+m.expLen, m.modLen)
	if mod.Sign() == 0 {
		return out
	}
	base := m.part(0, m.baseLen)
	exp := m.part(m.baseLen, m.expLen)
	return new(big.Int).Exp(base, exp, mod).FillBytes(out)
}
