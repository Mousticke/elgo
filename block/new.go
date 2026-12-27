package block

import "elgo/rlp"

// Encode renvoie le RLP [en-tête, transactions, ommers, retraits].
func (b *Block) Encode() []byte {
	txs := make([][]byte, len(b.Transactions))
	for i, raw := range b.Transactions {
		if raw[0] >= 0xc0 { // l'ancien format est déjà une liste
			txs[i] = raw
		} else {
			txs[i] = rlp.EncodeBytes(raw)
		}
	}
	return rlp.EncodeList(b.Header.Encode(), rlp.EncodeList(txs...),
		rlp.EncodeList(), rlp.EncodeList(b.encoded...))
}

// New assemble un bloc à partir de son contenu.
func New(h *Header, txs [][]byte, withdrawals []Withdrawal) *Block {
	b := &Block{Header: h, Transactions: txs, Withdrawals: withdrawals}
	for _, w := range withdrawals {
		b.encoded = append(b.encoded, rlp.EncodeList(rlp.EncodeUint(w.Index),
			rlp.EncodeUint(w.Validator), rlp.EncodeBytes(w.Address[:]), rlp.EncodeUint(w.Amount)))
	}
	return b
}
