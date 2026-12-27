package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// validToken vérifie un jeton JWT signé avec le secret partagé (HS256).
func validToken(token string, secret []byte, now time.Time) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return false
	}
	var header struct {
		Alg string `json:"alg"`
	}
	var claims struct {
		IssuedAt int64 `json:"iat"`
	}
	for i, target := range []any{&header, &claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil || json.Unmarshal(raw, target) != nil {
			return false
		}
	}
	age := now.Unix() - claims.IssuedAt
	return header.Alg == "HS256" && age >= -60 && age <= 60
}

// Handler sert le JSON-RPC sur HTTP.
func (a *API) Handler(secret []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !validToken(token, secret, time.Now()) {
			http.Error(w, "jeton invalide", http.StatusUnauthorized)
			return
		}
		serve(w, r, a.Call)
	})
}

// serve lit une requête JSON-RPC et écrit la réponse.
func serve(w http.ResponseWriter, r *http.Request, call func(string, []json.RawMessage) (any, *Error)) {
	var req struct {
		ID     json.RawMessage   `json:"id"`
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&req); err != nil {
		http.Error(w, "requête invalide", http.StatusBadRequest)
		return
	}
	result, rpcErr := call(req.Method, req.Params)
	resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	if rpcErr != nil {
		resp["error"] = rpcErr
	} else {
		resp["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
