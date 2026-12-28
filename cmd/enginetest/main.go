// La commande enginetest rejoue les tests officiels de l'Engine API (Osaka).
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"elgo/chain"
	"elgo/core"
	"elgo/crypto"
	"elgo/engine"
	"elgo/genesis"
	"elgo/state"
	"elgo/trie"
)

type testCase struct {
	Network string          `json:"network"`
	Pre     json.RawMessage `json:"pre"`
	Genesis map[string]any  `json:"genesisBlockHeader"`
	Head    string          `json:"lastblockhash"`
	Config  struct {
		ChainID string `json:"chainid"`
	} `json:"config"`
	Payloads []struct {
		Params          []json.RawMessage `json:"params"`
		ValidationError string            `json:"validationError"`
		ErrorCode       string            `json:"errorCode"`
	} `json:"engineNewPayloads"`
}

var persistent = flag.Bool("persistent", false, "garder l'état dans des tries")

func main() {
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage : enginetest <dossier>")
		os.Exit(2)
	}
	log.SetOutput(io.Discard) // sinon une ligne par bloc

	passed, failed := 0, 0
	reasons := map[string]int{}
	err := filepath.WalkDir(flag.Arg(0), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var file map[string]testCase
		if err := json.Unmarshal(raw, &file); err != nil {
			return fmt.Errorf("%s : %w", path, err)
		}
		for _, tc := range file {
			if tc.Network != "Osaka" {
				continue
			}
			if err := run(tc); err != nil {
				failed++
				reasons[err.Error()]++
			} else {
				passed++
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
	fmt.Printf("réussis %d, échoués %d\n", passed, failed)
	keys := make([]string, 0, len(reasons))
	for k := range reasons {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return reasons[b] - reasons[a] })
	for _, k := range keys[:min(len(keys), 15)] {
		fmt.Printf("%7d  %s\n", reasons[k], k)
	}
}

func run(tc testCase) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic : %v", r)
		}
	}()
	pre := append(append([]byte(`{"alloc":`), tc.Pre...), '}')
	s, err := genesis.Load(bytes.NewReader(pre))
	if err != nil {
		return err
	}

	// L'en-tête du genesis utilise d'autres noms de champs que genesis.json.
	g := tc.Genesis
	header, err := genesis.Header(mustJSON(map[string]any{
		"config":   map[string]any{"cancunTime": 0, "pragueTime": 0},
		"coinbase": g["coinbase"], "difficulty": g["difficulty"], "extraData": g["extraData"],
		"gasLimit": g["gasLimit"], "nonce": g["nonce"], "mixhash": g["mixHash"],
		"parentHash": g["parentHash"], "timestamp": g["timestamp"], "baseFeePerGas": g["baseFeePerGas"],
	}), s.Root())
	if err != nil {
		return err
	}
	header.Number, _ = strconv.ParseUint(fmt.Sprint(g["number"]), 0, 64)
	excess, _ := strconv.ParseUint(fmt.Sprint(g["excessBlobGas"]), 0, 64)
	blobGas, _ := strconv.ParseUint(fmt.Sprint(g["blobGasUsed"]), 0, 64)
	header.ExcessBlobGas, header.BlobGasUsed = excess, blobGas
	if h := header.Hash(); "0x"+hex.EncodeToString(h[:]) != g["hash"] {
		return errors.New("hash du genesis")
	}

	id, ok := new(big.Int).SetString(tc.Config.ChainID, 0)
	if !ok {
		return errors.New("chainid")
	}
	var backend state.Backend = s
	if *persistent {
		if backend, err = state.Import(trie.MemDB{}, s); err != nil {
			return err
		}
	}
	c, err := chain.New(id, header, backend)
	if err != nil {
		return err
	}
	api := engine.New(c)

	for i, p := range tc.Payloads {
		result, rpcErr := api.Call("engine_newPayloadV4", p.Params)
		if p.ErrorCode != "" {
			if rpcErr == nil || strconv.Itoa(rpcErr.Code) != p.ErrorCode {
				return fmt.Errorf("payload %d : erreur %s attendue", i, p.ErrorCode)
			}
			continue
		}
		if rpcErr != nil {
			return fmt.Errorf("payload %d : %s", i, rpcErr.Message)
		}
		var got struct {
			Status string `json:"status"`
			Hash   string `json:"latestValidHash"`
			Error  string `json:"validationError"`
		}
		if err := json.Unmarshal(mustJSON(result), &got); err != nil {
			return err
		}
		want := "VALID"
		if p.ValidationError != "" {
			want = "INVALID"
		}
		if got.Status != want {
			return fmt.Errorf("payload %d : %s au lieu de %s %s", i, got.Status, want, got.Error)
		}
		if want == "VALID" {
			if err := rebuild(c, got.Hash); err != nil {
				return fmt.Errorf("payload %d : %w", i, err)
			}
			state := fmt.Sprintf(`{"headBlockHash":%q,"safeBlockHash":%q,"finalizedBlockHash":%q}`,
				got.Hash, got.Hash, got.Hash)
			if _, e := api.Call("engine_forkchoiceUpdatedV3", []json.RawMessage{[]byte(state)}); e != nil {
				return errors.New(e.Message)
			}
		}
	}
	if "0x"+hex.EncodeToString(c.Head[:]) != tc.Head {
		return errors.New("mauvais dernier bloc")
	}
	return nil
}

// rebuild reconstruit un bloc valide : on doit retrouver le même hash.
func rebuild(c *chain.Chain, text string) error {
	raw, err := hex.DecodeString(strings.TrimPrefix(text, "0x"))
	if err != nil || len(raw) != 32 {
		return errors.New("hash illisible")
	}
	want := c.Block(crypto.Hash(raw))
	h := want.Header
	got, _, err := c.Build(h.ParentHash, core.Proposal{
		Timestamp: h.Timestamp, Random: h.MixHash, FeeRecipient: h.Coinbase,
		BeaconRoot: h.ParentBeaconRoot, Withdrawals: want.Withdrawals,
		GasLimit: h.GasLimit, ExtraData: h.ExtraData,
	}, want.Transactions)
	if err != nil {
		return err
	}
	if got.Header.Hash() != h.Hash() {
		return errors.New("le bloc reconstruit diffère")
	}
	return nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
