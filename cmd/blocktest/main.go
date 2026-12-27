// La commande blocktest exécute les "blockchain tests" officiels (Osaka).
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
	"strings"

	"elgo/block"
	"elgo/core"
	"elgo/crypto"
	"elgo/genesis"
	"elgo/state"
)

type testCase struct {
	Network string          `json:"network"`
	Pre     json.RawMessage `json:"pre"`
	Genesis string          `json:"genesisRLP"`
	Head    string          `json:"lastblockhash"`
	Config  struct {
		ChainID string `json:"chainid"`
	} `json:"config"`
	Blocks []struct {
		RLP    string `json:"rlp"`
		Expect string `json:"expectException"`
	} `json:"blocks"`
}

type node struct {
	header *block.Header
	state  state.State
}

var verbose = flag.Bool("v", false, "afficher chaque échec")

func main() {
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage : blocktest [-v] <dossier>")
		os.Exit(2)
	}
	passed, failed := 0, 0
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
			if tc.Network != "Osaka" {
				continue
			}
			if err := run(tc); err != nil {
				failed++
				reasons[err.Error()]++
				if *verbose {
					fmt.Println("ÉCHEC", name, ":", err)
				}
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

func unhex(s string) []byte {
	b, _ := hex.DecodeString(strings.TrimPrefix(s, "0x"))
	return b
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
	first, err := block.Decode(unhex(tc.Genesis))
	if err != nil {
		return fmt.Errorf("genesis : %w", err)
	}
	if s.Root() != first.Header.StateRoot {
		return errors.New("racine d'état du genesis")
	}
	chainID, ok := new(big.Int).SetString(tc.Config.ChainID, 0)
	if !ok {
		return errors.New("chainid")
	}

	head := first.Header.Hash()
	nodes := map[crypto.Hash]node{head: {first.Header, s}}

	for i, entry := range tc.Blocks {
		raw := unhex(entry.RLP)
		b, err := block.Decode(raw)
		if err == nil {
			err = process(nodes, b, len(raw), chainID)
		}
		switch {
		case entry.Expect == "" && err != nil:
			return fmt.Errorf("bloc %d refusé : %w", i, err)
		case entry.Expect != "" && err == nil:
			return fmt.Errorf("bloc accepté à tort : %s", entry.Expect)
		case err == nil:
			head = b.Header.Hash()
		}
	}
	if "0x"+hex.EncodeToString(head[:]) != tc.Head {
		return errors.New("mauvais dernier bloc")
	}
	return nil
}

// process ajoute un bloc valide à l'arbre des blocs connus.
func process(nodes map[crypto.Hash]node, b *block.Block, size int, chainID *big.Int) error {
	parent, ok := nodes[b.Header.ParentHash]
	if !ok {
		return errors.New("parent inconnu")
	}
	chain := core.Chain{ChainID: chainID, BlockHash: func(number uint64) crypto.Hash {
		h := parent.header
		for h.Number > number {
			h = nodes[h.ParentHash].header
		}
		return h.Hash()
	}}
	s := parent.state.Copy()
	if err := core.Process(s, b, parent.header, size, chain); err != nil {
		return err
	}
	nodes[b.Header.Hash()] = node{b.Header, s}
	return nil
}
