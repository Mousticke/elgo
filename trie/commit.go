package trie

import (
	"elgo/crypto"
	"elgo/rlp"
)

// Commit écrit les nœuds en mémoire dans la base et renvoie la racine.
// Les anciens nœuds restent : une ancienne racine reste lisible.
func (t *Trie) Commit() (crypto.Hash, error) {
	root := t.Hash()
	if _, saved := t.root.(hashNode); t.root == nil || saved {
		return root, nil
	}
	if err := t.save(t.root); err != nil {
		return root, err
	}
	if err := t.db.Put(root, encodeNode(t.root)); err != nil {
		return root, err
	}
	t.root = hashNode(root) // libère la mémoire
	return root, nil
}

// save écrit les descendants qu'un parent désigne par leur hash.
func (t *Trie) save(n node) error {
	var children []node
	switch n := n.(type) {
	case *extNode:
		children = []node{n.child}
	case *branchNode:
		children = n.children[:]
	}
	for _, c := range children {
		if _, saved := c.(hashNode); c == nil || saved {
			continue
		}
		if err := t.save(c); err != nil {
			return err
		}
		if enc := encodeNode(c); len(enc) >= 32 {
			if err := t.db.Put(crypto.Keccak256(enc), enc); err != nil {
				return err
			}
		}
	}
	return nil
}

// decodeNode fait l'inverse de encodeNode.
func decodeNode(encoded []byte) (node, error) {
	item, err := rlp.Decode(encoded)
	if err != nil {
		return nil, ErrBadNode
	}
	return nodeFromItem(item)
}

func nodeFromItem(item rlp.Item) (node, error) {
	switch {
	case item.IsList && len(item.Items) == 2:
		path, isLeaf, err := compactDecode(item.Items[0].Data)
		if err != nil {
			return nil, ErrBadNode
		}
		if isLeaf {
			return &leafNode{path, item.Items[1].Data}, nil
		}
		child, err := refFromItem(item.Items[1])
		if err != nil || child == nil {
			return nil, ErrBadNode
		}
		return &extNode{path, child}, nil

	case item.IsList && len(item.Items) == 17:
		b := &branchNode{}
		for i := range b.children {
			child, err := refFromItem(item.Items[i])
			if err != nil {
				return nil, err
			}
			b.children[i] = child
		}
		if v := item.Items[16].Data; len(v) > 0 {
			b.value = v
		}
		return b, nil
	}
	return nil, ErrBadNode
}

// refFromItem lit la façon dont un parent désigne son enfant.
func refFromItem(item rlp.Item) (node, error) {
	switch {
	case item.IsList: // petit nœud inclus dans le parent
		return nodeFromItem(item)
	case len(item.Data) == 0:
		return nil, nil
	case len(item.Data) == 32:
		return hashNode(item.Data), nil
	}
	return nil, ErrBadNode
}
