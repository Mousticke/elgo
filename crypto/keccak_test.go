package crypto

import (
	"encoding/hex"
	"testing"

	"elgo/rlp"
)

func TestKeccak256(t *testing.T) {
	cases := []struct {
		name  string
		input []byte
		want  string
	}{
		{"vide", nil, "c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470"},
		{"racine du trie vide", rlp.EncodeBytes(nil), "56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421"},
		{"liste vide", rlp.EncodeList(), "1dcc4de8dec75d7aab85b567b6ccd41ad312451b948a7413f0a142fd40d49347"},
	}
	for _, c := range cases {
		got := Keccak256(c.input)
		if hex.EncodeToString(got[:]) != c.want {
			t.Errorf("%s : obtenu %x, attendu %s", c.name, got, c.want)
		}
	}
}
