package core

import (
	"math"
	"math/big"

	"elgo/evm"
	"elgo/state"
	"elgo/tx"
)

const (
	blobGasPerBlob = 1 << 17 // 131072
	maxBlobsPerTx  = 6       // EIP-7594 (Osaka)
	authGas        = 25000   // par autorisation, payé d'avance
	authRefund     = 12500   // rendu si le compte existait déjà
)

// checkType applique les règles propres aux types 3 et 4.
func checkType(t *tx.Transaction, env Env) error {
	switch t.Type {
	case 3:
		if t.To == nil || len(t.BlobHashes) == 0 || len(t.BlobHashes) > maxBlobsPerTx {
			return invalid("transaction à blobs mal formée")
		}
		for _, h := range t.BlobHashes {
			if h[0] != 0x01 {
				return invalid("version de blob inconnue")
			}
		}
		if t.MaxBlobFee.Cmp(blobBaseFee(env.ExcessBlobGas)) < 0 {
			return invalid("prix du blob trop bas")
		}
	case 4:
		if t.To == nil || len(t.Authorizations) == 0 {
			return invalid("transaction de délégation mal formée")
		}
	}
	return nil
}

// applyAuthorizations installe les délégations. Une autorisation invalide
// est ignorée, sans invalider la transaction.
func applyAuthorizations(db *state.DB, t *tx.Transaction, chainID *big.Int) {
	for _, auth := range t.Authorizations {
		if auth.ChainID.Sign() != 0 && auth.ChainID.Cmp(chainID) != 0 {
			continue
		}
		if auth.Nonce == math.MaxUint64 {
			continue
		}
		signer, err := auth.Authority()
		if err != nil {
			continue
		}
		authority := state.Address(signer)
		db.AccessAddress(authority)

		code := db.Code(authority)
		if (len(code) != 0 && !evm.IsDelegation(code)) || db.Nonce(authority) != auth.Nonce {
			continue
		}
		if a := db.Accounts[authority]; a != nil && !a.Empty() {
			db.AddRefund(authRefund)
		}
		var indicator []byte // adresse nulle : on retire la délégation
		if auth.Address != ([20]byte{}) {
			indicator = append([]byte{0xef, 0x01, 0x00}, auth.Address[:]...)
		}
		db.SetCode(authority, indicator)
		db.SetNonce(authority, auth.Nonce+1)
	}
}
