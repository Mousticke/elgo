// Package engine parle avec le client de consensus.
package engine

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"sync"

	"elgo/chain"
	"elgo/crypto"
	"elgo/txpool"
)

// Error est une erreur JSON-RPC.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type status struct {
	Status          string  `json:"status"`
	LatestValidHash *data   `json:"latestValidHash"`
	ValidationError *string `json:"validationError"`
}

// API répond aux méthodes, une à la fois.
type API struct {
	mu       sync.Mutex
	chain    *chain.Chain
	pool     txpool.Pool
	payloads map[string]any // blocs construits, par identifiant

	subscribers map[chan [][]byte]bool // pairs à qui diffuser
}

func New(c *chain.Chain) *API {
	return &API{chain: c, payloads: map[string]any{}, subscribers: map[chan [][]byte]bool{}}
}

var methods = []string{"engine_newPayloadV4", "engine_forkchoiceUpdatedV3", "engine_getPayloadV5", "engine_getClientVersionV1"}

// Call exécute une méthode.
func (a *API) Call(method string, params []json.RawMessage) (any, *Error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	switch method {
	case "engine_newPayloadV4":
		return a.newPayload(params)
	case "engine_forkchoiceUpdatedV3":
		return a.forkchoice(params)
	case "engine_exchangeCapabilities":
		return methods, nil
	case "engine_getClientVersionV1":
		return []map[string]string{{"code": "EG", "name": "elgo", "version": "0.1.0", "commit": "0x00000000"}}, nil
	case "engine_getPayloadV5":
		var id data
		if len(params) != 1 || json.Unmarshal(params[0], &id) != nil {
			return nil, &Error{Code: -32602, Message: errParams.Error()}
		}
		if p, ok := a.payloads[hex.EncodeToString(id)]; ok {
			return p, nil
		}
		return nil, &Error{Code: -38001, Message: "bloc inconnu"}
	}
	return a.eth(method, params)
}

func invalid(latest *crypto.Hash, err error) status {
	msg := err.Error()
	s := status{Status: "INVALID", ValidationError: &msg}
	if latest != nil {
		d := data(latest[:])
		s.LatestValidHash = &d
	}
	return s
}

func (a *API) newPayload(params []json.RawMessage) (any, *Error) {
	bad := &Error{Code: -32602, Message: errParams.Error()}
	var p Payload
	var blobHashes, requests []data
	var root data
	if len(params) != 4 ||
		json.Unmarshal(params[0], &p) != nil || !p.complete() ||
		json.Unmarshal(params[1], &blobHashes) != nil || blobHashes == nil ||
		json.Unmarshal(params[2], &root) != nil || len(root) != 32 ||
		json.Unmarshal(params[3], &requests) != nil || requests == nil {
		return nil, bad
	}
	reqHash, err := requestsHash(requests)
	if err != nil {
		return nil, bad
	}

	b, size, err := p.toBlock(blobHashes, crypto.Hash(root), reqHash)
	if errors.Is(err, errParams) {
		return nil, bad
	}
	if err != nil {
		return invalid(nil, err), nil
	}

	err = a.chain.Insert(b, size)
	parent := b.Header.ParentHash
	switch {
	case errors.Is(err, chain.ErrStorage):
		return nil, &Error{Code: -32603, Message: err.Error()}
	case errors.Is(err, chain.ErrUnknownParent):
		return status{Status: "SYNCING"}, nil
	case err != nil:
		log.Printf("bloc %d refusé : %v", b.Header.Number, err)
		return invalid(&parent, err), nil
	}
	log.Printf("bloc %d validé (%d transactions)", b.Header.Number, len(b.Transactions))
	hash := b.Header.Hash()
	d := data(hash[:])
	return status{Status: "VALID", LatestValidHash: &d}, nil
}

// forkchoice : le consensus indique quelle branche est la bonne.
func (a *API) forkchoice(params []json.RawMessage) (any, *Error) {
	var f struct {
		Head      data `json:"headBlockHash"`
		Safe      data `json:"safeBlockHash"`
		Finalized data `json:"finalizedBlockHash"`
	}
	if len(params) < 1 || json.Unmarshal(params[0], &f) != nil ||
		len(f.Head) != 32 || len(f.Safe) != 32 || len(f.Finalized) != 32 {
		return nil, &Error{Code: -32602, Message: errParams.Error()}
	}
	result := map[string]any{"payloadId": nil}
	head := crypto.Hash(f.Head)
	if a.chain.Header(head) == nil {
		result["payloadStatus"] = status{Status: "SYNCING"}
		return result, nil
	}
	for _, d := range []data{f.Safe, f.Finalized} {
		if h := crypto.Hash(d); h != (crypto.Hash{}) && a.chain.Header(h) == nil {
			return nil, &Error{Code: -38002, Message: "état de forkchoice invalide"}
		}
	}
	if err := a.chain.SetHead(head); err != nil {
		return nil, &Error{Code: -32603, Message: err.Error()}
	}
	a.pool.Prune(a.chain.State(head))
	if len(params) > 1 && string(params[1]) != "null" {
		id, rpcErr := a.build(head, params[1])
		if rpcErr != nil {
			return nil, rpcErr
		}
		result["payloadId"] = id
	}
	result["payloadStatus"] = status{Status: "VALID", LatestValidHash: &f.Head}
	return result, nil
}
