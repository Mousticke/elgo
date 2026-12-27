// Package tx décode les transactions (types "legacy" et EIP-1559).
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

	Hash        crypto.Hash // identifiant de la transaction
	signingHash crypto.Hash // ce qui a été signé
	r, s        *big.Int
	yParity     byte
}

// Sender recalcule l'adresse de l'expéditeur.
func (t *Transaction) Sender() ([20]byte, error) {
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
	case raw[0] == 0x02:
		t.Type = 2
		return t, t.decodeDynamicFee(raw[1:])
	}
	return nil, errors.New("tx: type non géré")
}

// decodeDynamicFee lit les 12 champs d'une transaction EIP-1559.
func (t *Transaction) decodeDynamicFee(payload []byte) error {
	item, err := rlp.Decode(payload)
	if err != nil {
		return err
	}
	if !item.IsList || len(item.Items) != 12 {
		return ErrInvalid
	}
	r := reader{items: item.Items}
	t.ChainID = r.big()
	t.Nonce = r.uint()
	t.MaxPriorityFee = r.big()
	t.MaxFee = r.big()
	t.Gas = r.uint()
	t.To = r.address()
	t.Value = r.big()
	t.Data = r.bytes()
	t.AccessList = r.accessList()
	parity := r.uint()
	t.r, t.s = r.big(), r.big()
	if r.err != nil || parity > 1 {
		return ErrInvalid
	}
	t.yParity = byte(parity)

	// On signe le type suivi des 9 premiers champs.
	unsigned := rlp.Item{IsList: true, Items: item.Items[:9]}
	t.signingHash = crypto.Keccak256([]byte{0x02}, unsigned.Encode())
	return nil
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
