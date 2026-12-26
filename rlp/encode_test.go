package rlp

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestEncode(t *testing.T) {
	long := strings.Repeat("a", 56)
	cases := []struct {
		name string
		got  []byte
		want string
	}{
		{"chaîne vide", EncodeBytes(nil), "80"},
		{"dog", EncodeBytes([]byte("dog")), "83646f67"},
		{"zéro", EncodeUint(0), "80"},
		{"quinze", EncodeUint(15), "0f"},
		{"1024", EncodeUint(1024), "820400"},
		{"liste vide", EncodeList(), "c0"},
		{"cat dog", EncodeList(EncodeBytes([]byte("cat")), EncodeBytes([]byte("dog"))), "c88363617483646f67"},
		{"56 octets", EncodeBytes([]byte(long)), "b838" + strings.Repeat("61", 56)},
	}
	for _, c := range cases {
		if got := hex.EncodeToString(c.got); got != c.want {
			t.Errorf("%s : obtenu %s, attendu %s", c.name, got, c.want)
		}
	}
}
