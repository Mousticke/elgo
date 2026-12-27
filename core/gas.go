package core

import "elgo/tx"

const (
	txBaseGas   = 21000
	maxTxGas    = 1 << 24 // EIP-7825 (Osaka)
	addressGas  = 2400    // par adresse de l'access list
	slotGas     = 1900    // par case de l'access list
	floorPerTok = 10      // EIP-7623
)

// intrinsicGas renvoie le coût payé avant toute exécution, et le
// minimum facturé quoi qu'il arrive (EIP-7623).
func intrinsicGas(t *tx.Transaction) (intrinsic, floor uint64) {
	var tokens uint64
	for _, b := range t.Data {
		if b == 0 {
			tokens++
		} else {
			tokens += 4
		}
	}
	intrinsic = txBaseGas + 4*tokens + creationGas(t) + authGas*uint64(len(t.Authorizations))
	for _, entry := range t.AccessList.Items {
		intrinsic += addressGas + slotGas*uint64(len(entry.Items[1].Items))
	}
	floor = txBaseGas + floorPerTok*tokens
	return intrinsic, floor
}
