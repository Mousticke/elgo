package evm

import (
	"elgo/crypto"
)

const (
	SLOAD  = 0x54
	SSTORE = 0x55
	REVERT = 0xfd
)

// Coûts depuis Berlin et London, valables jusqu'à Osaka.
const (
	warmRead    = 100
	coldSload   = 2100
	slotCreate  = 20000 // 0 -> non nul
	slotUpdate  = 2900  // non nul -> autre valeur
	clearRefund = 4800  // remboursement quand on libère une case
	sstoreGuard = 2300
)

func (f *Frame) sload() error {
	word, err := f.Stack.pop()
	if err != nil {
		return err
	}
	slot := crypto.Hash(word.Bytes32())

	cost := uint64(warmRead)
	if f.State.AccessSlot(f.Address, slot) {
		cost = coldSload
	}
	if err := f.useGas(cost); err != nil {
		return err
	}
	value := f.State.GetState(f.Address, slot)
	word.SetBytes(value[:])
	return f.Stack.push(word)
}

func (f *Frame) sstore() error {
	if f.static {
		return ErrWriteProtection
	}
	// EIP-2200 : interdit s'il reste 2300 gas ou moins.
	if f.Gas <= sstoreGuard {
		return ErrOutOfGas
	}
	key, err := f.Stack.pop()
	if err != nil {
		return err
	}
	val, err := f.Stack.pop()
	if err != nil {
		return err
	}
	slot := crypto.Hash(key.Bytes32())
	value := crypto.Hash(val.Bytes32())

	var cost uint64
	if f.State.AccessSlot(f.Address, slot) {
		cost = coldSload
	}
	current := f.State.GetState(f.Address, slot)
	original := f.State.Original(f.Address, slot)

	switch {
	case value == current || original != current: // rien à changer, ou déjà payé
		cost += warmRead
	case original == (crypto.Hash{}):
		cost += slotCreate
	default:
		cost += slotUpdate
	}
	if err := f.useGas(cost); err != nil {
		return err
	}
	if value == current {
		return nil
	}
	f.refund(original, current, value)
	f.State.SetState(f.Address, slot, value)
	return nil
}

// refund applique les règles de remboursement (EIP-2200 et EIP-3529).
// Il n'est appelé que si value diffère de current.
func (f *Frame) refund(original, current, value crypto.Hash) {
	var zero crypto.Hash

	if original != zero {
		if current == zero { // on annule une libération
			f.State.AddRefund(-clearRefund)
		}
		if value == zero {
			f.State.AddRefund(clearRefund)
		}
	}
	// Retour à la valeur de départ après une première modification.
	if original != current && value == original {
		if original == zero {
			f.State.AddRefund(slotCreate - warmRead)
		} else {
			f.State.AddRefund(slotUpdate - warmRead)
		}
	}
}
