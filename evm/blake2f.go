package evm

import (
	"encoding/binary"
	"math/bits"
)

// Précompilé 0x09 : la fonction de compression de BLAKE2b (EIP-152).

var blakeIV = [8]uint64{
	0x6a09e667f3bcc908, 0xbb67ae8584caa73b, 0x3c6ef372fe94f82b, 0xa54ff53a5f1d36f1,
	0x510e527fade682d1, 0x9b05688c2b3e6c1f, 0x1f83d9abfb41bd6b, 0x5be0cd19137e2179,
}

var blakeSigma = [10][16]byte{
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
	{14, 10, 4, 8, 9, 15, 13, 6, 1, 12, 0, 2, 11, 7, 5, 3},
	{11, 8, 12, 0, 5, 2, 15, 13, 10, 14, 3, 6, 7, 1, 9, 4},
	{7, 9, 3, 1, 13, 12, 11, 14, 2, 6, 5, 10, 4, 0, 15, 8},
	{9, 0, 5, 7, 2, 4, 10, 15, 14, 1, 11, 12, 6, 8, 3, 13},
	{2, 12, 6, 10, 0, 11, 8, 3, 4, 13, 7, 5, 15, 14, 1, 9},
	{12, 5, 1, 15, 14, 13, 4, 10, 0, 7, 6, 3, 9, 2, 8, 11},
	{13, 11, 7, 14, 12, 1, 3, 9, 5, 0, 15, 4, 8, 6, 2, 10},
	{6, 15, 14, 9, 11, 3, 0, 8, 12, 2, 13, 7, 1, 4, 10, 5},
	{10, 2, 8, 4, 7, 6, 1, 5, 15, 11, 9, 14, 3, 12, 13, 0},
}

// L'entrée fait exactement 213 octets.
func blake2f(in []byte) []byte {
	rounds := binary.BigEndian.Uint32(in)
	word := func(off int) uint64 { return binary.LittleEndian.Uint64(in[off:]) }

	var h, v [8]uint64
	var m, w [16]uint64
	for i := range h {
		h[i] = word(4 + 8*i)
	}
	for i := range m {
		m[i] = word(68 + 8*i)
	}
	v = blakeIV
	copy(w[:8], h[:])
	copy(w[8:], v[:])
	w[12] ^= word(196)
	w[13] ^= word(204)
	if in[212] == 1 {
		w[14] = ^w[14]
	}

	mix := func(a, b, c, d int, x, y uint64) {
		w[a] += w[b] + x
		w[d] = bits.RotateLeft64(w[d]^w[a], -32)
		w[c] += w[d]
		w[b] = bits.RotateLeft64(w[b]^w[c], -24)
		w[a] += w[b] + y
		w[d] = bits.RotateLeft64(w[d]^w[a], -16)
		w[c] += w[d]
		w[b] = bits.RotateLeft64(w[b]^w[c], -63)
	}
	for i := range rounds {
		s := &blakeSigma[i%10]
		mix(0, 4, 8, 12, m[s[0]], m[s[1]])
		mix(1, 5, 9, 13, m[s[2]], m[s[3]])
		mix(2, 6, 10, 14, m[s[4]], m[s[5]])
		mix(3, 7, 11, 15, m[s[6]], m[s[7]])
		mix(0, 5, 10, 15, m[s[8]], m[s[9]])
		mix(1, 6, 11, 12, m[s[10]], m[s[11]])
		mix(2, 7, 8, 13, m[s[12]], m[s[13]])
		mix(3, 4, 9, 14, m[s[14]], m[s[15]])
	}

	out := make([]byte, 64)
	for i := range h {
		binary.LittleEndian.PutUint64(out[8*i:], h[i]^w[i]^w[i+8])
	}
	return out
}
