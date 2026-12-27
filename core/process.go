package core

import (
	"fmt"
	"math/big"

	"elgo/block"
	"elgo/crypto"
	"elgo/state"
	"elgo/tx"
)

// Chain décrit ce qui ne figure pas dans le bloc.
type Chain struct {
	ChainID   *big.Int
	BlockHash func(number uint64) crypto.Hash
}

// Process exécute un bloc sur s et vérifie tous les engagements de l'en-tête.
// En cas d'erreur, s est inutilisable : passer une copie.
func Process(s state.State, b *block.Block, parent *block.Header, size int, chain Chain) error {
	if err := checkHeader(b, parent, size); err != nil {
		return err
	}
	h := b.Header
	env := Env{
		ChainID: chain.ChainID, BaseFee: h.BaseFee, Coinbase: h.Coinbase,
		GasLimit: h.GasLimit, Number: h.Number, Timestamp: h.Timestamp,
		Random: h.MixHash, ExcessBlobGas: h.ExcessBlobGas, BlockHash: chain.BlockHash,
	}

	// 1. Contrats système d'avant les transactions.
	if _, err := systemCall(s, beaconRoots, h.ParentBeaconRoot[:], env); err != nil {
		return badBlock("beacon roots : %v", err)
	}
	if _, err := systemCall(s, historyStorage, h.ParentHash[:], env); err != nil {
		return badBlock("history : %v", err)
	}

	// 2. Les transactions.
	var gasUsed, blobGas uint64
	var receipts [][]byte
	var bloom block.Bloom
	var requests [3][]byte
	for i, raw := range b.Transactions {
		t, err := tx.Decode(raw)
		if err != nil {
			return badBlock("transaction %d : %v", i, err)
		}
		blobGas += uint64(len(t.BlobHashes)) * blobGasPerBlob
		env.GasAvailable = h.GasLimit - gasUsed
		res, err := Apply(s, t, env)
		if err != nil {
			return fmt.Errorf("%w : transaction %d : %w", ErrInvalidBlock, i, err)
		}
		gasUsed += res.GasUsed
		receipt, logsBloom := block.Receipt(t.Type, res.Success, gasUsed, res.Logs)
		receipts = append(receipts, receipt)
		bloom.Merge(logsBloom)

		for _, l := range res.Logs {
			if l.Address == depositContract && len(l.Topics) > 0 && l.Topics[0] == depositTopic {
				data, err := depositData(l.Data)
				if err != nil {
					return err
				}
				requests[0] = append(requests[0], data...)
			}
		}
	}

	// 3. Retraits, puis contrats système d'après les transactions.
	db := state.NewDB(s)
	for _, w := range b.Withdrawals {
		db.AddBalance(w.Address, weiFromGwei(w.Amount))
		db.DeleteIfEmpty(w.Address)
	}
	for i, contract := range []state.Address{withdrawalQueue, consolidations} {
		if len(db.Code(contract)) == 0 {
			return badBlock("contrat système absent")
		}
		out, err := systemCall(s, contract, nil, env)
		if err != nil {
			return badBlock("contrat système : %v", err)
		}
		requests[i+1] = out
	}

	// 4. Comparaison avec l'en-tête.
	switch {
	case gasUsed != h.GasUsed:
		return badBlock("gas utilisé %d, attendu %d", gasUsed, h.GasUsed)
	case blobGas != h.BlobGasUsed:
		return badBlock("gas des blobs utilisé")
	case block.ListRoot(receipts) != h.ReceiptsRoot:
		return badBlock("racine des reçus")
	case [256]byte(bloom) != h.LogsBloom:
		return badBlock("bloom des logs")
	case requestsHash(requests) != *h.RequestsHash:
		return badBlock("requestsHash")
	case s.Root() != h.StateRoot:
		return badBlock("racine d'état")
	}
	return nil
}
