package state

import "elgo/crypto"

// Log est un événement émis par un contrat.
type Log struct {
	Address Address
	Topics  []crypto.Hash
	Data    []byte
}

// AddLog enregistre un événement ; il disparaît en cas d'annulation.
func (db *DB) AddLog(l Log) {
	n := len(db.Logs)
	db.Logs = append(db.Logs, l)
	db.journal = append(db.journal, func() { db.Logs = db.Logs[:n] })
}
