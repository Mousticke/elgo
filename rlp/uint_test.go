package rlp

import "testing"

func TestUint(t *testing.T) {
	for _, want := range []uint64{0, 15, 127, 128, 1024, 1<<64 - 1} {
		item, err := Decode(EncodeUint(want))
		if err != nil {
			t.Fatal(err)
		}
		got, err := item.Uint()
		if err != nil || got != want {
			t.Errorf("obtenu %d (%v), attendu %d", got, err, want)
		}
	}

	invalid := []Item{
		{IsList: true},
		{Data: make([]byte, 9)},
		{Data: []byte{0, 1}},
	}
	for _, it := range invalid {
		if _, err := it.Uint(); err == nil {
			t.Errorf("erreur attendue pour %+v", it)
		}
	}
}
