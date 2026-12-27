package evm

import (
	"errors"
	"math"
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
	"elgo/state"

	"github.com/holiman/uint256"
)

const (
	CREATE  = 0xf0
	CREATE2 = 0xf5
)

const (
	CreateGas       = 32000
	InitCodeWordGas = 2         // EIP-3860
	MaxInitCodeSize = 2 * 24576 // EIP-3860
	maxCodeSize     = 24576     // EIP-170
	codeByteGas     = 200
)

var ErrCreate = errors.New("evm: déploiement impossible")

// CreateAddress est l'adresse donnée par CREATE et par une transaction.
func CreateAddress(sender state.Address, nonce uint64) (a state.Address) {
	h := crypto.Keccak256(rlp.EncodeList(rlp.EncodeBytes(sender[:]), rlp.EncodeUint(nonce)))
	copy(a[:], h[12:])
	return a
}

// Create2Address ne dépend pas du nonce : on peut la prévoir à l'avance.
func Create2Address(sender state.Address, salt crypto.Hash, initCode []byte) (a state.Address) {
	codeHash := crypto.Keccak256(initCode)
	h := crypto.Keccak256([]byte{0xff}, sender[:], salt[:], codeHash[:])
	copy(a[:], h[12:])
	return a
}

// Deploy exécute le code d'initialisation et installe ce qu'il renvoie.
// L'appelant doit avoir pris un snapshot pour annuler en cas d'erreur.
func (f *Frame) Deploy() error {
	if err := f.Run(); err != nil {
		return err
	}
	code := f.Output
	cost := codeByteGas * uint64(len(code))
	// Un code commençant par 0xEF est interdit (EIP-3541).
	if len(code) > maxCodeSize || (len(code) > 0 && code[0] == 0xef) || f.Gas < cost {
		f.Gas = 0
		return ErrCreate
	}
	f.Gas -= cost
	f.State.SetCode(f.Address, code)
	return nil
}

// create traite CREATE et CREATE2.
func (f *Frame) create(op byte) error {
	if f.static {
		return ErrWriteProtection
	}
	a, err := f.popN(3) // montant, position, taille
	if err != nil {
		return err
	}
	value := a[0]
	var salt uint256.Int
	if op == CREATE2 {
		if salt, err = f.Stack.pop(); err != nil {
			return err
		}
	}
	mem, err := f.expand(a[1], a[2])
	if err != nil {
		return err
	}
	if len(mem) > MaxInitCodeSize {
		return ErrOutOfGas
	}
	words := uint64((len(mem) + 31) / 32)
	cost := CreateGas + InitCodeWordGas*words
	if op == CREATE2 {
		cost += 6 * words // pour hasher le code
	}
	if err := f.useGas(cost); err != nil {
		return err
	}
	initCode := append([]byte(nil), mem...)
	f.ReturnData = nil

	nonce := f.State.Nonce(f.Address)
	amount := value.ToBig()
	if f.depth >= maxDepth || nonce == math.MaxUint64 || f.State.Balance(f.Address).Cmp(amount) < 0 {
		return f.Stack.push(uint256.Int{})
	}

	addr := CreateAddress(f.Address, nonce)
	if op == CREATE2 {
		addr = Create2Address(f.Address, salt.Bytes32(), initCode)
	}
	// Ces deux effets restent même si le déploiement échoue.
	f.State.SetNonce(f.Address, nonce+1)
	f.State.AccessAddress(addr)

	gas := f.Gas - f.Gas/64
	f.Gas -= gas
	if f.State.Occupied(addr) {
		return f.Stack.push(uint256.Int{}) // le gas confié est perdu
	}

	snapshot := f.State.Snapshot()
	f.State.MarkCreated(addr)
	f.State.SetNonce(addr, 1)
	f.State.AddBalance(f.Address, new(big.Int).Neg(amount))
	f.State.AddBalance(addr, amount)

	child := Frame{
		Block: f.Block,
		Code:  initCode, Gas: gas,
		State: f.State, Address: addr, Caller: f.Address, Value: value,
		Origin: f.Origin, GasPrice: f.GasPrice, depth: f.depth + 1,
	}
	childErr := child.Deploy()
	if errors.Is(childErr, ErrUnsupported) {
		return childErr
	}
	f.Gas += child.Gas

	var result uint256.Int
	if childErr != nil {
		f.State.Revert(snapshot)
		if errors.Is(childErr, ErrReverted) {
			f.ReturnData = child.Output
		}
	} else {
		result.SetBytes(addr[:])
	}
	return f.Stack.push(result)
}
