package state

// ensure renvoie le compte, en le créant (de façon annulable) s'il n'existe pas.
func (db *DB) ensure(addr Address) *Account {
	a := db.Accounts.Account(addr)
	if a == nil {
		a = &Account{}
		db.Accounts.set(addr, a)
		db.journal = append(db.journal, func() { db.Accounts.remove(addr) })
	}
	return a
}

// Nonce renvoie le nonce d'un compte.
func (db *DB) Nonce(addr Address) uint64 {
	if a := db.Accounts.Account(addr); a != nil {
		return a.Nonce
	}
	return 0
}

func (db *DB) SetNonce(addr Address, nonce uint64) {
	a := db.ensure(addr)
	old := a.Nonce
	a.Nonce = nonce
	db.journal = append(db.journal, func() { a.Nonce = old })
}

func (db *DB) SetCode(addr Address, code []byte) {
	a := db.ensure(addr)
	old := a.Code
	a.Code = code
	db.journal = append(db.journal, func() { a.Code = old })
}

// Occupied dit si une adresse est déjà prise : on ne peut pas y déployer.
func (db *DB) Occupied(addr Address) bool {
	a := db.Accounts.Account(addr)
	if a == nil {
		return false
	}
	for _, v := range a.Storage {
		if v != ([32]byte{}) {
			return true
		}
	}
	if a.storage != nil && a.storage.Hash() != emptyRoot {
		return true
	}
	return a.Nonce != 0 || len(a.Code) != 0
}
