package core

import (
	"math/big"

	"elgo/block"
	"elgo/crypto"
	"elgo/rlp"
	"elgo/state"
)

// Proposal contient ce que le consensus impose au bloc à construire.
type Proposal struct {
	Timestamp    uint64
	Random       crypto.Hash
	FeeRecipient [20]byte
	BeaconRoot   crypto.Hash
	Withdrawals  []block.Withdrawal
	GasLimit     uint64
	ExtraData    []byte
}

// Build construit un bloc au-dessus de l'état s, sans le modifier.
// Il renvoie aussi les demandes destinées au consensus.
func Build(s state.Backend, parent *block.Header, p Proposal, txs [][]byte, chain Chain) (*block.Block, [3][]byte, error) {
	h := &block.Header{
		ParentHash: parent.Hash(), OmmersHash: crypto.Keccak256(rlp.EncodeList()),
		Coinbase: p.FeeRecipient, Difficulty: new(big.Int), Number: parent.Number + 1,
		GasLimit: p.GasLimit, Timestamp: p.Timestamp, ExtraData: p.ExtraData,
		MixHash: p.Random, BaseFee: nextBaseFee(parent),
		ExcessBlobGas: nextExcessBlobGas(parent), ParentBeaconRoot: p.BeaconRoot,
	}
	for {
		w, err := s.Child() // chaque essai repart de l'état du parent
		if err != nil {
			return nil, [3][]byte{}, err
		}
		x, err := execute(w, envFor(h, chain), h.ParentHash, p.BeaconRoot, txs, p.Withdrawals, true)
		if err != nil {
			return nil, [3][]byte{}, err
		}

		b := block.New(h, x.included, p.Withdrawals)
		reqHash := requestsHash(x.requests)
		h.GasUsed, h.BlobGasUsed, h.LogsBloom = x.gasUsed, x.blobGas, x.bloom
		h.ReceiptsRoot, h.RequestsHash = block.ListRoot(x.receipts), &reqHash
		h.TransactionsRoot, h.WithdrawalsRoot = b.TransactionsRoot(), b.WithdrawalsRoot()
		h.StateRoot = w.Root()
		if err := w.Err(); err != nil {
			return nil, [3][]byte{}, err
		}

		// La taille exacte n'est connue qu'ici (EIP-7934).
		if len(b.Encode()) <= maxBlockRLP || len(x.included) == 0 {
			return b, x.requests, nil
		}
		txs = x.included[:len(x.included)-1]
	}
}
