// Package rlp implémente l'encodage RLP (Recursive Length Prefix),
// la sérialisation des transactions, des en-têtes et des nœuds du trie.
package rlp

import (
	"encoding/binary"
	"math/bits"
)

/*
RLP ne connaît que deux choses, des chaînes d'octets et des listes. Dans encode.go, tout repose sur le premier octet :
Premier octet		Signification
00 à 7f				l'octet lui-même
80 à bf				une chaîne
c0 à ff				une liste
*/

// EncodeBytes encode une chaîne d'octets.
func EncodeBytes(b []byte) []byte {

	// Un octet seul inférieur à 0x80 est son propre encodage.
	if len(b) == 1 && b[0] < 0x80 {
		return b
	}
	return append(header(0x80, len(b)), b...)
}

// EncodeUint encode un entier en big-endian, sans zéros en tête.
// Zéro devient la chaîne vide.
func EncodeUint(x uint64) []byte {
	return EncodeBytes(minimalBytes(x))
}

// EncodeList encode une liste dont les éléments sont DÉJÀ encodés en RLP.
func EncodeList(elements ...[]byte) []byte {
	size := 0
	for _, it := range elements {
		size += len(it)
	}

	out := header(0xc0, size)
	for _, it := range elements {
		out = append(out, it...)
	}
	return out
}

// header construit le préfixe : offset 0x80 (chaîne) ou 0xc0 (liste).
func header(offset byte, size int) []byte {
	if size <= 55 {
		return []byte{offset + byte(size)}
	}

	n := minimalBytes(uint64(size))
	return append([]byte{offset + 55 + byte(len(n))}, n...)
}

func minimalBytes(x uint64) []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], x)
	return buf[8-(bits.Len64(x)+7)/8:]
}
