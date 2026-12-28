package engine

import (
	"encoding/json"

	"elgo/block"
	"elgo/core"
	"elgo/crypto"
	"elgo/evm"
	"elgo/tx"
)

// Les objets JSON renvoyés par les méthodes eth_.

type object = map[string]any

func (a *API) blockJSON(hash crypto.Hash, full bool) object {
	h := a.chain.Header(hash)
	b := a.chain.Block(hash) // nil pour le bloc 0
	txs, withdrawals := []any{}, []any{}
	size := len(h.Encode())
	if b != nil {
		size = len(b.Encode())
		for i, raw := range b.Transactions {
			if full {
				txs = append(txs, txJSON(b, i))
			} else {
				id := crypto.Keccak256(raw)
				txs = append(txs, data(id[:]))
			}
		}
		for _, w := range b.Withdrawals {
			withdrawals = append(withdrawals, object{"index": quantity(w.Index),
				"validatorIndex": quantity(w.Validator), "address": data(w.Address[:]), "amount": quantity(w.Amount)})
		}
	}
	out := object{
		"hash": data(hash[:]), "parentHash": data(h.ParentHash[:]), "sha3Uncles": data(h.OmmersHash[:]),
		"miner": data(h.Coinbase[:]), "stateRoot": data(h.StateRoot[:]),
		"transactionsRoot": data(h.TransactionsRoot[:]), "receiptsRoot": data(h.ReceiptsRoot[:]),
		"logsBloom": data(h.LogsBloom[:]), "difficulty": hexBig(h.Difficulty), "number": quantity(h.Number),
		"gasLimit": quantity(h.GasLimit), "gasUsed": quantity(h.GasUsed), "timestamp": quantity(h.Timestamp),
		"extraData": data(h.ExtraData), "mixHash": data(h.MixHash[:]), "nonce": data(h.Nonce[:]),
		"baseFeePerGas": hexBig(h.BaseFee), "withdrawalsRoot": data(h.WithdrawalsRoot[:]),
		"blobGasUsed": quantity(h.BlobGasUsed), "excessBlobGas": quantity(h.ExcessBlobGas),
		"parentBeaconBlockRoot": data(h.ParentBeaconRoot[:]), "size": quantity(size),
		"uncles": []any{}, "transactions": txs, "withdrawals": withdrawals,
	}
	if h.RequestsHash != nil {
		out["requestsHash"] = data(h.RequestsHash[:])
	}
	return out
}

// effectivePrice est le prix réellement payé par unité de gas.
func effectivePrice(t *tx.Transaction, h *block.Header) string {
	price := t.MaxFee
	if sum := h.BaseFee.Uint64() + t.MaxPriorityFee.Uint64(); sum < price.Uint64() {
		return hexBig(price.SetUint64(sum))
	}
	return hexBig(price)
}

// txJSON décrit la transaction i d'un bloc déjà validé.
func txJSON(b *block.Block, i int) object {
	t, _ := tx.Decode(b.Transactions[i])
	from, _ := t.Sender()
	parity, r, s := t.Signature()
	hash := b.Header.Hash()

	access := []any{}
	for _, e := range t.AccessList.Items {
		keys := []data{}
		for _, k := range e.Items[1].Items {
			keys = append(keys, k.Data)
		}
		access = append(access, object{"address": data(e.Items[0].Data), "storageKeys": keys})
	}
	v := uint64(parity)
	if t.Type == 0 { // ancien format : v contient le chainId
		v += 27
		if t.ChainID != nil {
			v = t.ChainID.Uint64()*2 + 35 + uint64(parity)
		}
	}
	out := object{
		"hash": data(t.Hash[:]), "type": quantity(t.Type), "nonce": quantity(t.Nonce),
		"blockHash": data(hash[:]), "blockNumber": quantity(b.Header.Number),
		"transactionIndex": quantity(i), "from": data(from[:]), "to": nil, "value": hexBig(t.Value),
		"gas": quantity(t.Gas), "maxFeePerGas": hexBig(t.MaxFee), "maxPriorityFeePerGas": hexBig(t.MaxPriorityFee),
		"input": data(t.Data), "accessList": access, "r": hexBig(r), "s": hexBig(s),
		"v": quantity(v), "yParity": quantity(parity), "gasPrice": effectivePrice(t, b.Header),
	}
	if t.To != nil {
		out["to"] = data(t.To[:])
	}
	if t.ChainID != nil {
		out["chainId"] = hexBig(t.ChainID)
	}
	return out
}

