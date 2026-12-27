package state

import (
	"encoding/hex"
	"math/big"
	"testing"

	"elgo/crypto"
)

func TestEmptyAccount(t *testing.T) {
	want := "f8448080" +
		"a056e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421" +
		"a0c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470"
	got := hex.EncodeToString((&Account{}).encode())
	if got != want {
		t.Errorf("obtenu %s, attendu %s", got, want)
	}
}

func TestRoot(t *testing.T) {
	s := State{}
	empty := s.Root()

	alice := Address{0x01}
	s[alice] = &Account{Balance: big.NewInt(100)}
	before := s.Root()
	if before == empty {
		t.Fatal("ajouter un compte doit changer la racine")
	}

	s[alice].Storage = map[crypto.Hash]crypto.Hash{{}: {}}
	if s.Root() != before {
		t.Error("une case à zéro ne doit rien changer")
	}

	s[alice].Storage[crypto.Hash{}] = crypto.Hash{31: 1}
	if s.Root() == before {
		t.Error("une case non nulle doit changer la racine")
	}
}
