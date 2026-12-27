package evm

import (
	"encoding/hex"
	"testing"

	"elgo/crypto"
	"elgo/state"
)

// Valeurs de référence connues.
func TestContractAddresses(t *testing.T) {
	var sender state.Address
	b, _ := hex.DecodeString("6ac7ea33f8831ea9dcc53393aaa88b25a785dbf0")
	copy(sender[:], b)

	got := CreateAddress(sender, 0)
	if hex.EncodeToString(got[:]) != "cd234a471b72ba2f1ccf0a70fcaba648a5eecd8d" {
		t.Errorf("CREATE : %x", got)
	}
	// Premier exemple d'EIP-1014.
	got = Create2Address(state.Address{}, crypto.Hash{}, []byte{0})
	if hex.EncodeToString(got[:]) != "4d1a2e2bb4f88f0250f26ffff098b0b30b26bf38" {
		t.Errorf("CREATE2 : %x", got)
	}
}
