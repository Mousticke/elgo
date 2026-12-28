package trie

import (
	"elgo/crypto"
	"elgo/rlp"
)

// Hash renvoie la racine du trie.
// La racine est toujours hashée, même si elle est petite.
func (t *Trie) Hash() crypto.Hash {
	if h, ok := t.root.(hashNode); ok {
		return crypto.Hash(h)
	}
	return crypto.Keccak256(encodeNode(t.root))
}

// encodeNode transforme un nœud en RLP.
func encodeNode(n node) []byte {
	switch n := n.(type) {
	case nil:
		return rlp.EncodeBytes(nil)

	case *leafNode:
		return rlp.EncodeList(
			rlp.EncodeBytes(compactEncode(n.path, true)),
			rlp.EncodeBytes(n.value),
		)

	case *extNode:
		return rlp.EncodeList(
			rlp.EncodeBytes(compactEncode(n.path, false)),
			reference(n.child),
		)

	case *branchNode:
		items := make([][]byte, 0, 17)
		for _, child := range n.children {
			items = append(items, reference(child))
		}
		items = append(items, rlp.EncodeBytes(n.value))
		return rlp.EncodeList(items...)
	}
	panic("trie: type de nœud inconnu")
}

// reference dit comment un parent désigne son enfant.
func reference(n node) []byte {
	if h, ok := n.(hashNode); ok {
		return rlp.EncodeBytes(h[:])
	}
	enc := encodeNode(n)
	if len(enc) < 32 {
		return enc // petit nœud (ou vide) : inclus tel quel
	}
	h := crypto.Keccak256(enc)
	return rlp.EncodeBytes(h[:])
}
