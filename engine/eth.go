package engine

import (
	"encoding/json"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"elgo/core"
	"elgo/crypto"
	"elgo/state"
)

const tip = 1_000_000_000 // pourboire conseillé : 1 gwei

var badParams = &Error{Code: -32602, Message: "paramètres invalides"}

func hexBig(n *big.Int) string { return "0x" + n.Text(16) }

// param décode le paramètre numéro i.
func param(params []json.RawMessage, i int, out any) bool {
	return i < len(params) && json.Unmarshal(params[i], out) == nil
}

// blockRef traduit "latest", un numéro ou {"blockHash":...} en hash de bloc.
func (a *API) blockRef(params []json.RawMessage, i int) (crypto.Hash, bool) {
	if i >= len(params) || string(params[i]) == "null" {
		return a.chain.Head, true
	}
	var tag string
	if json.Unmarshal(params[i], &tag) != nil {
		var ref struct {
			Hash data `json:"blockHash"`
		}
		if json.Unmarshal(params[i], &ref) != nil || len(ref.Hash) != 32 {
			return crypto.Hash{}, false
		}
		h := crypto.Hash(ref.Hash)
		return h, a.chain.Header(h) != nil
	}
	switch tag {
	case "latest", "pending", "safe", "finalized":
		return a.chain.Head, true
	case "earliest":
		return a.chain.Canonical(0)
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(tag, "0x"), 16, 64)
	if err != nil {
		return crypto.Hash{}, false
	}
	return a.chain.Canonical(n)
}

// eth répond aux méthodes publiques. Le verrou est déjà pris.
func (a *API) eth(method string, params []json.RawMessage) (any, *Error) {
	head := a.chain.Header(a.chain.Head)
	switch method {
	case "eth_chainId":
		return hexBig(a.chain.ID), nil
	case "net_version":
		return a.chain.ID.String(), nil
	case "web3_clientVersion":
		return "elgo/0.1.0", nil
	case "eth_blockNumber":
		return quantity(head.Number), nil
	case "eth_syncing":
		return false, nil
	case "eth_maxPriorityFeePerGas":
		return quantity(tip), nil
	case "eth_gasPrice":
		return hexBig(new(big.Int).Add(core.NextBaseFee(head), big.NewInt(tip))), nil
	case "eth_feeHistory":
		return a.feeHistory(params)

	case "eth_getBalance", "eth_getTransactionCount", "eth_getCode", "eth_getStorageAt":
		return a.account(method, params)
	case "eth_call", "eth_estimateGas":
		return a.simulate(method, params)

	case "eth_getBlockByNumber", "eth_getBlockByHash":
		var full bool
		param(params, 1, &full)
		var hash crypto.Hash
		var ok bool
		if method == "eth_getBlockByNumber" {
			hash, ok = a.blockRef(params, 0)
		} else {
			var d data
			if ok = param(params, 0, &d) && len(d) == 32; ok {
				hash = crypto.Hash(d)
			}
		}
		if !ok || a.chain.Header(hash) == nil {
			return nil, nil
		}
		return a.blockJSON(hash, full), nil

	case "eth_getTransactionByHash", "eth_getTransactionReceipt":
		var d data
		if !param(params, 0, &d) || len(d) != 32 {
			return nil, badParams
		}
		b, i, found := a.chain.FindTransaction(crypto.Hash(d))
		if !found {
			return nil, nil // inconnue ou pas encore incluse
		}
		if method == "eth_getTransactionByHash" {
			return txJSON(b, i), nil
		}
		return a.receiptJSON(b, i)

	case "eth_sendRawTransaction":
		var raw data
		if !param(params, 0, &raw) {
			return nil, badParams
		}
		hash, err := a.pool.Add(raw, a.chain.State(a.chain.Head), a.chain.ID)
		if err != nil {
			return nil, &Error{Code: -32000, Message: err.Error()}
		}
		return data(hash[:]), nil
	}
	return nil, &Error{Code: -32601, Message: "méthode inconnue : " + method}
}

func (a *API) account(method string, params []json.RawMessage) (any, *Error) {
	var addr data
	at := 1
	if method == "eth_getStorageAt" {
		at = 2
	}
	hash, ok := a.blockRef(params, at)
	if !param(params, 0, &addr) || len(addr) != 20 || !ok {
		return nil, badParams
	}
	s := a.chain.State(hash)
	db := state.NewDB(s)
	address := state.Address(addr)
	var result any
	switch method {
	case "eth_getBalance":
		result = hexBig(db.Balance(address))
	case "eth_getTransactionCount":
		result = quantity(db.Nonce(address))
	case "eth_getCode":
		result = data(db.Code(address))
	default:
		var text string
		n := new(big.Int)
		if !param(params, 1, &text) {
			return nil, badParams
		}
		if _, ok := n.SetString(strings.TrimPrefix(text, "0x"), 16); !ok || n.BitLen() > 256 || n.Sign() < 0 {
			return nil, badParams
		}
		var slot crypto.Hash
		n.FillBytes(slot[:])
		v := db.GetState(address, slot)
		result = data(v[:])
	}
	if err := s.Err(); err != nil {
		return nil, &Error{Code: -32603, Message: err.Error()}
	}
	return result, nil
}

func (a *API) simulate(method string, params []json.RawMessage) (any, *Error) {
	var args struct {
		From  data         `json:"from"`
		To    *data        `json:"to"`
		Gas   quantity     `json:"gas"`
		Value *bigQuantity `json:"value"`
		Data  data         `json:"data"`
		Input data         `json:"input"`
	}
	hash, ok := a.blockRef(params, 1)
	if !param(params, 0, &args) || !ok {
		return nil, badParams
	}
	call := core.Call{Gas: uint64(args.Gas), Data: args.Input}
	if call.Data == nil {
		call.Data = args.Data
	}
	copy(call.From[:], args.From)
	if args.To != nil {
		if len(*args.To) != 20 {
			return nil, badParams
		}
		to := [20]byte(*args.To)
		call.To = &to
	}
	if args.Value != nil {
		call.Value = &args.Value.n
	}

	var gas uint64
	var res *core.Result
	var err error
	if method == "eth_call" {
		res, err = a.chain.Call(hash, call)
	} else {
		gas, res, err = a.chain.EstimateGas(hash, call)
	}
	if err != nil {
		return nil, &Error{Code: -32000, Message: err.Error()}
	}
	if !res.Success {
		return nil, &Error{Code: 3, Message: "execution reverted", Data: data(res.Output)}
	}
	if method == "eth_call" {
		return data(res.Output), nil
	}
	return quantity(gas), nil
}

// PublicHandler sert les méthodes publiques sans jeton, et elles seules.
func (a *API) PublicHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Exiger ce type empêche une page web quelconque d'appeler le nœud local.
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "Content-Type application/json requis", http.StatusUnsupportedMediaType)
			return
		}
		serve(w, r, func(method string, params []json.RawMessage) (any, *Error) {
			prefix, _, _ := strings.Cut(method, "_")
			if prefix != "eth" && prefix != "net" && prefix != "web3" {
				return nil, &Error{Code: -32601, Message: "méthode non publique"}
			}
			return a.Call(method, params)
		})
	})
}
