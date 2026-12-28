// Package tx décode les transactions.
package tx

import (
	"errors"
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
)

var ErrInvalid = errors.New("tx: transaction invalide")

// Transaction décodée. Pour le type legacy, les deux frais valent gasPrice.
type Transaction struct {
	Type           byte
	ChainID        *big.Int // nil pour une très ancienne transaction
	Nonce          uint64
	MaxPriorityFee *big.Int
	MaxFee         *big.Int
	Gas            uint64
	To             *[20]byte // nil : création de contrat
	Value          *big.Int
	Data           []byte
	AccessList     rlp.Item

	MaxBlobFee     *big.Int        // type 3
	BlobHashes     []crypto.Hash   // type 3
	Authorizations []Authorization // type 4

	Hash        crypto.Hash // identifiant de la transaction
	signingHash crypto.Hash // ce qui a été signé
	r, s        *big.Int
	from        *[20]byte // transaction fictive (simulation)
	yParity     byte
}

// Sender recalcule l'adresse de l'expéditeur.
func (t *Transaction) Sender() ([20]byte, error) {
	if t.from != nil {
		return *t.from, nil
	}
	return crypto.RecoverAddress(t.signingHash, t.r, t.s, t.yParity)
}

// Decode lit une transaction brute.
func Decode(raw []byte) (*Transaction, error) {
	if len(raw) == 0 {
		return nil, ErrInvalid
	}
	t := &Transaction{Hash: crypto.Keccak256(raw)}
	switch {
	case raw[0] >= 0xc0: // une liste RLP : ancien format
		return t, t.decodeLegacy(raw)
	case raw[0] >= 1 && raw[0] <= 4:
		t.Type = raw[0]
		return t, t.decodeTyped(raw[1:])
	}
	return nil, errors.New("tx: type non géré")
}

// decodeLegacy lit les 9 champs de l'ancien format.
func (t *Transaction) decodeLegacy(raw []byte) error {
	item, err := rlp.Decode(raw)
	if err != nil {
		return err
	}
	if !item.IsList || len(item.Items) != 9 {
		return ErrInvalid
	}
	r := reader{items: item.Items}
	t.Nonce = r.uint()
	price := r.big()
	t.MaxPriorityFee, t.MaxFee = price, price
	t.Gas = r.uint()
	t.To = r.address()
	t.Value = r.big()
	t.Data = r.bytes()
	v := r.big()
	t.r, t.s = r.big(), r.big()
	if r.err != nil {
		return ErrInvalid
	}

	signed := append([]rlp.Item(nil), item.Items[:6]...)
	switch {
	case v.Cmp(big.NewInt(27)) == 0 || v.Cmp(big.NewInt(28)) == 0:
		t.yParity = byte(v.Uint64() - 27)
	case v.Cmp(big.NewInt(35)) >= 0: // EIP-155 : v = chainID*2 + 35 + parité
		x := new(big.Int).Sub(v, big.NewInt(35))
		t.yParity = byte(x.Bit(0))
		t.ChainID = x.Rsh(x, 1)
		signed = append(signed, rlp.Item{Data: t.ChainID.Bytes()}, rlp.Item{}, rlp.Item{})
	default:
		return ErrInvalid
	}
	t.signingHash = crypto.Keccak256(rlp.Item{IsList: true, Items: signed}.Encode())
	return nil
}
