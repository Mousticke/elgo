package tx

import (
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
)

// Nombre de champs de chaque type de transaction.
var fieldCount = map[byte]int{1: 11, 2: 12, 3: 14, 4: 13}

// decodeTyped lit les transactions de type 1 à 4 (EIP-2718).
func (t *Transaction) decodeTyped(payload []byte) error {
	item, err := rlp.Decode(payload)
	if err != nil {
		return err
	}
	if !item.IsList || len(item.Items) != fieldCount[t.Type] {
		return ErrInvalid
	}
	r := reader{items: item.Items}
	t.ChainID = r.big()
	t.Nonce = r.uint()
	if t.Type == 1 { // un seul prix, comme l'ancien format
		price := r.big()
		t.MaxPriorityFee, t.MaxFee = price, price
	} else {
		t.MaxPriorityFee = r.big()
		t.MaxFee = r.big()
	}
	t.Gas = r.uint()
	t.To = r.address()
	t.Value = r.big()
	t.Data = r.bytes()
	t.AccessList = r.accessList()
	switch t.Type {
	case 3:
		t.MaxBlobFee = r.big()
		t.BlobHashes = r.hashes()
	case 4:
		t.Authorizations = r.authorizations()
	}
	parity := r.uint()
	t.r, t.s = r.big(), r.big()
	if r.err != nil || parity > 1 {
		return ErrInvalid
	}
	t.yParity = byte(parity)

	// On signe le type suivi de tous les champs sauf la signature.
	unsigned := rlp.Item{IsList: true, Items: item.Items[:len(item.Items)-3]}
	t.signingHash = crypto.Keccak256([]byte{t.Type}, unsigned.Encode())
	return nil
}

func (r *reader) hashes() (out []crypto.Hash) {
	list := r.next()
	if !list.IsList {
		r.err = ErrInvalid
	}
	for _, it := range list.Items {
		if it.IsList || len(it.Data) != 32 {
			r.err = ErrInvalid
			return nil
		}
		out = append(out, crypto.Hash(it.Data))
	}
	return out
}

// Authorization autorise un compte à déléguer son code (EIP-7702).
type Authorization struct {
	ChainID *big.Int // 0 : valable sur toutes les chaînes
	Address [20]byte // le contrat dont on emprunte le code
	Nonce   uint64

	signingHash crypto.Hash
	r, s        *big.Int
	yParity     uint64
}

// Authority retrouve le compte qui a signé l'autorisation.
func (a *Authorization) Authority() ([20]byte, error) {
	if a.yParity > 1 {
		return [20]byte{}, crypto.ErrSignature
	}
	return crypto.RecoverAddress(a.signingHash, a.r, a.s, byte(a.yParity))
}

func (r *reader) authorizations() (out []Authorization) {
	list := r.next()
	if !list.IsList {
		r.err = ErrInvalid
	}
	for _, it := range list.Items {
		if !it.IsList || len(it.Items) != 6 {
			r.err = ErrInvalid
			return nil
		}
		sub := reader{items: it.Items}
		a := Authorization{ChainID: sub.big()}
		if addr := sub.address(); addr != nil {
			a.Address = *addr
		} else {
			sub.err = ErrInvalid
		}
		a.Nonce = sub.uint()
		a.yParity = sub.uint()
		a.r, a.s = sub.big(), sub.big()
		if sub.err != nil || a.yParity > 255 {
			r.err = ErrInvalid
			return nil
		}
		signed := rlp.Item{IsList: true, Items: it.Items[:3]}
		a.signingHash = crypto.Keccak256([]byte{0x05}, signed.Encode())
		out = append(out, a)
	}
	return out
}
