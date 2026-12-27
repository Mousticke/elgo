package evm

import (
	"errors"
	"fmt"

	"elgo/state"

	"github.com/holiman/uint256"
)

const (
	EXTCODESIZE    = 0x3b
	RETURNDATASIZE = 0x3d
	RETURNDATACOPY = 0x3e
	MCOPY          = 0x5e
	CALL           = 0xf1
	DELEGATECALL   = 0xf4
	STATICCALL     = 0xfa
)

const (
	coldAccount = 2600
	valueCost   = 9000
	newAccount  = 25000
	callStipend = 2300
	maxDepth    = 1024
)

var (
	ErrUnsupported     = errors.New("evm: pas encore géré")
	ErrWriteProtection = errors.New("evm: écriture interdite dans un STATICCALL")
	ErrReturnData      = errors.New("evm: lecture hors des données de retour")
)

// IsPrecompile reconnaît les adresses 0x01 à 0x11 et 0x100.
func IsPrecompile(a state.Address) bool {
	for _, b := range a[:18] {
		if b != 0 {
			return false
		}
	}
	n := int(a[18])<<8 | int(a[19])
	return (n >= 1 && n <= 0x11) || n == 0x100
}

// accessCost fait la différence entre une adresse "froide" et "chaude".
func (f *Frame) accessCost(addr state.Address) uint64 {
	if f.State.AccessAddress(addr) {
		return coldAccount
	}
	return warmRead
}

// popN dépile n mots, le sommet en premier.
func (f *Frame) popN(n int) ([]uint256.Int, error) {
	out := make([]uint256.Int, n)
	for i := range out {
		v, err := f.Stack.pop()
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// call traite CALL, DELEGATECALL et STATICCALL.
func (f *Frame) call(op byte) error {
	head, err := f.popN(2) // gas demandé, adresse
	if err != nil {
		return err
	}
	requested, target := head[0], state.Address(head[1].Bytes20())

	var value uint256.Int // seul CALL a un montant
	if op == CALL || op == CALLCODE {
		if value, err = f.Stack.pop(); err != nil {
			return err
		}
	}
	mem, err := f.popN(4) // position et taille de l'entrée, puis de la sortie
	if err != nil {
		return err
	}
	if f.static && op == CALL && !value.IsZero() {
		return ErrWriteProtection
	}

	in, err := f.expand(mem[0], mem[1])
	if err != nil {
		return err
	}
	input := append([]byte(nil), in...) // la mémoire peut encore grandir
	ret, err := f.expand(mem[2], mem[3])
	if err != nil {
		return err
	}

	cost := f.accessCost(target)
	if !value.IsZero() {
		cost += valueCost
		if a := f.State.Accounts[target]; op == CALL && (a == nil || a.Empty()) {
			cost += newAccount
		}
	}
	if err := f.useGas(cost); err != nil {
		return err
	}

	// EIP-150 : on garde toujours au moins 1/64 du gas.
	gas := f.Gas - f.Gas/64
	if requested.IsUint64() && requested.Uint64() < gas {
		gas = requested.Uint64()
	}
	f.Gas -= gas
	if !value.IsZero() {
		gas += callStipend
	}
	f.ReturnData = nil

	amount := value.ToBig()
	if f.depth >= maxDepth || f.State.Balance(f.Address).Cmp(amount) < 0 {
		f.Gas += gas // l'appel n'a pas lieu
		return f.Stack.push(uint256.Int{})
	}

	if IsDelegation(f.State.Code(target)) {
		return fmt.Errorf("%w : délégation EIP-7702", ErrUnsupported)
	}
	child := Frame{
		Block: f.Block,
		Code:  f.State.Code(target), Gas: gas, Input: input,
		State: f.State, Address: target, Caller: f.Address, Value: value,
		Origin: f.Origin, GasPrice: f.GasPrice,
		depth: f.depth + 1, static: f.static || op == STATICCALL,
	}
	if op == DELEGATECALL {
		// Le code de la cible, mais MON stockage, mon appelant et ma valeur.
		child.Address, child.Caller, child.Value = f.Address, f.Caller, f.Value
	}

	if op == CALLCODE {
		child.Address = f.Address // le code de la cible, sur mon compte
	}

	snapshot := f.State.Snapshot()
	if op == CALL {
		f.State.AddBalance(f.Address, f.State.Balance(f.Address).Neg(amount))
		// Le solde a été débité ci-dessus, on crédite la cible.
		f.State.AddBalance(target, amount)
	}
	var childErr error
	if IsPrecompile(target) {
		child.Output, child.Gas, childErr = RunPrecompile(target, input, gas)
	} else {
		childErr = child.Run()
	}
	if errors.Is(childErr, ErrUnsupported) {
		return childErr // on ne continue pas avec un résultat faux
	}
	if childErr != nil {
		f.State.Revert(snapshot)
	}

	f.Gas += child.Gas
	f.ReturnData = child.Output
	copy(ret, child.Output)

	var success uint256.Int
	if childErr == nil {
		success.SetOne()
	}
	return f.Stack.push(success)
}

func (f *Frame) returndatacopy() error {
	if err := f.useGas(3); err != nil {
		return err
	}
	a, err := f.popN(3) // destination, source, taille
	if err != nil {
		return err
	}
	n := uint64(len(f.ReturnData))
	if !a[1].IsUint64() || !a[2].IsUint64() || a[1].Uint64() > n || a[2].Uint64() > n-a[1].Uint64() {
		return ErrReturnData
	}
	dst, err := f.expand(a[0], a[2])
	if err != nil {
		return err
	}
	if err := f.useGas(3 * uint64((len(dst)+31)/32)); err != nil {
		return err
	}
	copy(dst, f.ReturnData[a[1].Uint64():])
	return nil
}

func (f *Frame) mcopy() error {
	if err := f.useGas(3); err != nil {
		return err
	}
	a, err := f.popN(3) // destination, source, taille
	if err != nil {
		return err
	}
	if _, err := f.expand(a[1], a[2]); err != nil {
		return err
	}
	dst, err := f.expand(a[0], a[2])
	if err != nil || len(dst) == 0 {
		return err
	}
	if err := f.useGas(3 * uint64((len(dst)+31)/32)); err != nil {
		return err
	}
	start := a[1].Uint64()
	copy(dst, f.Memory[start:start+uint64(len(dst))])
	return nil
}

func (f *Frame) extcodesize() error {
	word, err := f.Stack.pop()
	if err != nil {
		return err
	}
	addr := state.Address(word.Bytes20())
	if err := f.useGas(f.accessCost(addr)); err != nil {
		return err
	}
	return f.Stack.push(*uint256.NewInt(uint64(len(f.State.Code(addr)))))
}
