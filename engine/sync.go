package engine

import (
	"errors"
	"log"
	"time"

	"elgo/block"
	"elgo/chain"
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

// importBlock valide un bloc reçu d'un pair et renvoie son numéro. Il devient
// la tête seulement si sa branche dépasse la nôtre.
func (a *API) importBlock(raw []byte) (uint64, error) {
	b, err := block.Decode(raw)
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.chain.Insert(b, len(raw)); err != nil {
		return 0, err
	}
	if b.Header.Number <= a.chain.Header(a.chain.Head).Number {
		return b.Header.Number, nil
	}
	return b.Header.Number, a.setHead(b.Header.Hash())
}

const (
	batch    = 64
	stepBack = 16  // recul quand les branches divergent
	maxReorg = 128 // au-delà, on refuse de suivre
)

// source fournit des blocs : un pair, ou un faux pair dans les tests.
type source interface {
	Blocks(from, n uint64) ([][]byte, error)
}

// syncStep demande des blocs à partir de cursor et renvoie d'où continuer.
func (a *API) syncStep(peer source, cursor uint64) (next uint64, received int, err error) {
	blocks, err := peer.Blocks(cursor, batch)
	if err != nil {
		return cursor, 0, err
	}
	for i, raw := range blocks {
		number, err := a.importBlock(raw)
		// Le premier bloc n'a pas de parent connu : le pair est sur une
		// autre branche. On recule pour trouver l'ancêtre commun.
		if errors.Is(err, chain.ErrUnknownParent) && i == 0 && cursor > 1 {
			back := cursor - min(cursor-1, stepBack)
			if back+maxReorg < a.Local().Number {
				return cursor, 0, errors.New("réorganisation trop profonde")
			}
			return back, len(blocks), nil
		}
		if err != nil {
			return cursor, 0, err
		}
		cursor = number + 1
	}
	return cursor, len(blocks), nil
}

// Sync suit la chaîne d'un pair jusqu'à la première erreur.
//
// Sans client de consensus, nous FAISONS CONFIANCE au pair : nous adoptons sa
// branche dès qu'elle est plus longue. Chaque bloc est revérifié en entier.
func (a *API) Sync(enode string) error {
	peer, err := eth.Connect(enode, a)
	if err != nil {
		return err
	}
	defer peer.Close()
	log.Print("connecté à ", peer.Name)

	cursor := a.Local().Number + 1
	for {
		next, received, err := a.syncStep(peer, cursor)
		if err != nil {
			return err
		}
		cursor = next
		if received == 0 {
			time.Sleep(2 * time.Second) // à jour : on attend
			continue
		}
		log.Printf("synchronisé, tête au bloc %d", a.Local().Number)
	}
}
