package state

// Account renvoie un compte pour le LIRE, ou nil s'il n'existe pas.
// Pour le modifier, passer par les méthodes de DB, qui savent annuler.
func (s State) Account(addr Address) *Account { return s[addr] }

// Account fait de même pendant une transaction.
func (db *DB) Account(addr Address) *Account { return db.Accounts.Account(addr) }
