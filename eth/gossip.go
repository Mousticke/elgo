package eth

import (
	"elgo/crypto"
	"elgo/rlp"
	"elgo/rlpx"
)

const (
	transactionsMsg = 0x12
	newHashesMsg    = 0x18
	pooledMsg       = 0x1a
	txBatch         = 100 // transactions ou hashs par message
)

// encodeTxs met des transactions au format des messages (comme dans un bloc).
func encodeTxs(txs [][]byte) []byte {
	items := make([][]byte, len(txs))
	for i, raw := range txs {
		items[i] = encodeTx(raw)
	}
	return rlp.EncodeList(items...)
}

func encodeTx(raw []byte) []byte {
	if raw[0] >= 0xc0 { // l'ancien format est déjà une liste
		return raw
	}
	return rlp.EncodeBytes(raw)
}

func addTxs(chain Provider, items []rlp.Item) {
	for _, it := range items {
		raw := it.Data
		if it.IsList {
			raw = it.Encode()
		}
		if len(raw) > 0 {
			chain.AddTx(raw) // refusée : on l'ignore
		}
	}
}

// gossip traite les messages sur les transactions, des deux côtés.
func gossip(conn *rlpx.Conn, chain Provider, code uint64, payload []byte) error {
	item, _, err := rlp.DecodeFirst(payload)
	if err != nil || !item.IsList {
		return errBadMessage
	}
	switch code {
	case transactionsMsg: // des transactions entières
		addTxs(chain, item.Items)
	case pooledMsg: // réponse à notre demande : [numéro, transactions]
		if len(item.Items) == 2 {
			addTxs(chain, item.Items[1].Items)
		}
	case newHashesMsg: // annonce [types, tailles, hashs] : on demande les inconnues
		if len(item.Items) != 3 {
			return errBadMessage
		}
		var wanted [][]byte
		for _, h := range item.Items[2].Items {
			if len(h.Data) != 32 || len(wanted) == txBatch {
				break
			}
			if _, known := chain.Tx(crypto.Hash(h.Data)); !known {
				wanted = append(wanted, rlp.EncodeBytes(h.Data))
			}
		}
		if len(wanted) > 0 {
			return conn.Write(getPooledMsg, rlp.EncodeList(rlp.EncodeUint(1), rlp.EncodeList(wanted...)))
		}
	}
	return nil
}

// join abonne la connexion aux nouvelles transactions.
func join(conn *rlpx.Conn, chain Provider) (leave func()) {
	return chain.Join(func(txs [][]byte) {
		for len(txs) > 0 {
			n := min(len(txs), txBatch)
			if conn.Write(transactionsMsg, encodeTxs(txs[:n])) != nil {
				return // la lecture constatera la panne
			}
			txs = txs[n:]
		}
	})
}
