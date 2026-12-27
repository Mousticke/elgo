package core

import (
	"elgo/evm"
	"elgo/tx"
)

// creationGas est le supplément payé par une transaction de déploiement.
func creationGas(t *tx.Transaction) uint64 {
	if t.To != nil {
		return 0
	}
	words := uint64((len(t.Data) + 31) / 32)
	return evm.CreateGas + evm.InitCodeWordGas*words
}
