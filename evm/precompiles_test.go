package evm

import (
	"encoding/hex"
	"testing"

	"elgo/state"
)

func TestSha256AndIdentity(t *testing.T) {
	out, left, err := RunPrecompile(state.Address{19: 2}, nil, 100)
	want := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if err != nil || left != 40 || hex.EncodeToString(out) != want {
		t.Errorf("sha256 : %x, gas %d, %v", out, left, err)
	}
	out, left, err = RunPrecompile(state.Address{19: 4}, []byte("abc"), 100)
	if err != nil || left != 82 || string(out) != "abc" {
		t.Errorf("identity : %q, gas %d, %v", out, left, err)
	}
}

// Un appel à 0x04 à travers l'EVM.
func TestCallPrecompile(t *testing.T) {
	f := newFrame(state.State{},
		PUSH1, 42, PUSH0, MSTORE,
		PUSH1, 32, PUSH1, 32, PUSH1, 32, PUSH0, PUSH1, 4, PUSH2, 0xff, 0xff, STATICCALL,
		PUSH1, 32, PUSH1, 32, RETURN,
	)
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	if len(f.Output) != 32 || f.Output[31] != 42 {
		t.Errorf("sortie %x", f.Output)
	}
}
