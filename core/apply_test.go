package core

import (
	"errors"
	"math/big"
	"testing"

	"elgo/crypto"
	"elgo/rlp"
	"elgo/state"
	"elgo/tx"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

var (
	alice = state.Address{ // adresse de la clé privée 1
		0x7e, 0x5f, 0x45, 0x52, 0x09, 0x1a, 0x69, 0x12, 0x5d, 0x5d,
		0xfc, 0xb7, 0xb8, 0xc2, 0x65, 0x90, 0x29, 0x39, 0x5b, 0xdf,
	}
	bob      = state.Address{0: 0xbb}
	coinbase = state.Address{0: 0xcc}
)

// signedTx fabrique une transaction de type 2 signée par Alice.
func signedTx(t *testing.T, nonce, value uint64) *tx.Transaction {
	num, str := rlp.EncodeUint, rlp.EncodeBytes
	fields := [][]byte{
		num(1), num(nonce), num(2), num(20), num(100_000),
		str(bob[:]), num(value), str(nil), rlp.EncodeList(),
	}
	hash := crypto.Keccak256([]byte{2}, rlp.EncodeList(fields...))
	sig := ecdsa.SignCompact(secp256k1.PrivKeyFromBytes([]byte{1}), hash[:], false)
	r, s := new(big.Int).SetBytes(sig[1:33]), new(big.Int).SetBytes(sig[33:])
	fields = append(fields, num(uint64(sig[0]-27)), str(r.Bytes()), str(s.Bytes()))

	transaction, err := tx.Decode(append([]byte{2}, rlp.EncodeList(fields...)...))
	if err != nil {
		t.Fatal(err)
	}
	return transaction
}

func setup() (state.State, Env) {
	s := state.State{alice: {Balance: big.NewInt(10_000_000)}}
	return s, Env{ChainID: big.NewInt(1), BaseFee: big.NewInt(10), Coinbase: coinbase, GasAvailable: 1_000_000}
}

func balance(s state.State, a state.Address) int64 {
	return state.NewDB(s).Balance(a).Int64()
}

func TestTransfer(t *testing.T) {
	s, env := setup()
	res, err := Apply(s, signedTx(t, 0, 1000), env)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success || res.GasUsed != 21000 {
		t.Errorf("résultat %+v", res)
	}
	// Prix = baseFee 10 + pourboire 2.
	if got := balance(s, alice); got != 10_000_000-1000-21000*12 {
		t.Errorf("Alice : %d", got)
	}
	if balance(s, bob) != 1000 || balance(s, coinbase) != 21000*2 || s[alice].Nonce != 1 {
		t.Errorf("Bob %d, coinbase %d", balance(s, bob), balance(s, coinbase))
	}
}

func TestRevertingContract(t *testing.T) {
	s, env := setup()
	s[bob] = &state.Account{Code: []byte{0x60, 7, 0x5f, 0x55, 0x5f, 0x5f, 0xfd}}
	res, err := Apply(s, signedTx(t, 0, 1000), env)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success || balance(s, bob) != 0 || len(s[bob].Storage) > 0 && s[bob].Storage[crypto.Hash{}] != (crypto.Hash{}) {
		t.Errorf("tout devait être annulé : %+v", res)
	}
	if s[alice].Nonce != 1 || balance(s, coinbase) == 0 {
		t.Error("le nonce et les frais restent")
	}
}

func TestBadNonce(t *testing.T) {
	s, env := setup()
	before := s.Root()
	if _, err := Apply(s, signedTx(t, 5, 1000), env); !errors.Is(err, ErrInvalidTx) {
		t.Fatalf("obtenu %v", err)
	}
	if s.Root() != before {
		t.Error("l'état ne doit pas changer")
	}
}