func (a *API) receiptJSON(b *block.Block, i int) (any, *Error) {
	results, err := a.chain.Results(b)
	if err != nil {
		return nil, &Error{Code: -32603, Message: err.Error()}
	}
	t, _ := tx.Decode(b.Transactions[i])
	from, _ := t.Sender()
	hash := b.Header.Hash()

	var cumulative uint64
	logIndex := 0
	for _, previous := range results[:i] {
		cumulative += previous.GasUsed
		logIndex += len(previous.Logs)
	}
	res := results[i]
	cumulative += res.GasUsed

	logs := []any{}
	for j, l := range res.Logs {
		topics := []data{}
		for _, topic := range l.Topics {
			topics = append(topics, append(data(nil), topic[:]...))
		}
		logs = append(logs, object{
			"address": data(l.Address[:]), "topics": topics, "data": data(l.Data),
			"blockNumber": quantity(b.Header.Number), "blockHash": data(hash[:]),
			"transactionHash": data(t.Hash[:]), "transactionIndex": quantity(i),
			"logIndex": quantity(logIndex + j), "removed": false,
		})
	}
	_, bloom := block.Receipt(t.Type, res.Success, cumulative, res.Logs)
	status := quantity(0)
	if res.Success {
		status = 1
	}
	out := object{
		"transactionHash": data(t.Hash[:]), "transactionIndex": quantity(i),
		"blockHash": data(hash[:]), "blockNumber": quantity(b.Header.Number),
		"from": data(from[:]), "to": nil, "contractAddress": nil, "type": quantity(t.Type),
		"gasUsed": quantity(res.GasUsed), "cumulativeGasUsed": quantity(cumulative),
		"effectiveGasPrice": effectivePrice(t, b.Header), "status": status,
		"logs": logs, "logsBloom": data(bloom[:]),
	}
	if t.To != nil {
		out["to"] = data(t.To[:])
	} else {
		created := evm.CreateAddress(from, t.Nonce)
		out["contractAddress"] = data(created[:])
	}
	return out, nil
}

// feeHistory sert aux outils pour choisir les frais d'une transaction.
func (a *API) feeHistory(params []json.RawMessage) (any, *Error) {
	var count quantity
	var percentiles []float64
	last, ok := a.blockRef(params, 1)
	if !param(params, 0, &count) || !ok {
		return nil, badParams
	}
	param(params, 2, &percentiles)
	if len(percentiles) > 100 {
		return nil, badParams
	}
	h := a.chain.Header(last)
	n := min(uint64(count), h.Number+1, 1024)

	fees := []string{hexBig(core.NextBaseFee(h))}
	ratios, rewards := []float64{}, [][]quantity{}
	for range n {
		fees = append([]string{hexBig(h.BaseFee)}, fees...)
		ratios = append([]float64{float64(h.GasUsed) / float64(h.GasLimit)}, ratios...)
		row := make([]quantity, len(percentiles))
		for i := range row {
			row[i] = tip // simplification : le pourboire conseillé
		}
		rewards = append(rewards, row)
		if h.Number == 0 {
			break
		}
		h = a.chain.Header(h.ParentHash)
	}
	oldest := a.chain.Header(last).Number + 1 - n
	return object{"oldestBlock": quantity(oldest), "baseFeePerGas": fees, "gasUsedRatio": ratios, "reward": rewards}, nil
}
