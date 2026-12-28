package trie

import (
	"encoding/hex"
	"math/rand"
	"testing"
)

// Test officiel "emptyValues" : une valeur vide supprime la clé.
func TestDeleteOfficial(t *testing.T) {
	var tr Trie
	for _, op := range [][2]string{
		{"do", "verb"}, {"ether", "wookiedoo"}, {"horse", "stallion"}, {"shaman", "horse"},
		{"doge", "coin"}, {"ether", ""}, {"dog", "puppy"}, {"shaman", ""},
	} {
		tr.Put([]byte(op[0]), []byte(op[1]))
	}
	got := tr.Hash()
	if hex.EncodeToString(got[:]) != "5991bb8c6514148a29db676a14ac506cd2cd5775ace63c30a4fe457715e9ac84" {
		t.Errorf("racine %x", got)
	}
}

// Ajouts et suppressions au hasard, avec enregistrements réguliers. La racine
// doit être celle d'un trie neuf construit avec le même contenu.
func TestRandomWithCommits(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	db := MemDB{}
	tr := Open(db, new(Trie).Hash())
	ref := map[string][]byte{}

	for i := range 20_000 {
		key := make([]byte, 1+r.Intn(4))
		for j := range key {
			key[j] = byte(r.Intn(4)) * 0x11
		}
		var value []byte // vide : suppression
		if r.Intn(3) > 0 {
			value = make([]byte, 1+r.Intn(40))
			r.Read(value)
			ref[string(key)] = value
		} else {
			delete(ref, string(key))
		}
		if err := tr.Put(key, value); err != nil {
			t.Fatal(err)
		}

		if i%97 != 0 {
			continue
		}
		root, err := tr.Commit()
		if err != nil {
			t.Fatal(err)
		}
		tr = Open(db, root) // comme après un redémarrage
		var fresh Trie
		for k, v := range ref {
			fresh.Put([]byte(k), v)
		}
		if fresh.Hash() != root {
			t.Fatalf("étape %d : racines différentes", i)
		}
		for k, v := range ref {
			got, err := tr.Lookup([]byte(k))
			if err != nil || string(got) != string(v) {
				t.Fatalf("étape %d, clé %x : %x %v", i, k, got, err)
			}
		}
	}
}
