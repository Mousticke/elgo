package diskdb

import (
	"fmt"
	"path/filepath"
	"testing"

	"elgo/trie"
)

func TestReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tr := trie.Open(db, new(trie.Trie).Hash())
	put := func(from, to int) {
		for i := from; i < to; i++ {
			if err := tr.Put(fmt.Appendf(nil, "clé %d", i), fmt.Appendf(nil, "valeur %d", i)); err != nil {
				t.Fatal(err)
			}
		}
	}

	put(0, 500)
	saved, err := tr.Commit()
	if err != nil || db.Flush(saved) != nil {
		t.Fatal(err)
	}
	// Ces écritures sont validées dans le trie, mais jamais "Flush".
	put(500, 600)
	if _, err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
	db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root, found, err := db.Root()
	if err != nil || !found || root != saved {
		t.Fatalf("racine %x %v %v", root, found, err)
	}
	tr = trie.Open(db, root)
	if v, err := tr.Lookup([]byte("clé 42")); err != nil || string(v) != "valeur 42" {
		t.Errorf("obtenu %q %v", v, err)
	}
	if v, err := tr.Lookup([]byte("clé 550")); err != nil || v != nil {
		t.Errorf("une écriture non validée a survécu : %q %v", v, err)
	}
}
