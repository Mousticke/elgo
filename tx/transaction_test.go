package tx

import (
	"encoding/hex"
	"testing"

	"elgo/crypto"
	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

// L'exemple donné dans la spécification EIP-155.
func TestEIP155Example(t *testing.T) {
	raw, _ := hex.DecodeString("f86c098504a817c800825208943535353535353535353535353535353535353535" +
		"880de0b6b3a764000080" +
		"25a028ef61340bd939bc2195fe537567866003e1a15d3c71ff63e1590620aa636276" +
		"a067cbe9d8997f761aecb703304b3800ccf555c9f3dc64214b297fb1966a3b6d83")
	transaction, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	sender, err := transaction.Sender()
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(sender[:]); got != "9d8a62f656a8d1615c1294fd71e9cfb3e4855a4f" {
		t.Errorf("mauvais expéditeur : %s", got)
	}
}

// Ici nous signons nous-mêmes une transaction de type 2, puis la relisons.
func TestDynamicFeeRoundTrip(t *testing.T) {
	key := secp256k1.PrivKeyFromBytes([]byte{1})
	str, num := rlp.EncodeBytes, rlp.EncodeUint
	fields := [][]byte{
		num(560048), num(0), num(1), num(100), num(21000),
		str(make([]byte, 20)), num(5), str(nil), rlp.EncodeList(),
	}
	hash := crypto.Keccak256([]byte{2}, rlp.EncodeList(fields...))
	sig := ecdsa.SignCompact(key, hash[:], false)

	// Un entier RLP n'a pas de zéro en tête.
	trim := func(b []byte) []byte {
		for len(b) > 0 && b[0] == 0 {
			b = b[1:]
		}
		return str(b)
	}
	fields = append(fields, num(uint64(sig[0]-27)), trim(sig[1:33]), trim(sig[33:]))

	transaction, err := Decode(append([]byte{2}, rlp.EncodeList(fields...)...))
	if err != nil {
		t.Fatal(err)
	}
	sender, err := transaction.Sender()
	if err != nil {
		t.Fatal(err)
	}
	// Adresse bien connue de la clé privée 1.
	if got := hex.EncodeToString(sender[:]); got != "7e5f4552091a69125d5dfcb7b8c2659029395bdf" {
		t.Errorf("mauvais expéditeur : %s", got)
	}
}
