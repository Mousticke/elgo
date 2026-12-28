package engine

import (
	"log"
	"time"

	"elgo/block"
	"elgo/eth"
)

// local décrit notre chaîne pour le protocole eth.
func (a *API) local() eth.Local {
	a.mu.Lock()
	defer a.mu.Unlock()
	genesis, _ := a.chain.Canonical(0)
	return eth.Local{ChainID: a.chain.ID, Genesis: genesis,
		Number: a.chain.Header(a.chain.Head).Number, Head: a.chain.Head}
}

// importBlock valide un bloc reçu d'un pair et en fait la nouvelle tête.
func (a *API) importBlock(raw []byte) error {
	b, err := block.Decode(raw)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.chain.Insert(b, len(raw)); err != nil {
		return err
	}
	return a.chain.SetHead(b.Header.Hash())
}

// Sync suit la chaîne d'un pair jusqu'à la première erreur.
//
// Sans client de consensus, nous FAISONS CONFIANCE au pair sur le choix de la
// branche. Chaque bloc est en revanche entièrement revérifié.
func (a *API) Sync(enode string) error {
	peer, err := eth.Connect(enode, a.local())
	if err != nil {
		return err
	}
	defer peer.Close()
	log.Print("connecté à ", peer.Name)

	for {
		next := a.local().Number + 1
		blocks, err := peer.Blocks(next, 64)
		if err != nil {
			return err
		}
		for _, raw := range blocks {
			if err := a.importBlock(raw); err != nil {
				return err
			}
		}
		if len(blocks) == 0 {
			time.Sleep(2 * time.Second) // à jour : on attend
			continue
		}
		log.Printf("synchronisé jusqu'au bloc %d", a.local().Number)
	}
}
