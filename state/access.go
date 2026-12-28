package state

// AccessAddress marque une adresse comme accédée et dit si c'était la première fois.
func (db *DB) AccessAddress(addr Address) (cold bool) {
	if db.warmAddr[addr] {
		return false
	}
	db.warmAddr[addr] = true
	db.journal = append(db.journal, func() { delete(db.warmAddr, addr) })
	return true
}

// Code renvoie le code d'un compte (vide s'il n'existe pas).
func (db *DB) Code(addr Address) []byte {
	if a := db.Accounts.Account(addr); a != nil {
		return a.Code
	}
	return nil
}
