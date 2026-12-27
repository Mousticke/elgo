package engine

import (
	"crypto/sha256"
	"errors"
	"math/big"

	"elgo/block"
	"elgo/crypto"
	"elgo/rlp"
	"elgo/tx"
)

// Payload est un bloc tel que l'envoie le client de consensus.
// Les pointeurs permettent de détecter un champ absent.
type Payload struct {
	ParentHash    *data         `json:"parentHash"`
	FeeRecipient  *data         `json:"feeRecipient"`
	StateRoot     *data         `json:"stateRoot"`
	ReceiptsRoot  *data         `json:"receiptsRoot"`
	LogsBloom     *data         `json:"logsBloom"`
	PrevRandao    *data         `json:"prevRandao"`
	BlockNumber   *quantity     `json:"blockNumber"`
	GasLimit      *quantity     `json:"gasLimit"`
	GasUsed       *quantity     `json:"gasUsed"`
	Timestamp     *quantity     `json:"timestamp"`
	ExtraData     *data         `json:"extraData"`
	BaseFee       *bigQuantity  `json:"baseFeePerGas"`
	BlockHash     *data         `json:"blockHash"`
	Transactions  *[]data       `json:"transactions"`
	Withdrawals   *[]withdrawal `json:"withdrawals"`
	BlobGasUsed   *quantity     `json:"blobGasUsed"`
	ExcessBlobGas *quantity     `json:"excessBlobGas"`
}

type withdrawal struct {
	Index     quantity `json:"index"`
	Validator quantity `json:"validatorIndex"`
	Address   data     `json:"address"`
	Amount    quantity `json:"amount"`
}

var (
	errParams = errors.New("engine: paramètres invalides")
	errBlock  = errors.New("engine: hash de bloc ou de blob incorrect")
)

// requestsHash vérifie l'ordre des demandes puis les résume (EIP-7685).
func requestsHash(requests []data) (crypto.Hash, error) {
	var all []byte
	last := -1
	for _, r := range requests {
		if len(r) < 2 || int(r[0]) <= last {
			return crypto.Hash{}, errParams
		}
		last = int(r[0])
		h := sha256.Sum256(r)
		all = append(all, h[:]...)
	}
	return sha256.Sum256(all), nil
}

func (p *Payload) complete() bool {
	return p.ParentHash != nil && p.FeeRecipient != nil && p.StateRoot != nil &&
		p.ReceiptsRoot != nil && p.LogsBloom != nil && p.PrevRandao != nil &&
		p.BlockNumber != nil && p.GasLimit != nil && p.GasUsed != nil &&
		p.Timestamp != nil && p.ExtraData != nil && p.BaseFee != nil &&
		p.BlockHash != nil && p.Transactions != nil && p.Withdrawals != nil &&
		p.BlobGasUsed != nil && p.ExcessBlobGas != nil &&
		len(*p.ParentHash) == 32 && len(*p.FeeRecipient) == 20 && len(*p.StateRoot) == 32 &&
		len(*p.ReceiptsRoot) == 32 && len(*p.LogsBloom) == 256 && len(*p.PrevRandao) == 32 &&
		len(*p.BlockHash) == 32 && len(*p.ExtraData) <= 32
}

// toBlock reconstruit le bloc complet et vérifie ses hashs.
// Il renvoie aussi la taille du bloc encodé.
func (p *Payload) toBlock(blobHashes []data, beaconRoot, reqHash crypto.Hash) (*block.Block, int, error) {
	var txItems, wItems [][]byte
	var raws [][]byte
	for _, raw := range *p.Transactions {
		if len(raw) == 0 {
			return nil, 0, errBlock
		}
		raws = append(raws, raw)
		if raw[0] >= 0xc0 { // l'ancien format est déjà une liste RLP
			txItems = append(txItems, raw)
		} else {
			txItems = append(txItems, rlp.EncodeBytes(raw))
		}
	}
	for _, w := range *p.Withdrawals {
		if len(w.Address) != 20 {
			return nil, 0, errParams
		}
		wItems = append(wItems, rlp.EncodeList(rlp.EncodeUint(uint64(w.Index)),
			rlp.EncodeUint(uint64(w.Validator)), rlp.EncodeBytes(w.Address),
			rlp.EncodeUint(uint64(w.Amount))))
	}

	h := &block.Header{
		ParentHash: crypto.Hash(*p.ParentHash), OmmersHash: crypto.Keccak256(rlp.EncodeList()),
		Coinbase: [20]byte(*p.FeeRecipient), StateRoot: crypto.Hash(*p.StateRoot),
		TransactionsRoot: block.ListRoot(raws), ReceiptsRoot: crypto.Hash(*p.ReceiptsRoot),
		LogsBloom: [256]byte(*p.LogsBloom), Difficulty: new(big.Int),
		Number: uint64(*p.BlockNumber), GasLimit: uint64(*p.GasLimit), GasUsed: uint64(*p.GasUsed),
		Timestamp: uint64(*p.Timestamp), ExtraData: *p.ExtraData, MixHash: crypto.Hash(*p.PrevRandao),
		BaseFee: &p.BaseFee.n, WithdrawalsRoot: block.ListRoot(wItems),
		BlobGasUsed: uint64(*p.BlobGasUsed), ExcessBlobGas: uint64(*p.ExcessBlobGas),
		ParentBeaconRoot: beaconRoot, RequestsHash: &reqHash,
	}
	if h.Hash() != crypto.Hash(*p.BlockHash) {
		return nil, 0, errBlock
	}

	// Les hashs de blobs annoncés doivent être ceux des transactions.
	i := 0
	for _, raw := range raws {
		t, err := tx.Decode(raw)
		if err != nil {
			return nil, 0, errBlock
		}
		for _, hash := range t.BlobHashes {
			if i >= len(blobHashes) || len(blobHashes[i]) != 32 || crypto.Hash(blobHashes[i]) != hash {
				return nil, 0, errBlock
			}
			i++
		}
	}
	if i != len(blobHashes) {
		return nil, 0, errBlock
	}

	encoded := rlp.EncodeList(h.Encode(), rlp.EncodeList(txItems...), rlp.EncodeList(), rlp.EncodeList(wItems...))
	b, err := block.Decode(encoded)
	if err != nil {
		return nil, 0, errBlock
	}
	return b, len(encoded), nil
}
