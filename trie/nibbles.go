// Package trie implémente le Merkle Patricia Trie d'Ethereum.
package trie

import "errors"

var ErrBadPath = errors.New("trie: chemin compact invalide")

// keyToNibbles coupe chaque octet en deux demi-octets (0 à 15).
func keyToNibbles(key []byte) []byte {
	out := make([]byte, 0, len(key)*2)
	for _, b := range key {
		out = append(out, b>>4, b&0x0f)
	}
	return out
}

// compactEncode range un chemin en octets (encodage "hex-prefix").
// Le premier demi-octet est un drapeau : +2 pour une feuille, +1 si impair.
func compactEncode(path []byte, isLeaf bool) []byte {
	var flag byte
	if isLeaf {
		flag = 2
	}

	var first byte
	if len(path)%2 == 1 {
		// Impair : le premier nibble partage l'octet du drapeau.
		first = (flag+1)<<4 | path[0]
		path = path[1:]
	} else {
		// Pair : on complète avec un zéro.
		first = flag << 4
	}

	out := []byte{first}
	for i := 0; i < len(path); i += 2 {
		out = append(out, path[i]<<4|path[i+1])
	}
	return out
}

// compactDecode fait l'opération inverse.
func compactDecode(data []byte) (path []byte, isLeaf bool, err error) {
	if len(data) == 0 {
		return nil, false, ErrBadPath
	}
	nibbles := keyToNibbles(data)
	flag := nibbles[0]
	if flag > 3 {
		return nil, false, ErrBadPath
	}
	odd := flag%2 == 1
	if !odd && nibbles[1] != 0 {
		return nil, false, ErrBadPath
	}
	if odd {
		return nibbles[1:], flag >= 2, nil
	}
	return nibbles[2:], flag >= 2, nil
}

// commonPrefix compte les nibbles identiques au début de a et de b.
func commonPrefix(a, b []byte) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}
