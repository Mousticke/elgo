package evm

import (
	"elgo/crypto"
	"elgo/state"

	"github.com/holiman/uint256"
)

const (
	CLZ          = 0x1e
	BALANCE      = 0x31
	EXTCODECOPY  = 0x3c
	EXTCODEHASH  = 0x3f
	TLOAD        = 0x5c
	TSTORE       = 0x5d
	CALLCODE     = 0xf2
	INVALID      = 0xfe
	SELFDESTRUCT = 0xff
)

// clz compte les bits à zéro en tête (EIP-7939, Osaka).
func (f *Frame) clz() error {
	if err := f.useGas(5); err != nil {
		return err
	}
	v, err := f.Stack.pop()
	if err != nil {
		return err
	}
	v.SetUint64(uint64(256 - v.BitLen()))
	return f.Stack.push(v)
}

// popAddress dépile une adresse et paie son accès.
func (f *Frame) popAddress() (state.Address, error) {
	word, err := f.Stack.pop()
	if err != nil {
		return state.Address{}, err
	}
	addr := state.Address(word.Bytes20())
	return addr, f.useGas(f.accessCost(addr))
}

func (f *Frame) balance() error {
	addr, err := f.popAddress()
	if err != nil {
		return err
	}
	var v uint256.Int
	v.SetFromBig(f.State.Balance(addr))
	return f.Stack.push(v)
}

func (f *Frame) selfbalance() error {
	if err := f.useGas(5); err != nil {
		return err
	}
	var v uint256.Int
	v.SetFromBig(f.State.Balance(f.Address))
	return f.Stack.push(v)
}

func (f *Frame) extcodehash() error {
	addr, err := f.popAddress()
	if err != nil {
		return err
	}
	var v uint256.Int
	if a := f.State.Accounts[addr]; a != nil && !a.Empty() {
		h := crypto.Keccak256(a.Code)
		v.SetBytes(h[:])
	}
	return f.Stack.push(v)
}

func (f *Frame) extcodecopy() error {
	addr, err := f.popAddress()
	if err != nil {
		return err
	}
	// Même travail que CODECOPY, avec le code d'un autre compte.
	// copyToMemory paie les 3 gas de base, déjà inclus dans le coût d'accès.
	f.Gas += 3
	return f.copyToMemory(f.State.Code(addr))
}

func (f *Frame) tload() error {
	if err := f.useGas(warmRead); err != nil {
		return err
	}
	key, err := f.Stack.pop()
	if err != nil {
		return err
	}
	v := f.State.Transient(f.Address, key.Bytes32())
	key.SetBytes(v[:])
	return f.Stack.push(key)
}

func (f *Frame) tstore() error {
	if f.static {
		return ErrWriteProtection
	}
	if err := f.useGas(warmRead); err != nil {
		return err
	}
	a, err := f.popN(2) // case, valeur
	if err != nil {
		return err
	}
	f.State.SetTransient(f.Address, a[0].Bytes32(), a[1].Bytes32())
	return nil
}

// selfdestruct envoie le solde. Depuis Cancun (EIP-6780), le compte
// n'est supprimé que s'il a été créé pendant la même transaction.
func (f *Frame) selfdestruct() error {
	if f.static {
		return ErrWriteProtection
	}
	word, err := f.Stack.pop()
	if err != nil {
		return err
	}
	to := state.Address(word.Bytes20())

	cost := uint64(5000)
	if f.State.AccessAddress(to) {
		cost += coldAccount
	}
	balance := f.State.Balance(f.Address)
	if a := f.State.Accounts[to]; balance.Sign() > 0 && (a == nil || a.Empty()) {
		cost += newAccount
	}
	if err := f.useGas(cost); err != nil {
		return err
	}

	f.State.AddBalance(to, balance)
	if f.State.WasCreated(f.Address) {
		// Le solde est détruit, même si le bénéficiaire est soi-même.
		current := f.State.Balance(f.Address)
		f.State.AddBalance(f.Address, current.Neg(current))
		f.State.Destroy(f.Address)
	} else {
		f.State.AddBalance(f.Address, balance.Neg(balance))
	}
	f.halted = true
	return nil
}

// resolveCode renvoie le code à exécuter à une adresse, en suivant une
// délégation, et le gas d'accès supplémentaire que cela coûte.
func (f *Frame) resolveCode(addr state.Address) (code []byte, cost uint64) {
	code = f.State.Code(addr)
	if !IsDelegation(code) {
		return code, 0
	}
	delegate := state.Address(code[3:])
	cost = f.accessCost(delegate)
	if IsPrecompile(delegate) {
		return nil, cost
	}
	return f.State.Code(delegate), cost
}

// IsDelegation reconnaît le code 0xef0100 + adresse (EIP-7702).
func IsDelegation(code []byte) bool {
	return len(code) == 23 && code[0] == 0xef && code[1] == 0x01 && code[2] == 0x00
}
