package tx

import (
	"math/big"

	"elgo/rlp"
)

// Unsigned fabrique une transaction fictive, sans signature, pour eth_call
// et eth_estimateGas. Elle ne peut pas entrer dans un bloc.
func Unsigned(from [20]byte, to *[20]byte, nonce, gas uint64, value *big.Int, data []byte) *Transaction {
	zero := new(big.Int)
	return &Transaction{
		Type: 2, Nonce: nonce, Gas: gas, To: to, Value: value, Data: data,
		MaxFee: zero, MaxPriorityFee: zero, AccessList: rlp.Item{IsList: true},
		from: &from,
	}
}

// Signature renvoie la parité, r et s.
func (t *Transaction) Signature() (parity byte, r, s *big.Int) { return t.yParity, t.r, t.s }
