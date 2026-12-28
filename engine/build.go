package engine

import (
	"encoding/hex"
	"encoding/json"
	"log"

	"elgo/block"
	"elgo/core"
	"elgo/crypto"
)

// attributes décrit le bloc que le consensus demande de construire.
type attributes struct {
	Timestamp    quantity     `json:"timestamp"`
	Random       data         `json:"prevRandao"`
	FeeRecipient data         `json:"suggestedFeeRecipient"`
	Withdrawals  []withdrawal `json:"withdrawals"`
	BeaconRoot   data         `json:"parentBeaconBlockRoot"`
}

// build construit un bloc et le garde sous un identifiant.
func (a *API) build(head crypto.Hash, raw json.RawMessage) (data, *Error) {
	bad := &Error{Code: -38003, Message: "attributs de bloc invalides"}
	var attr attributes
	parent := a.chain.Header(head)
	if json.Unmarshal(raw, &attr) != nil || len(attr.Random) != 32 || len(attr.FeeRecipient) != 20 ||
		len(attr.BeaconRoot) != 32 || uint64(attr.Timestamp) <= parent.Timestamp {
		return nil, bad
	}
	p := core.Proposal{
		Timestamp: uint64(attr.Timestamp), Random: crypto.Hash(attr.Random),
		FeeRecipient: [20]byte(attr.FeeRecipient), BeaconRoot: crypto.Hash(attr.BeaconRoot),
		GasLimit: parent.GasLimit, ExtraData: []byte("elgo"),
	}
	for _, w := range attr.Withdrawals {
		if len(w.Address) != 20 {
			return nil, bad
		}
		p.Withdrawals = append(p.Withdrawals, block.Withdrawal{Index: uint64(w.Index),
			Validator: uint64(w.Validator), Address: [20]byte(w.Address), Amount: uint64(w.Amount)})
	}
	b, requests, err := a.chain.Build(head, p, a.pool.Pending())
	if err != nil {
		log.Print("construction impossible : ", err)
		return nil, &Error{Code: -32603, Message: err.Error()}
	}
	hash := b.Header.Hash()
	id := data(hash[:8])
	a.payloads[hex.EncodeToString(id)] = response(b, requests)
	log.Printf("bloc %d construit (%d transactions)", b.Header.Number, len(b.Transactions))
	return id, nil
}

// response met un bloc au format de engine_getPayloadV5.
func response(b *block.Block, requests [3][]byte) map[string]any {
	h := b.Header
	txs := make([]data, 0, len(b.Transactions))
	for _, t := range b.Transactions {
		txs = append(txs, t)
	}
	ws := make([]map[string]any, 0, len(b.Withdrawals))
	for _, w := range b.Withdrawals {
		ws = append(ws, map[string]any{"index": quantity(w.Index), "validatorIndex": quantity(w.Validator),
			"address": data(w.Address[:]), "amount": quantity(w.Amount)})
	}
	reqs := []data{}
	for kind, r := range requests {
		if len(r) > 0 {
			reqs = append(reqs, append([]byte{byte(kind)}, r...))
		}
	}
	hash := h.Hash()
	return map[string]any{
		"executionPayload": map[string]any{
			"parentHash": data(h.ParentHash[:]), "feeRecipient": data(h.Coinbase[:]),
			"stateRoot": data(h.StateRoot[:]), "receiptsRoot": data(h.ReceiptsRoot[:]),
			"logsBloom": data(h.LogsBloom[:]), "prevRandao": data(h.MixHash[:]),
			"blockNumber": quantity(h.Number), "gasLimit": quantity(h.GasLimit),
			"gasUsed": quantity(h.GasUsed), "timestamp": quantity(h.Timestamp),
			"extraData": data(h.ExtraData), "baseFeePerGas": "0x" + h.BaseFee.Text(16),
			"blockHash": data(hash[:]), "transactions": txs, "withdrawals": ws,
			"blobGasUsed": quantity(h.BlobGasUsed), "excessBlobGas": quantity(h.ExcessBlobGas),
		},
		"blockValue":            "0x0", // revenu du proposeur : pas encore calculé
		"blobsBundle":           map[string]any{"commitments": []data{}, "proofs": []data{}, "blobs": []data{}},
		"shouldOverrideBuilder": false,
		"executionRequests":     reqs,
	}
}
