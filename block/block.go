package block

import "elgo/rlp"

// Withdrawal est un retrait venant de la couche de consensus.
type Withdrawal struct {
	Index     uint64
	Validator uint64
	Address   [20]byte
	Amount    uint64 // en gwei
}

// Block est un bloc complet.
type Block struct {
	Header       *Header
	Transactions [][]byte // octets bruts, tels qu'ils sont hashés
	Withdrawals  []Withdrawal
	encoded      [][]byte // RLP de chaque retrait, pour la racine
}

// Decode lit [en-tête, transactions, ommers, retraits].
func Decode(raw []byte) (*Block, error) {
	item, err := rlp.Decode(raw)
	if err != nil {
		return nil, err
	}
	if !item.IsList || len(item.Items) != 4 {
		return nil, ErrInvalid
	}
	txs, ommers, withdrawals := item.Items[1], item.Items[2], item.Items[3]
	if !txs.IsList || !ommers.IsList || len(ommers.Items) != 0 || !withdrawals.IsList {
		return nil, ErrInvalid
	}
	header, err := decodeHeader(item.Items[0])
	if err != nil {
		return nil, err
	}
	b := &Block{Header: header}

	for _, t := range txs.Items {
		switch {
		case t.IsList: // ancien format
			b.Transactions = append(b.Transactions, t.Encode())
		case len(t.Data) > 0 && t.Data[0] < 0x80: // type || contenu
			b.Transactions = append(b.Transactions, t.Data)
		default:
			return nil, ErrInvalid
		}
	}
	for _, w := range withdrawals.Items {
		if !w.IsList || len(w.Items) != 4 || w.Items[2].IsList || len(w.Items[2].Data) != 20 {
			return nil, ErrInvalid
		}
		index, err1 := w.Items[0].Uint()
		validator, err2 := w.Items[1].Uint()
		amount, err3 := w.Items[3].Uint()
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, ErrInvalid
		}
		b.Withdrawals = append(b.Withdrawals, Withdrawal{index, validator, [20]byte(w.Items[2].Data), amount})
		b.encoded = append(b.encoded, w.Encode())
	}
	return b, nil
}

// TransactionsRoot et WithdrawalsRoot résument le contenu du bloc.
func (b *Block) TransactionsRoot() [32]byte { return ListRoot(b.Transactions) }
func (b *Block) WithdrawalsRoot() [32]byte  { return ListRoot(b.encoded) }
