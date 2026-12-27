// La commande elgo calcule la racine d'état d'un fichier genesis.
package main

import (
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
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	s, err := genesis.Load(f)
	if err != nil {
		return err
	}
	fmt.Printf("%d comptes\nracine d'état : 0x%x\n", len(s), s.Root())
	return nil
}
