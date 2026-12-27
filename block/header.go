// Package block définit les blocs Ethereum.
package block

import (
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
)

// Header est un en-tête de bloc.
// L'ordre des champs dans le RLP est imposé par le protocole.
type Header struct {
	ParentHash       crypto.Hash
	OmmersHash       crypto.Hash
	Coinbase         [20]byte
	StateRoot        crypto.Hash
	TransactionsRoot crypto.Hash
	ReceiptsRoot     crypto.Hash
	LogsBloom        [256]byte
	Difficulty       *big.Int
	Number           uint64
	GasLimit         uint64
	GasUsed          uint64
	Timestamp        uint64
	ExtraData        []byte
	MixHash          crypto.Hash
	Nonce            [8]byte
	BaseFee          *big.Int
	WithdrawalsRoot  crypto.Hash
	BlobGasUsed      uint64
	ExcessBlobGas    uint64
	ParentBeaconRoot crypto.Hash
	RequestsHash     *crypto.Hash // nil avant Prague
}

// Encode renvoie le RLP de l'en-tête.
func (h *Header) Encode() []byte {
	b := rlp.EncodeBytes
	u := rlp.EncodeUint
	fields := [][]byte{
		b(h.ParentHash[:]), b(h.OmmersHash[:]), b(h.Coinbase[:]),
		b(h.StateRoot[:]), b(h.TransactionsRoot[:]), b(h.ReceiptsRoot[:]),
		b(h.LogsBloom[:]), b(h.Difficulty.Bytes()),
		u(h.Number), u(h.GasLimit), u(h.GasUsed), u(h.Timestamp),
		b(h.ExtraData), b(h.MixHash[:]), b(h.Nonce[:]),
		b(h.BaseFee.Bytes()), b(h.WithdrawalsRoot[:]),
		u(h.BlobGasUsed), u(h.ExcessBlobGas), b(h.ParentBeaconRoot[:]),
	}
	if h.RequestsHash != nil {
		fields = append(fields, b(h.RequestsHash[:]))
	}
	return rlp.EncodeList(fields...)
}

// Hash est l'identifiant du bloc.
func (h *Header) Hash() crypto.Hash {
	return crypto.Keccak256(h.Encode())
}
