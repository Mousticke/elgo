package state

import "elgo/crypto"

type slotKey struct {
	addr Address
	slot crypto.Hash
}

// DB permet de modifier l'état pendant une transaction et d'annuler.
type DB struct {
	Accounts Backend
	Refund   int64 // gas à rembourser à la fin de la transaction
	Logs     []Log

	warm      map[slotKey]bool        // cases déjà accédées
	original  map[slotKey]crypto.Hash // valeurs en début de transaction
	warmAddr  map[Address]bool        // adresses déjà accédées
	transient map[slotKey]crypto.Hash
	created   map[Address]bool
	destroyed map[Address]bool
	journal   []func() // comment défaire chaque changement
}

// NewDB prépare l'état pour UNE transaction.
func NewDB(s Backend) *DB {
	return &DB{
		Accounts:  s,
		transient: map[slotKey]crypto.Hash{},
		created:   map[Address]bool{},
		destroyed: map[Address]bool{},
		warmAddr:  map[Address]bool{},
		warm:      map[slotKey]bool{},
		original:  map[slotKey]crypto.Hash{},
	}
}

// Snapshot marque le point où l'on pourra revenir.
func (db *DB) Snapshot() int { return len(db.journal) }

// Revert défait les changements, du plus récent au plus ancien.
func (db *DB) Revert(snapshot int) {
	for i := len(db.journal) - 1; i >= snapshot; i-- {
		db.journal[i]()
	}
	db.journal = db.journal[:snapshot]
}

// GetState lit une case de stockage (zéro si elle n'existe pas).
func (db *DB) GetState(addr Address, slot crypto.Hash) crypto.Hash {
	if a := db.Accounts.Account(addr); a != nil {
		return a.slot(slot)
	}
	return crypto.Hash{}
}

// Original renvoie la valeur qu'avait la case au début de la transaction.
func (db *DB) Original(addr Address, slot crypto.Hash) crypto.Hash {
	if v, ok := db.original[slotKey{addr, slot}]; ok {
		return v
	}
	return db.GetState(addr, slot) // jamais modifiée
}

// SetState écrit une case de stockage.
func (db *DB) SetState(addr Address, slot, value crypto.Hash) {
	key := slotKey{addr, slot}
	old := db.GetState(addr, slot)
	if _, ok := db.original[key]; !ok {
		db.original[key] = old
	}

	a := db.Accounts.Account(addr)
	if a == nil {
		a = &Account{}
		db.Accounts.set(addr, a)
		db.journal = append(db.journal, func() { db.Accounts.remove(addr) })
	}
	if a.Storage == nil {
		a.Storage = map[crypto.Hash]crypto.Hash{}
	}
	a.Storage[slot] = value
	db.journal = append(db.journal, func() { a.Storage[slot] = old })
}

// AccessSlot marque une case comme accédée et dit si c'était la première fois.
func (db *DB) AccessSlot(addr Address, slot crypto.Hash) (cold bool) {
	key := slotKey{addr, slot}
	if db.warm[key] {
		return false
	}
	db.warm[key] = true
	db.journal = append(db.journal, func() { delete(db.warm, key) })
	return true
}

// AddRefund ajoute (ou retire) du gas à rembourser.
func (db *DB) AddRefund(delta int64) {
	old := db.Refund
	db.Refund += delta
	db.journal = append(db.journal, func() { db.Refund = old })
}
