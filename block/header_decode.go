package block

import (
	"errors"
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
)

var ErrInvalid = errors.New("block: encodage invalide")

// decodeHeader lit un en-tête de 20 champs (Cancun) ou 21 (Prague, Osaka).
func decodeHeader(item rlp.Item) (*Header, error) {
	n := len(item.Items)
	if !item.IsList || (n != 20 && n != 21) {
		return nil, ErrInvalid
	}
	var err error
	bytesAt := func(i, size int) []byte {
		it := item.Items[i]
		if it.IsList || (size >= 0 && len(it.Data) != size) {
			err = ErrInvalid
			return make([]byte, max(size, 0))
		}
		return it.Data
	}
	hash := func(i int) crypto.Hash { return crypto.Hash(bytesAt(i, 32)) }
	number := func(i int) uint64 {
		u, e := item.Items[i].Uint()
		if e != nil {
			err = ErrInvalid
		}
		return u
	}
	bigInt := func(i int) *big.Int {
		b := bytesAt(i, -1)
		if len(b) > 32 || (len(b) > 0 && b[0] == 0) {
			err = ErrInvalid
		}
		return new(big.Int).SetBytes(b)
	}

	h := &Header{
		ParentHash: hash(0), OmmersHash: hash(1), Coinbase: [20]byte(bytesAt(2, 20)),
		StateRoot: hash(3), TransactionsRoot: hash(4), ReceiptsRoot: hash(5),
		LogsBloom: [256]byte(bytesAt(6, 256)), Difficulty: bigInt(7),
		Number: number(8), GasLimit: number(9), GasUsed: number(10), Timestamp: number(11),
		ExtraData: bytesAt(12, -1), MixHash: hash(13), Nonce: [8]byte(bytesAt(14, 8)),
		BaseFee: bigInt(15), WithdrawalsRoot: hash(16),
		BlobGasUsed: number(17), ExcessBlobGas: number(18), ParentBeaconRoot: hash(19),
	}
	if n == 21 {
		r := hash(20)
		h.RequestsHash = &r
	}
	return h, err
}
