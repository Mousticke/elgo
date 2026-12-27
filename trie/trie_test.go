package trie

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestShape(t *testing.T) {
	var tr Trie
	tr.Put([]byte{0xa7, 0x11}, []byte("un"))
	tr.Put([]byte{0xa7, 0xf9}, []byte("deux"))

	ext, ok := tr.root.(*extNode)
	if !ok || !bytes.Equal(ext.path, []byte{0xa, 0x7}) {
		t.Fatalf("extension a7 attendue, obtenu %#v", tr.root)
	}
	b, ok := ext.child.(*branchNode)
	if !ok || b.children[0x1] == nil || b.children[0xf] == nil {
		t.Fatalf("branche avec les cases 1 et f attendue, obtenu %#v", ext.child)
	}
}

// Compare notre trie à une map Go sur beaucoup de clés aléatoires.
func TestAgainstMap(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var tr Trie
	ref := map[string]string{}

	for i := 0; i < 5000; i++ {
		key := make([]byte, 1+r.Intn(4))
		for j := range key {
			key[j] = byte(r.Intn(8)) * 0x11 // peu de valeurs : beaucoup de collisions
		}
		value := []byte{byte(i), byte(i >> 8), 1}
		tr.Put(key, value)
		ref[string(key)] = string(value)
	}

	for k, want := range ref {
		got, ok := tr.Get([]byte(k))
		if !ok || string(got) != want {
			t.Fatalf("clé %x : obtenu %x, attendu %x", k, got, want)
		}
	}
	if _, ok := tr.Get([]byte{0xff}); ok {
		t.Error("une clé absente a été trouvée")
	}
}
