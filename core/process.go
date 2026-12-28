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

// execution est le résultat de l'exécution du contenu d'un bloc.
type execution struct {
	included         [][]byte // transactions retenues
	gasUsed, blobGas uint64
	receipts         [][]byte
	results          []*Result
	bloom            block.Bloom
	requests         [3][]byte
}

// execute sert à vérifier un bloc ET à en construire un.
// Avec skipInvalid, une transaction invalide est écartée au lieu de tout refuser.
func execute(s state.Backend, env Env, parentHash, beaconRoot crypto.Hash,
	txs [][]byte, withdrawals []block.Withdrawal, skipInvalid bool) (*execution, error) {
	// 1. Contrats système d'avant les transactions.
	if _, err := systemCall(s, beaconRoots, beaconRoot[:], env); err != nil {
		return nil, badBlock("beacon roots : %v", err)
	}
	if _, err := systemCall(s, historyStorage, parentHash[:], env); err != nil {
		return nil, badBlock("history : %v", err)
	}

	// 2. Les transactions.
	x := &execution{}
	size := 0
	for i, raw := range txs {
		t, err := tx.Decode(raw)
		if err != nil {
			if skipInvalid {
				continue
			}
			return nil, badBlock("transaction %d : %v", i, err)
		}
		blobs := uint64(len(t.BlobHashes)) * blobGasPerBlob
		// En construction, on respecte aussi les limites de blobs et de taille.
		if skipInvalid && (x.blobGas+blobs > blobMax || size+len(raw) > maxBlockRLP) {
			continue
		}
		env.GasAvailable = env.GasLimit - x.gasUsed
		res, err := Apply(s, t, env)
		if err != nil {
			if skipInvalid {
				continue
			}
			return nil, fmt.Errorf("%w : transaction %d : %w", ErrInvalidBlock, i, err)
		}
		size += len(raw)
		x.included = append(x.included, raw)
		x.results = append(x.results, res)
		x.blobGas += blobs
		x.gasUsed += res.GasUsed
		receipt, logsBloom := block.Receipt(t.Type, res.Success, x.gasUsed, res.Logs)
		x.receipts = append(x.receipts, receipt)
		x.bloom.Merge(logsBloom)

		for _, l := range res.Logs {
			if l.Address == depositContract && len(l.Topics) > 0 && l.Topics[0] == depositTopic {
				data, err := depositData(l.Data)
				if err != nil {
					return nil, err
				}
				x.requests[0] = append(x.requests[0], data...)
			}
		}
	}

	// 3. Retraits, puis contrats système d'après les transactions.
	db := state.NewDB(s)
	for _, w := range withdrawals {
		db.AddBalance(w.Address, weiFromGwei(w.Amount))
		db.DeleteIfEmpty(w.Address)
	}
	for i, contract := range []state.Address{withdrawalQueue, consolidations} {
		if len(db.Code(contract)) == 0 {
			return nil, badBlock("contrat système absent")
		}
		out, err := systemCall(s, contract, nil, env)
		if err != nil {
			return nil, badBlock("contrat système : %v", err)
		}
		x.requests[i+1] = out
	}
	return x, nil
}

func envFor(h *block.Header, chain Chain) Env {
	return Env{
		ChainID: chain.ChainID, BaseFee: h.BaseFee, Coinbase: h.Coinbase,
		GasLimit: h.GasLimit, Number: h.Number, Timestamp: h.Timestamp,
		Random: h.MixHash, ExcessBlobGas: h.ExcessBlobGas, BlockHash: chain.BlockHash,
	}
}

// Process exécute un bloc sur s et vérifie tous les engagements de l'en-tête.
// En cas d'erreur, s est inutilisable : passer une copie.
func Process(s state.Backend, b *block.Block, parent *block.Header, size int, chain Chain) error {
	if err := checkHeader(b, parent, size); err != nil {
		return err
	}
	h := b.Header
	x, err := execute(s, envFor(h, chain), h.ParentHash, h.ParentBeaconRoot,
		b.Transactions, b.Withdrawals, false)
	// Une panne de lecture n'est pas un bloc invalide : la signaler d'abord.
	if serr := s.Err(); serr != nil {
		return serr
	}
	if err != nil {
		return err
	}
	switch {
	case x.gasUsed != h.GasUsed:
		return badBlock("gas utilisé %d, attendu %d", x.gasUsed, h.GasUsed)
	case x.blobGas != h.BlobGasUsed:
		return badBlock("gas des blobs utilisé")
	case block.ListRoot(x.receipts) != h.ReceiptsRoot:
		return badBlock("racine des reçus")
	case [256]byte(x.bloom) != h.LogsBloom:
		return badBlock("bloom des logs")
	case requestsHash(x.requests) != *h.RequestsHash:
		return badBlock("requestsHash")
	case s.Root() != h.StateRoot:
		return badBlock("racine d'état")
	}
	return s.Err()
}
