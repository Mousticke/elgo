package block

import (
	"elgo/crypto"
	"elgo/rlp"
	"elgo/state"
	"elgo/trie"
)

// ListRoot est la racine d'un trie dont les clés sont les positions 0, 1, 2...
func ListRoot(values [][]byte) crypto.Hash {
	var t trie.Trie
	for i, v := range values {
		t.Put(rlp.EncodeUint(uint64(i)), v)
	}
	return t.Hash()
}

// Bloom est un résumé de 2048 bits des logs, pour les recherches rapides.
type Bloom [256]byte

// add positionne 3 bits choisis par le hash de data.
func (b *Bloom) add(data []byte) {
	h := crypto.Keccak256(data)
	for i := 0; i < 6; i += 2 {
		bit := (int(h[i])<<8 | int(h[i+1])) & 2047
		b[255-bit/8] |= 1 << (bit % 8)
	}
}

// Merge ajoute les bits d'un autre filtre.
func (b *Bloom) Merge(o Bloom) {
	for i := range b {
		b[i] |= o[i]
	}
}

// Receipt encode le reçu d'une transaction et renvoie aussi son bloom.
func Receipt(txType byte, success bool, cumulativeGas uint64, logs []state.Log) ([]byte, Bloom) {
	var bloom Bloom
	var items [][]byte
	for _, l := range logs {
		bloom.add(l.Address[:])
		var topics [][]byte
		for _, t := range l.Topics {
			bloom.add(t[:])
			topics = append(topics, rlp.EncodeBytes(t[:]))
		}
		items = append(items, rlp.EncodeList(
			rlp.EncodeBytes(l.Address[:]), rlp.EncodeList(topics...), rlp.EncodeBytes(l.Data)))
	}
	var status uint64
	if success {
		status = 1
	}
	enc := rlp.EncodeList(rlp.EncodeUint(status), rlp.EncodeUint(cumulativeGas),
		rlp.EncodeBytes(bloom[:]), rlp.EncodeList(items...))
	if txType != 0 {
		enc = append([]byte{txType}, enc...)
	}
	return enc, bloom
}
