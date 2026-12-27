// La commande statetest exécute les "state tests" officiels (fork Osaka).
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"elgo/core"
	"elgo/crypto"
	"elgo/genesis"
	"elgo/rlp"
	"elgo/state"
	"elgo/tx"
)

type testCase struct {
	Env struct {
		Coinbase string `json:"currentCoinbase"`
		GasLimit string `json:"currentGasLimit"`
		BaseFee  string `json:"currentBaseFee"`
		Number   string `json:"currentNumber"`
		Time     string `json:"currentTimestamp"`
		Random   string `json:"currentRandom"`
		Excess   string `json:"currentExcessBlobGas"`
	} `json:"env"`
	Config struct {
		ChainID string `json:"chainid"`
	} `json:"config"`
	Pre  json.RawMessage `json:"pre"`
	Post map[string][]struct {
		Root    string `json:"hash"`
		Logs    string `json:"logs"`
		TxBytes string `json:"txbytes"`
	} `json:"post"`
}

type outcome int

const (
	passed outcome = iota
	failed
	skipped // fonctionnalité pas encore écrite
)

var verbose = flag.Bool("v", false, "afficher chaque échec")

func main() {
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage : statetest [-v] <dossier>")
		os.Exit(2)
	}

	var count [3]int
	reasons := map[string]int{}

	err := filepath.WalkDir(flag.Arg(0), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var file map[string]testCase
		if err := json.Unmarshal(data, &file); err != nil {
			return fmt.Errorf("%s : %w", path, err)
		}
		for name, tc := range file {
			for i := range tc.Post["Osaka"] {
				result, reason := run(tc, i)
				count[result]++
				if result != passed {
					reasons[reason]++
				}
				if result == failed && *verbose {
					fmt.Println("ÉCHEC", name, ":", reason)
				}
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}

	fmt.Printf("réussis %d, échoués %d, non gérés %d\n", count[passed], count[failed], count[skipped])

	// Les raisons les plus fréquentes disent quoi écrire ensuite.
	keys := make([]string, 0, len(reasons))
	for k := range reasons {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return reasons[b] - reasons[a] })
	for _, k := range keys[:min(len(keys), 20)] {
		fmt.Printf("%7d  %s\n", reasons[k], k)
	}
}

func run(tc testCase, i int) (result outcome, reason string) {
	// Un plantage est un échec, pas la fin de toute la campagne.
	defer func() {
		if r := recover(); r != nil {
			result, reason = failed, fmt.Sprint("panic : ", r)
		}
	}()
	post := tc.Post["Osaka"][i]

	pre := append(append([]byte(`{"alloc":`), tc.Pre...), '}')
	s, err := genesis.Load(bytes.NewReader(pre))
	if err != nil {
		return failed, "lecture de pre : " + err.Error()
	}

	var env core.Env
	var ok1, ok2 bool
	env.ChainID, ok1 = new(big.Int).SetString(tc.Config.ChainID, 0)
	env.BaseFee, ok2 = new(big.Int).SetString(tc.Env.BaseFee, 0)
	env.GasAvailable, err = strconv.ParseUint(tc.Env.GasLimit, 0, 64)
	coinbase, err2 := hex.DecodeString(strings.TrimPrefix(tc.Env.Coinbase, "0x"))
	if !ok1 || !ok2 || err != nil || err2 != nil || len(coinbase) != 20 {
		return failed, "lecture de env"
	}
	env.Coinbase = state.Address(coinbase)
	env.Number, _ = strconv.ParseUint(tc.Env.Number, 0, 64)
	env.Timestamp, _ = strconv.ParseUint(tc.Env.Time, 0, 64)
	env.ExcessBlobGas, _ = strconv.ParseUint(tc.Env.Excess, 0, 64)
	random, _ := hex.DecodeString(strings.TrimPrefix(tc.Env.Random, "0x"))
	copy(env.Random[:], random)
	// Convention des state tests : hash du bloc n = keccak("n").
	env.BlockHash = func(n uint64) crypto.Hash {
		return crypto.Keccak256([]byte(strconv.FormatUint(n, 10)))
	}

	raw, err := hex.DecodeString(strings.TrimPrefix(post.TxBytes, "0x"))
	if err != nil {
		return failed, "lecture de txbytes"
	}

	var logs []state.Log
	transaction, err := tx.Decode(raw)
	if err == nil {
		var res *core.Result
		res, err = core.Apply(s, transaction, env)
		if err == nil {
			logs = res.Logs
		}
	} else if len(raw) > 0 && (raw[0] == 1 || raw[0] == 3 || raw[0] == 4) {
		return skipped, fmt.Sprintf("transaction de type %d", raw[0])
	}
	if errors.Is(err, core.ErrUnsupported) {
		return skipped, err.Error()
	}
	// Toute autre erreur : transaction refusée, l'état reste intact.

	root := s.Root()
	if "0x"+hex.EncodeToString(root[:]) != post.Root {
		if err != nil {
			return failed, "racine différente, transaction refusée : " + err.Error()
		}
		return failed, "racine d'état différente"
	}
	logsHash := hashLogs(logs)
	if "0x"+hex.EncodeToString(logsHash[:]) != post.Logs {
		return failed, "logs différents"
	}
	return passed, ""
}

// hashLogs calcule keccak(RLP([[adresse, topics, données], ...])).
func hashLogs(logs []state.Log) crypto.Hash {
	var items [][]byte
	for _, l := range logs {
		var topics [][]byte
		for _, t := range l.Topics {
			topics = append(topics, rlp.EncodeBytes(t[:]))
		}
		items = append(items, rlp.EncodeList(
			rlp.EncodeBytes(l.Address[:]), rlp.EncodeList(topics...), rlp.EncodeBytes(l.Data)))
	}
	return crypto.Keccak256(rlp.EncodeList(items...))
}
