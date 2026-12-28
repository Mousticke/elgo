package engine

import "elgo/crypto"

// addTx ajoute une transaction et, si elle est nouvelle, la diffuse.
// Le verrou est déjà pris.
func (a *API) addTx(raw []byte) (crypto.Hash, error) {
	_, known := a.pool.Get(crypto.Keccak256(raw))
	hash, err := a.pool.Add(raw, a.chain.State(a.chain.Head), a.chain.ID)
	if err == nil && !known {
		tx := append([]byte(nil), raw...)
		for queue := range a.subscribers {
			select {
			case queue <- [][]byte{tx}:
			default: // pair trop lent : tant pis pour lui
			}
		}
	}
	return hash, err
}

// AddTx reçoit une transaction d'un pair.
func (a *API) AddTx(raw []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.addTx(raw)
}

// Tx renvoie une transaction en attente.
func (a *API) Tx(hash crypto.Hash) ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pool.Get(hash)
}

// Join appelle push pour les transactions en attente, puis pour les nouvelles.
// L'envoi se fait à part : un pair lent ne bloque jamais le nœud.
func (a *API) Join(push func([][]byte)) (leave func()) {
	queue := make(chan [][]byte, 256)
	a.mu.Lock()
	a.subscribers[queue] = true
	queue <- a.pool.Pending()
	a.mu.Unlock()

	go func() {
		for txs := range queue {
			push(txs)
		}
	}()
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.subscribers, queue)
		close(queue)
	}
}
