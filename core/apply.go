// Package core contient la transition d'état.
package core

import (
	"errors"
	"fmt"
	"math"
	"math/big"

	"elgo/crypto"
	"elgo/evm"
	"elgo/state"
	"elgo/tx"
)

// Env décrit le bloc dans lequel la transaction s'exécute.
type Env struct {
	ChainID      *big.Int
	BaseFee      *big.Int
	Coinbase     state.Address
	GasAvailable uint64 // gas restant dans le bloc
	GasLimit     uint64 // limite du bloc (opcode GASLIMIT)

	Number        uint64
	Timestamp     uint64
	Random        crypto.Hash
	ExcessBlobGas uint64
	BlockHash     func(uint64) crypto.Hash
}

// Result est ce qui s'est passé pour une transaction VALIDE.
type Result struct {
	Success bool
	GasUsed uint64
	Logs    []state.Log
	Output  []byte // valeur de retour, ou motif du REVERT
}

var (
	ErrInvalidTx   = errors.New("core: transaction invalide")
	ErrUnsupported = errors.New("core: pas encore géré")
)

func invalid(reason string) error { return fmt.Errorf("%w : %s", ErrInvalidTx, reason) }

// Apply vérifie puis exécute une transaction.
// En cas d'erreur, l'état n'est pas modifié.
func Apply(s state.Backend, t *tx.Transaction, env Env) (*Result, error) {
	// 1. Vérifications : rien n'est modifié ici.
	from, err := t.Sender()
	if err != nil {
		return nil, err
	}
	sender := state.Address(from)

	creation := t.To == nil
	var to state.Address
	if creation {
		to = evm.CreateAddress(sender, t.Nonce)
		if len(t.Data) > evm.MaxInitCodeSize {
			return nil, invalid("code d'initialisation trop long")
		}
	} else {
		to = state.Address(*t.To)
	}
	if t.ChainID != nil && t.ChainID.Cmp(env.ChainID) != 0 {
		return nil, invalid("mauvais chainId")
	}

	var nonce uint64
	if a := s.Account(sender); a != nil {
		if len(a.Code) != 0 && !evm.IsDelegation(a.Code) {
			return nil, invalid("l'expéditeur a du code")
		}
		nonce = a.Nonce
	}
	if t.Nonce != nonce || nonce == math.MaxUint64 {
		return nil, invalid("mauvais nonce")
	}
	if t.MaxFee.Cmp(env.BaseFee) < 0 || t.MaxFee.Cmp(t.MaxPriorityFee) < 0 {
		return nil, invalid("frais incohérents")
	}

	if err := checkType(t, env); err != nil {
		return nil, err
	}

	intrinsic, floor := intrinsicGas(t)
	if t.Gas < max(intrinsic, floor) || t.Gas > maxTxGas || t.Gas > env.GasAvailable {
		return nil, invalid("limite de gas incorrecte")
	}

	db := state.NewDB(s)
	gasLimit := new(big.Int).SetUint64(t.Gas)
	// Le solde doit couvrir le pire cas : gas * maxFee + valeur.
	worst := new(big.Int).Mul(gasLimit, t.MaxFee)
	worst.Add(worst, t.Value)
	blobGas := big.NewInt(int64(len(t.BlobHashes)) * blobGasPerBlob)
	if t.Type == 3 {
		worst.Add(worst, new(big.Int).Mul(blobGas, t.MaxBlobFee))
	}
	if db.Balance(sender).Cmp(worst) < 0 {
		return nil, invalid("solde insuffisant")
	}

	// 2. Prix réel et achat du gas.
	price := new(big.Int).Add(env.BaseFee, t.MaxPriorityFee)
	if price.Cmp(t.MaxFee) > 0 {
		price.Set(t.MaxFee)
	}
	db.AddBalance(sender, new(big.Int).Neg(new(big.Int).Mul(gasLimit, price)))
	db.SetNonce(sender, nonce+1)
	// Le gas des blobs est détruit, jamais remboursé.
	blobFee := new(big.Int).Mul(blobGas, blobBaseFee(env.ExcessBlobGas))
	db.AddBalance(sender, blobFee.Neg(blobFee))

	// Sont "chauds" dès le départ : les participants et l'access list.
	db.AccessAddress(sender)
	db.AccessAddress(to)
	db.AccessAddress(env.Coinbase)
	for n := range 0x101 { // les précompilés aussi
		var p state.Address
		p[18], p[19] = byte(n>>8), byte(n)
		if evm.IsPrecompile(p) {
			db.AccessAddress(p)
		}
	}
	for _, entry := range t.AccessList.Items {
		addr := state.Address(entry.Items[0].Data)
		db.AccessAddress(addr)
		for _, slot := range entry.Items[1].Items {
			db.AccessSlot(addr, crypto.Hash(slot.Data))
		}
	}

	// Les délégations restent même si l'exécution échoue.
	applyAuthorizations(db, t, env.ChainID)

	// 3. Transfert et exécution, annulables ensemble.
	snapshot := db.Snapshot()
	block := blockContext(env)
	block.BlobHashes = t.BlobHashes
	frame := evm.Frame{
		Gas: t.Gas - intrinsic, State: db, Address: to,
		Caller: sender, Origin: sender, Block: block,
	}
	// Les deux valeurs tiennent sur 256 bits : tx.Decode l'a vérifié.
	frame.Value.SetFromBig(t.Value)
	frame.GasPrice.SetFromBig(price)

	var runErr error
	if creation && db.Occupied(to) {
		frame.Gas, runErr = 0, evm.ErrCreate
	} else {
		if creation {
			db.MarkCreated(to)
			db.SetNonce(to, 1)
			frame.Code = t.Data
		} else {
			frame.Code, frame.Input = db.Code(to), t.Data
			if evm.IsDelegation(frame.Code) {
				delegate := state.Address(frame.Code[3:])
				db.AccessAddress(delegate)
				frame.Code = db.Code(delegate)
				if evm.IsPrecompile(delegate) {
					frame.Code = nil
				}
			}
		}
		db.AddBalance(sender, new(big.Int).Neg(t.Value))
		db.AddBalance(to, t.Value)
		switch {
		case creation:
			runErr = frame.Deploy()
		case evm.IsPrecompile(to):
			frame.Output, frame.Gas, runErr = evm.RunPrecompile(to, t.Data, frame.Gas)
		default:
			runErr = frame.Run()
		}
	}
	if errors.Is(runErr, evm.ErrUnsupported) {
		// Peut-être une instruction que nous n'avons pas encore écrite :
		// mieux vaut s'arrêter que produire une racine fausse.
		db.Revert(0)
		return nil, fmt.Errorf("%w : %v", ErrUnsupported, runErr)
	}
	if runErr != nil {
		db.Revert(snapshot)
	}

	// 4. Remboursement (plafonné à 1/5) et paiement des frais.
	used := t.Gas - frame.Gas
	used -= min(uint64(db.Refund), used/5)
	used = max(used, floor)

	back := new(big.Int).SetUint64(t.Gas - used)
	db.AddBalance(sender, back.Mul(back, price))

	// Le validateur reçoit le pourboire ; le base fee est détruit.
	tip := new(big.Int).Sub(price, env.BaseFee)
	db.AddBalance(env.Coinbase, tip.Mul(tip, new(big.Int).SetUint64(used)))

	db.Finalize() // SELFDESTRUCT
	db.DeleteIfEmpty(to)
	db.DeleteIfEmpty(env.Coinbase)

	return &Result{Success: runErr == nil, GasUsed: used, Logs: db.Logs, Output: frame.Output}, nil
}
