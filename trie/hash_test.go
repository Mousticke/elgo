package trie

import (
	"encoding/hex"
	"strings"
	"testing"
)

// Valeurs reprises des tests officiels du trie (ethereum/tests).
func TestRoot(t *testing.T) {
	cases := []struct {
		name  string
		pairs map[string]string
		want  string
	}{
		{"vide", nil, "56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421"},
		{"une clé", map[string]string{"A": strings.Repeat("a", 50)},
			"d23786fb4a010da3ce639d66d5e904a11dbc02746d1ce25029e53290cabf28ab"},
		{"dogs", map[string]string{"doe": "reindeer", "dog": "puppy", "dogglesworth": "cat"},
			"8aad789dff2f538bca5d8ea56e8abe10f4c7ba3a5dea95fea4cd6e7c3a1168d3"},
		{"puppy", map[string]string{"do": "verb", "horse": "stallion", "doge": "coin", "dog": "puppy"},
			"5991bb8c6514148a29db676a14ac506cd2cd5775ace63c30a4fe457715e9ac84"},
		{"foo", map[string]string{"foo": "bar", "food": "bass"},
			"17beaa1648bafa633cda809c90c04af50fc8aed3cb40d16efbddee6fdf63c4c3"},
	}
	for _, c := range cases {
		var tr Trie
		for k, v := range c.pairs {
			tr.Put([]byte(k), []byte(v))
		}
		got := tr.Hash()
		if hex.EncodeToString(got[:]) != c.want {
			t.Errorf("%s : obtenu %x, attendu %s", c.name, got, c.want)
		}
	}
}
