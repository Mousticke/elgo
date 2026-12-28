package engine

import (
	"encoding/json"
	"math/big"
	"net/http"
	"strings"

	"elgo/state"
)

// eth répond aux méthodes publiques. Le verrou est déjà pris.
func (a *API) eth(method string, params []json.RawMessage) (any, *Error) {
	head := a.chain.State(a.chain.Head)
	switch method {
	case "eth_chainId":
		return "0x" + a.chain.ID.Text(16), nil
	case "eth_blockNumber":
		return quantity(a.chain.Header(a.chain.Head).Number), nil
	case "eth_syncing":
		return false, nil
	case "eth_getBalance", "eth_getTransactionCount":
		var addr data
		if len(params) < 1 || json.Unmarshal(params[0], &addr) != nil || len(addr) != 20 ||
			(len(params) > 1 && string(params[1]) != `"latest"`) {
			return nil, &Error{-32602, "attendu : adresse et \"latest\""}
		}
		account := head.Account(state.Address(addr))
		if method == "eth_getTransactionCount" {
			var n uint64
			if account != nil {
				n = account.Nonce
			}
			return quantity(n), nil
		}
		balance := new(big.Int)
		if account != nil && account.Balance != nil {
			balance = account.Balance
		}
		return "0x" + balance.Text(16), nil
	case "eth_sendRawTransaction":
		var raw data
		if len(params) != 1 || json.Unmarshal(params[0], &raw) != nil {
			return nil, &Error{-32602, errParams.Error()}
		}
		hash, err := a.pool.Add(raw, head, a.chain.ID)
		if err != nil {
			return nil, &Error{-32000, err.Error()}
		}
		return data(hash[:]), nil
	}
	return nil, &Error{-32601, "méthode inconnue : " + method}
}

// PublicHandler sert les méthodes eth_ sans jeton, et elles seules.
func (a *API) PublicHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Exiger ce type empêche une page web quelconque d'appeler le nœud local.
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "Content-Type application/json requis", http.StatusUnsupportedMediaType)
			return
		}
		serve(w, r, func(method string, params []json.RawMessage) (any, *Error) {
			if !strings.HasPrefix(method, "eth_") {
				return nil, &Error{-32601, "méthode non publique"}
			}
			return a.Call(method, params)
		})
	})
}
