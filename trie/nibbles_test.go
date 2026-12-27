package trie

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestCompact(t *testing.T) {
	cases := []struct {
		path   []byte
		isLeaf bool
		want   string
	}{
		{[]byte{1, 2, 3, 4, 5}, false, "112345"},
		{[]byte{0, 1, 2, 3, 4, 5}, false, "00012345"},
		{[]byte{0, 15, 1, 12, 11, 8}, true, "200f1cb8"},
		{[]byte{15, 1, 12, 11, 8}, true, "3f1cb8"},
	}
	for _, c := range cases {
		got := compactEncode(c.path, c.isLeaf)
		if hex.EncodeToString(got) != c.want {
			t.Errorf("encodage de %v : obtenu %x, attendu %s", c.path, got, c.want)
		}
		path, isLeaf, err := compactDecode(got)
		if err != nil || isLeaf != c.isLeaf || !bytes.Equal(path, c.path) {
			t.Errorf("décodage de %x : %v %v %v", got, path, isLeaf, err)
		}
	}
}

func TestCommonPrefix(t *testing.T) {
	if n := commonPrefix([]byte{1, 2, 3}, []byte{1, 2, 4, 5}); n != 2 {
		t.Errorf("obtenu %d, attendu 2", n)
	}
}
