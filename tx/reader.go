package tx

import (
	"math/big"

	"elgo/rlp"
)

// reader lit les champs dans l'ordre et retient s'il y a eu une erreur.
type reader struct {
	items []rlp.Item
	pos   int
	err   error
}

func (r *reader) next() rlp.Item {
	it := r.items[r.pos]
	r.pos++
	return it
}

func (r *reader) bytes() []byte {
	it := r.next()
	if it.IsList {
		r.err = ErrInvalid
	}
	return it.Data
}

func (r *reader) uint() uint64 {
	u, err := r.next().Uint()
	if err != nil {
		r.err = err
	}
	return u
}

// big lit un entier d'au plus 256 bits, sans zéro en tête.
func (r *reader) big() *big.Int {
	b := r.bytes()
	if len(b) > 32 || (len(b) > 0 && b[0] == 0) {
		r.err = ErrInvalid
	}
	return new(big.Int).SetBytes(b)
}

func (r *reader) address() *[20]byte {
	b := r.bytes()
	switch len(b) {
	case 0:
		return nil
	case 20:
		a := [20]byte(b)
		return &a
	}
	r.err = ErrInvalid
	return nil
}

// accessList vérifie la forme [[adresse, [case, ...]], ...].
func (r *reader) accessList() rlp.Item {
	list := r.next()
	ok := list.IsList
	for _, e := range list.Items {
		if !e.IsList || len(e.Items) != 2 ||
			e.Items[0].IsList || len(e.Items[0].Data) != 20 || !e.Items[1].IsList {
			ok = false
			break
		}
		for _, slot := range e.Items[1].Items {
			if slot.IsList || len(slot.Data) != 32 {
				ok = false
			}
		}
	}
	if !ok {
		r.err = ErrInvalid
	}
	return list
}
