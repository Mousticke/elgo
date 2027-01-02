package engine

import (
	"log"
	"time"

	"elgo/block"
	"elgo/crypto"
	"elgo/eth"
	"elgo/rlp"
)

// Local, Header, Number et Body font de l'API un eth.Provider.
func (a *API) Header(number uint64) ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	hash, ok := a.chain.Canonical(number)
	if !ok {
		return nil, false
	}
	return a.chain.Header(hash).Encode(), true
}

func (a *API) Number(hash crypto.Hash) (uint64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	h := a.chain.Header(hash)
	if h == nil {
		return 0, false
	}
	return h.Number, true
}

// Body renvoie [transactions, ommers, retraits].
func (a *API) Body(hash crypto.Hash) ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.chain.Header(hash) == nil {
		return nil, false
	}
	b := a.chain.Block(hash)
	if b == nil { // bloc 0 : corps vide
		empty := rlp.EncodeList()
		return rlp.EncodeList(empty, empty, empty), true
	}
	item, err := rlp.Decode(b.Encode())
	if err != nil {
		return nil, false
	}
	return rlp.EncodeList(item.Items[1].Encode(), item.Items[2].Encode(), item.Items[3].Encode()), true
}

// Local décrit notre chaîne pour le protocole eth.
func (a *API) Local() eth.Local {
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
	// Avec plusieurs pairs, un retardataire ne doit pas faire reculer la tête.
	if b.Header.Number <= a.chain.Header(a.chain.Head).Number {
		return nil
	}
	if err := a.chain.SetHead(b.Header.Hash()); err != nil {
		return err
	}
	a.pool.Prune(a.chain.State(a.chain.Head))
	return nil
}

// Sync suit la chaîne d'un pair jusqu'à la première erreur.
//
// Sans client de consensus, nous FAISONS CONFIANCE au pair sur le choix de la
// branche. Chaque bloc est en revanche entièrement revérifié.
func (a *API) Sync(enode string) error {
	peer, err := eth.Connect(enode, a)
	if err != nil {
		return err
	}
	defer peer.Close()
	log.Print("connecté à ", peer.Name)

	for {
		next := a.Local().Number + 1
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
		log.Printf("synchronisé jusqu'au bloc %d", a.Local().Number)
	}
}