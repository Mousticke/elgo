package engine

import "elgo/crypto"

// setHead change de tête. Si une branche est abandonnée, ses transactions
// retournent dans la file d'attente. Le verrou est déjà pris.
func (a *API) setHead(hash crypto.Hash) error {
	old := a.chain.Head
	if err := a.chain.SetHead(hash); err != nil {
		return err
	}
	// On remonte l'ancienne branche jusqu'à retrouver la nouvelle.
	var abandoned [][]byte
	for h := old; ; {
		header := a.chain.Header(h)
		if canonical, ok := a.chain.Canonical(header.Number); ok && canonical == h {
			break
		}
		if b := a.chain.Block(h); b != nil {
			// Les blocs les plus anciens d'abord, pour que les nonces se suivent.
			abandoned = append(append([][]byte{}, b.Transactions...), abandoned...)
		}
		h = header.ParentHash
	}
	state := a.chain.State(hash)
	a.pool.Prune(state)
	for _, raw := range abandoned {
		a.pool.Add(raw, state, a.chain.ID) // déjà incluse ailleurs : refusée
	}
	return nil
}
