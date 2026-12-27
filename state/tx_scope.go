package state

import "elgo/crypto"

// Données qui ne durent qu'une transaction.

// Transient lit le stockage temporaire (TLOAD).
func (db *DB) Transient(addr Address, slot crypto.Hash) crypto.Hash {
	return db.transient[slotKey{addr, slot}]
}

// SetTransient l'écrit (TSTORE), de façon annulable.
func (db *DB) SetTransient(addr Address, slot, value crypto.Hash) {
	key := slotKey{addr, slot}
	old := db.transient[key]
	db.transient[key] = value
	db.journal = append(db.journal, func() { db.transient[key] = old })
}

// MarkCreated note qu'un contrat est né pendant cette transaction.
func (db *DB) MarkCreated(addr Address) {
	db.created[addr] = true
	db.journal = append(db.journal, func() { delete(db.created, addr) })
}

func (db *DB) WasCreated(addr Address) bool { return db.created[addr] }

// Destroy prévoit la suppression d'un compte à la fin de la transaction.
func (db *DB) Destroy(addr Address) {
	if db.destroyed[addr] {
		return
	}
	db.destroyed[addr] = true
	db.journal = append(db.journal, func() { delete(db.destroyed, addr) })
}

// Finalize applique les suppressions prévues.
func (db *DB) Finalize() {
	for addr := range db.destroyed {
		delete(db.Accounts, addr)
	}
}
