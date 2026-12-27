package trie

import "bytes"

// node peut être nil, *leafNode, *extNode ou *branchNode.
type node interface{}

type leafNode struct {
	path  []byte // nibbles restants
	value []byte
}

type extNode struct {
	path  []byte // nibbles partagés
	child node   // toujours une branche
}

type branchNode struct {
	children [16]node
	value    []byte // valeur d'une clé qui s'arrête ici
}

// Trie est un arbre vide tant que root vaut nil.
type Trie struct {
	root node
}

// Put ajoute ou remplace une valeur.
// Une valeur vide signifie "supprimer" : nous le ferons plus tard.
func (t *Trie) Put(key, value []byte) {
	if len(value) == 0 {
		return
	}
	// On copie la valeur pour que l'appelant ne puisse pas la modifier ensuite.
	v := append([]byte(nil), value...)
	t.root = insert(t.root, keyToNibbles(key), v)
}

// Get cherche la valeur d'une clé.
func (t *Trie) Get(key []byte) ([]byte, bool) {
	return get(t.root, keyToNibbles(key))
}

// insert renvoie le nœud qui remplace n après l'ajout.
func insert(n node, path, value []byte) node {
	switch n := n.(type) {
	case nil: // place libre
		return &leafNode{path, value}

	case *leafNode:
		p := commonPrefix(n.path, path)
		if p == len(n.path) && p == len(path) { // même clé
			n.value = value
			return n
		}
		b := &branchNode{}
		b.add(n.path[p:], n.value)
		b.add(path[p:], value)
		return withPrefix(path[:p], b)

	case *extNode:
		p := commonPrefix(n.path, path)
		if p == len(n.path) { // on traverse l'extension
			n.child = insert(n.child, path[p:], value)
			return n
		}
		// La nouvelle clé diverge au milieu : on coupe l'extension.
		b := &branchNode{}
		b.children[n.path[p]] = withPrefix(n.path[p+1:], n.child)
		b.add(path[p:], value)
		return withPrefix(path[:p], b)

	case *branchNode:
		n.add(path, value)
		return n
	}
	panic("trie: type de nœud inconnu")
}

// add place une valeur sous une branche.
func (b *branchNode) add(path, value []byte) {
	if len(path) == 0 {
		b.value = value
		return
	}
	i := path[0]
	b.children[i] = insert(b.children[i], path[1:], value)
}

// withPrefix ajoute une extension seulement si le préfixe n'est pas vide.
func withPrefix(prefix []byte, child node) node {
	if len(prefix) == 0 {
		return child
	}
	return &extNode{prefix, child}
}

func get(n node, path []byte) ([]byte, bool) {
	switch n := n.(type) {
	case *leafNode:
		if bytes.Equal(n.path, path) {
			return n.value, true
		}
	case *extNode:
		if bytes.HasPrefix(path, n.path) {
			return get(n.child, path[len(n.path):])
		}
	case *branchNode:
		if len(path) == 0 {
			return n.value, n.value != nil
		}
		return get(n.children[path[0]], path[1:])
	}
	return nil, false
}
