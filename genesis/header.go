package genesis

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"

	"elgo/block"
	"elgo/crypto"
	"elgo/rlp"
	"elgo/trie"
)

// Header construit l'en-tête du bloc 0 à partir du fichier et de la racine d'état.
func Header(data []byte, stateRoot crypto.Hash) (*block.Header, error) {
	var f struct {
		Config struct {
			CancunTime *uint64 `json:"cancunTime"`
			PragueTime *uint64 `json:"pragueTime"`
		} `json:"config"`
		Coinbase   string `json:"coinbase"`
		Difficulty string `json:"difficulty"`
		ExtraData  string `json:"extraData"`
		GasLimit   string `json:"gasLimit"`
		Nonce      string `json:"nonce"`
		MixHash    string `json:"mixhash"`
		ParentHash string `json:"parentHash"`
		Timestamp  string `json:"timestamp"`
		BaseFee    string `json:"baseFeePerGas"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}

	// En cas d'erreur, on garde la première et on la renvoie à la fin.
	var firstErr error
	check := func(name string, err error) {
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("champ %s : %w", name, err)
		}
	}
	number := func(name, s string) uint64 {
		n, err := strconv.ParseUint(s, 0, 64)
		check(name, err)
		return n
	}
	hash := func(name, s string) crypto.Hash {
		h, err := parseHash(s)
		check(name, err)
		return h
	}

	emptyRoot := new(trie.Trie).Hash()
	h := &block.Header{
		ParentHash:       hash("parentHash", f.ParentHash),
		OmmersHash:       crypto.Keccak256(rlp.EncodeList()),
		StateRoot:        stateRoot,
		TransactionsRoot: emptyRoot,
		ReceiptsRoot:     emptyRoot,
		WithdrawalsRoot:  emptyRoot,
		GasLimit:         number("gasLimit", f.GasLimit),
		Timestamp:        number("timestamp", f.Timestamp),
		MixHash:          hash("mixhash", f.MixHash),
		BaseFee:          big.NewInt(1_000_000_000), // valeur initiale de London
	}

	// Ce code gère les réseaux qui démarrent en Cancun ou après.
	if f.Config.CancunTime == nil || *f.Config.CancunTime > h.Timestamp {
		return nil, errors.New("genesis antérieur à Cancun non géré")
	}
	if f.Config.PragueTime != nil && *f.Config.PragueTime <= h.Timestamp {
		empty := crypto.Hash(sha256.Sum256(nil)) // aucune demande
		h.RequestsHash = &empty
	}

	coinbase, err := parseHex(f.Coinbase)
	check("coinbase", err)
	copy(h.Coinbase[:], coinbase)

	h.ExtraData, err = parseHex(f.ExtraData)
	check("extraData", err)

	binary.BigEndian.PutUint64(h.Nonce[:], number("nonce", f.Nonce))

	var ok bool
	if h.Difficulty, ok = new(big.Int).SetString(f.Difficulty, 0); !ok {
		check("difficulty", errors.New("nombre invalide"))
	}
	if f.BaseFee != "" {
		if h.BaseFee, ok = new(big.Int).SetString(f.BaseFee, 0); !ok {
			check("baseFeePerGas", errors.New("nombre invalide"))
		}
	}
	return h, firstErr
}
