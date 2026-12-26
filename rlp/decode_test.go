package rlp

import (
	"encoding/hex"
	"errors"
	"testing"
)

func TestDecodeList(t *testing.T) {
	input, _ := hex.DecodeString("c88363617483646f67")
	item, err := Decode(input)
	if err != nil {
		t.Fatal(err)
	}
	if !item.IsList || len(item.Items) != 2 {
		t.Fatalf("liste de 2 éléments attendue, obtenu %+v", item)
	}
	if string(item.Items[0].Data) != "cat" || string(item.Items[1].Data) != "dog" {
		t.Errorf("mauvais contenu : %+v", item.Items)
	}
}

func TestDecodeErrors(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  error
	}{
		{"entrée vide", "", ErrTruncated},
		{"chaîne coupée", "83646f", ErrTruncated},
		{"élément interne coupé", "c28361", ErrTruncated},
		{"taille gigantesque", "bfffffffffffffffff", ErrTruncated},
		{"préfixe inutile", "8105", ErrNonCanonical},
		{"forme longue inutile", "b801ff", ErrNonCanonical},
		{"zéro en tête de taille", "b90038", ErrNonCanonical},
		{"octets en trop", "0000", ErrTrailing},
	}
	for _, c := range cases {
		input, err := hex.DecodeString(c.input)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(input); !errors.Is(err, c.want) {
			t.Errorf("%s : obtenu %v, attendu %v", c.name, err, c.want)
		}
	}
}
