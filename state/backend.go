package state

import "elgo/crypto"

// Backend est l'endroit d'où viennent les comptes : une map (State) ou un
// trie sur disque (Persistent).
type Backend interface {
	Account(Address) *Account // nil s'il n'existe pas
	Root() crypto.Hash
	Child() (Backend, error) // copie modifiable, pour le bloc suivant
	Err() error              // première erreur de lecture ou d'écriture

	set(Address, *Account)
	remove(Address)
}

func (s State) set(a Address, account *Account) { s[a] = account }
func (s State) remove(a Address)                { delete(s, a) }
func (s State) Err() error                      { return nil }
func (s State) Child() (Backend, error)         { return s.Copy(), nil }
