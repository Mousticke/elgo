package trie

import (
	"bytes"
	"fmt"

	"elgo/crypto"
)

// node peut être nil, hashNode, *leafNode, *extNode ou *branchNode.
type node interface{}

// hashNode est un nœud resté sur disque : on n'en connaît que le hash.
type hashNode crypto.Hash

type leafNode struct {
	path  []byte // nibbles restants
	value []byte
}

type extNode struct {
	path  []byte // nibbles partagés
	child node   // une branche, ou son hash
}

type branchNode struct {
	children [16]node
	value    []byte // valeur d'une clé qui s'arrête ici
}

// Trie{} est un arbre vide en mémoire.
type Trie struct {
	root node
	db   Database // nil : rien n'est sur disque
}

// Open rouvre un trie enregistré, à partir de sa racine. Rien n'est lu
// tant qu'on n'en a pas besoin.
func Open(db Database, root crypto.Hash) *Trie {
	t := &Trie{db: db}
	if root != new(Trie).Hash() {
		t.root = hashNode(root)
	}
	return t
}

// Put ajoute ou remplace une valeur. Une valeur vide supprime la clé.
// L'erreur ne peut venir que de la base ; après une erreur, abandonner le trie.
func (t *Trie) Put(key, value []byte) error {
	var root node
	var err error
	if len(value) == 0 {
		root, _, err = t.remove(t.root, keyToNibbles(key))
	} else {
		v := append([]byte(nil), value...)
		root, err = t.insert(t.root, keyToNibbles(key), v)
	}
	if err == nil {
		t.root = root
	}
	return err
}

// Lookup renvoie la valeur d'une clé, ou nil si elle est absente.
func (t *Trie) Lookup(key []byte) ([]byte, error) {
	return t.lookup(t.root, keyToNibbles(key))
}

// Get est la forme pratique de Lookup pour un trie en mémoire.
func (t *Trie) Get(key []byte) ([]byte, bool) {
	v, err := t.Lookup(key)
	return v, err == nil && v != nil
}

// resolve charge le nœud s'il n'est connu que par son hash.
func (t *Trie) resolve(n node) (node, error) {
	h, ok := n.(hashNode)
	if !ok {
		return n, nil
	}
	if t.db == nil {
		return nil, ErrMissingNode
	}
	encoded, err := t.db.Get(crypto.Hash(h))
	if err != nil {
		return nil, fmt.Errorf("nœud %x : %w", h, err)
	}
	// On vérifie que le disque rend bien ce qui était demandé.
	if crypto.Keccak256(encoded) != crypto.Hash(h) {
		return nil, ErrBadNode
	}
	return decodeNode(encoded)
}

// insert renvoie le nœud qui remplace n après l'ajout.
func (t *Trie) insert(n node, path, value []byte) (node, error) {
	n, err := t.resolve(n)
	if err != nil {
		return nil, err
	}
	switch n := n.(type) {
	case nil: // place libre
		return &leafNode{path, value}, nil

	case *leafNode:
		p := commonPrefix(n.path, path)
		if p == len(n.path) && p == len(path) { // même clé
			n.value = value
			return n, nil
		}
		b := &branchNode{}
		if err := t.add(b, n.path[p:], n.value); err != nil {
			return nil, err
		}
		if err := t.add(b, path[p:], value); err != nil {
			return nil, err
		}
		return withPrefix(path[:p], b), nil

	case *extNode:
		p := commonPrefix(n.path, path)
		if p == len(n.path) { // on traverse l'extension
			n.child, err = t.insert(n.child, path[p:], value)
			return n, err
		}
		// La nouvelle clé diverge au milieu : on coupe l'extension.
		b := &branchNode{}
		b.children[n.path[p]] = withPrefix(n.path[p+1:], n.child)
		if err := t.add(b, path[p:], value); err != nil {
			return nil, err
		}
		return withPrefix(path[:p], b), nil

	case *branchNode:
		return n, t.add(n, path, value)
	}
	panic("trie: type de nœud inconnu")
}

// add place une valeur sous une branche.
func (t *Trie) add(b *branchNode, path, value []byte) error {
	if len(path) == 0 {
		b.value = value
		return nil
	}
	i := path[0]
	child, err := t.insert(b.children[i], path[1:], value)
	b.children[i] = child
	return err
}

// remove supprime une clé. changed indique si elle existait.
func (t *Trie) remove(n node, path []byte) (result node, changed bool, err error) {
	resolved, err := t.resolve(n)
	if err != nil {
		return nil, false, err
	}
	switch r := resolved.(type) {
	case *leafNode:
		if bytes.Equal(r.path, path) {
			return nil, true, nil
		}
	case *extNode:
		if !bytes.HasPrefix(path, r.path) {
			break
		}
		child, changed, err := t.remove(r.child, path[len(r.path):])
		if err != nil || !changed {
			return n, false, err
		}
		merged, err := t.merge(r.path, child)
		return merged, true, err
	case *branchNode:
		if len(path) == 0 {
			if r.value == nil {
				break
			}
			r.value = nil
		} else {
			i := path[0]
			child, changed, err := t.remove(r.children[i], path[1:])
			if err != nil || !changed {
				return n, false, err
			}
			r.children[i] = child
		}
		collapsed, err := t.collapse(r)
		return collapsed, true, err
	}
	return n, false, nil
}

// collapse simplifie une branche devenue inutile. Un même contenu doit
// toujours donner le même arbre, donc la même racine.
func (t *Trie) collapse(b *branchNode) (node, error) {
	count, last := 0, 0
	for i, c := range b.children {
		if c != nil {
			count, last = count+1, i
		}
	}
	switch {
	case count == 0:
		return &leafNode{[]byte{}, b.value}, nil
	case count == 1 && b.value == nil:
		return t.merge([]byte{byte(last)}, b.children[last])
	}
	return b, nil
}

// merge recolle un préfixe devant un nœud.
func (t *Trie) merge(prefix []byte, child node) (node, error) {
	child, err := t.resolve(child)
	if err != nil {
		return nil, err
	}
	join := func(rest []byte) []byte { return append(append([]byte{}, prefix...), rest...) }
	switch c := child.(type) {
	case *leafNode:
		return &leafNode{join(c.path), c.value}, nil
	case *extNode:
		return &extNode{join(c.path), c.child}, nil
	}
	return &extNode{join(nil), child}, nil
}

// withPrefix ajoute une extension seulement si le préfixe n'est pas vide.
func withPrefix(prefix []byte, child node) node {
	if len(prefix) == 0 {
		return child
	}
	return &extNode{prefix, child}
}

func (t *Trie) lookup(n node, path []byte) ([]byte, error) {
	n, err := t.resolve(n)
	if err != nil {
		return nil, err
	}
	switch n := n.(type) {
	case *leafNode:
		if bytes.Equal(n.path, path) {
			return n.value, nil
		}
	case *extNode:
		if bytes.HasPrefix(path, n.path) {
			return t.lookup(n.child, path[len(n.path):])
		}
	case *branchNode:
		if len(path) == 0 {
			return n.value, nil
		}
		return t.lookup(n.children[path[0]], path[1:])
	}
	return nil, nil
}
