package state

import "math/big"

// Empty indique un compte sans nonce, sans solde et sans code.
func (a *Account) Empty() bool {
	return a.Nonce == 0 && (a.Balance == nil || a.Balance.Sign() == 0) && len(a.Code) == 0
}

// Balance renvoie une copie du solde d'une adresse.
func (db *DB) Balance(addr Address) *big.Int {
	if a := db.Accounts.Account(addr); a != nil && a.Balance != nil {
		return new(big.Int).Set(a.Balance)
	}
	return new(big.Int)
}

// AddBalance ajoute amount (négatif pour retirer), de façon annulable.
func (db *DB) AddBalance(addr Address, amount *big.Int) {
	if amount.Sign() == 0 {
		return // ne pas créer de compte pour rien
	}
	a := db.Accounts.Account(addr)
	if a == nil {
		a = &Account{}
		db.Accounts.set(addr, a)
		db.journal = append(db.journal, func() { db.Accounts.remove(addr) })
	}
	old := a.Balance
	a.Balance = new(big.Int).Add(db.Balance(addr), amount)
	db.journal = append(db.journal, func() { a.Balance = old })
}

// DeleteIfEmpty supprime un compte vide touché par une transaction (EIP-161).
func (db *DB) DeleteIfEmpty(addr Address) {
	if a := db.Accounts.Account(addr); a != nil && a.Empty() {
		db.Accounts.remove(addr)
	}
}
