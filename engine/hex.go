package engine

import (
	"encoding/hex"
	"errors"
	"math/big"
	"strconv"
	"strings"
)

// Les formats JSON de l'Engine API : tout est en hexadécimal avec "0x".

var errHex = errors.New("engine: valeur hexadécimale invalide")

type data []byte

func (d *data) UnmarshalText(text []byte) error {
	s, ok := strings.CutPrefix(string(text), "0x")
	if !ok {
		return errHex
	}
	b, err := hex.DecodeString(s)
	*d = b
	return err
}

func (d data) MarshalText() ([]byte, error) { return []byte("0x" + hex.EncodeToString(d)), nil }

type quantity uint64

func (q *quantity) UnmarshalText(text []byte) error {
	s, ok := strings.CutPrefix(string(text), "0x")
	if !ok {
		return errHex
	}
	n, err := strconv.ParseUint(s, 16, 64)
	*q = quantity(n)
	return err
}

func (q quantity) MarshalText() ([]byte, error) {
	return []byte("0x" + strconv.FormatUint(uint64(q), 16)), nil
}

// Le champ est nommé (et non embarqué) : sinon la méthode UnmarshalJSON
// de big.Int serait héritée et passerait avant UnmarshalText.
type bigQuantity struct{ n big.Int }

func (q *bigQuantity) UnmarshalText(text []byte) error {
	s, ok := strings.CutPrefix(string(text), "0x")
	if !ok {
		return errHex
	}
	if _, ok := q.n.SetString(s, 16); !ok || q.n.Sign() < 0 || q.n.BitLen() > 256 {
		return errHex
	}
	return nil
}
