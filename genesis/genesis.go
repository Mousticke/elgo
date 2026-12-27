// Package genesis lit le fichier genesis.json d'un réseau.
package genesis

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"

	"elgo/crypto"
	"elgo/state"
)

// jsonAccount reflète une entrée de "alloc" : tout y est écrit en texte.
type jsonAccount struct {
	Balance string            `json:"balance"`
	Nonce   string            `json:"nonce"`
	Code    string            `json:"code"`
	Storage map[string]string `json:"storage"`
}

// Load lit la section "alloc" et construit l'état initial.
func Load(r io.Reader) (state.State, error) {
	var file struct {
		Alloc map[string]jsonAccount `json:"alloc"`
	}
	if err := json.NewDecoder(r).Decode(&file); err != nil {
		return nil, err
	}

	s := state.State{}
	for addrText, ja := range file.Alloc {
		addr, account, err := parseAccount(addrText, ja)
		if err != nil {
			return nil, fmt.Errorf("compte %s : %w", addrText, err)
		}
		s[addr] = account
	}
	return s, nil
}

func parseAccount(addrText string, ja jsonAccount) (addr state.Address, a *state.Account, err error) {
	b, err := parseHex(addrText)
	if err != nil || len(b) != len(addr) {
		return addr, nil, fmt.Errorf("adresse invalide")
	}
	copy(addr[:], b)

	a = &state.Account{Storage: map[crypto.Hash]crypto.Hash{}}

	balance, ok := new(big.Int).SetString(ja.Balance, 0) // décimal ou 0x...
	if !ok || balance.Sign() < 0 {
		return addr, nil, fmt.Errorf("solde invalide %q", ja.Balance)
	}
	a.Balance = balance

	if ja.Nonce != "" {
		if a.Nonce, err = strconv.ParseUint(ja.Nonce, 0, 64); err != nil {
			return addr, nil, err
		}
	}
	if a.Code, err = parseHex(ja.Code); err != nil {
		return addr, nil, err
	}
	for k, v := range ja.Storage {
		slot, err := parseHash(k)
		if err != nil {
			return addr, nil, err
		}
		value, err := parseHash(v)
		if err != nil {
			return addr, nil, err
		}
		a.Storage[slot] = value
	}
	return addr, a, nil
}

func parseHex(s string) ([]byte, error) {
	return hex.DecodeString(strings.TrimPrefix(s, "0x"))
}

// parseHash complète à gauche avec des zéros jusqu'à 32 octets.
func parseHash(s string) (h crypto.Hash, err error) {
	b, err := parseHex(s)
	if err != nil {
		return h, err
	}
	if len(b) > len(h) {
		return h, fmt.Errorf("valeur trop longue %q", s)
	}
	copy(h[len(h)-len(b):], b)
	return h, nil
}
