// La commande elgo calcule le bloc 0 d'un fichier genesis.
package main

import (
	"bytes"
	"fmt"
	"os"

	"elgo/genesis"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage : elgo <genesis.json>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
}

func run(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	s, err := genesis.Load(bytes.NewReader(data))
	if err != nil {
		return err
	}
	root := s.Root()
	header, err := genesis.Header(data, root)
	if err != nil {
		return err
	}
	fmt.Printf("%d comptes\nracine d'état : 0x%x\n", len(s), root)
	fmt.Printf("hash du bloc 0 : 0x%x\n", header.Hash())
	return nil
}
