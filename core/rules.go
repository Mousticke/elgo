package core

import (
	"errors"
	"fmt"
	"math/big"

	"elgo/block"
	"elgo/crypto"
	"elgo/rlp"
)

var ErrInvalidBlock = errors.New("core: bloc invalide")

const (
	maxBlockRLP   = 8 << 20            // EIP-7934
	blobTarget    = 6 * blobGasPerBlob // paramètres d'Osaka
	blobMax       = 9 * blobGasPerBlob
	blobBaseCost  = 1 << 13 // EIP-7918
	minGasLimit   = 5000
	maxExtraBytes = 32
)

func badBlock(format string, args ...any) error {
	return fmt.Errorf("%w : "+format, append([]any{ErrInvalidBlock}, args...)...)
}

// nextBaseFee applique EIP-1559 : la cible est la moitié de la limite.
func nextBaseFee(parent *block.Header) *big.Int {
	target := parent.GasLimit / 2
	base := new(big.Int).Set(parent.BaseFee)
	if parent.GasUsed == target || target == 0 {
		return base
	}
	diff := int64(parent.GasUsed) - int64(target)
	delta := new(big.Int).Mul(base, big.NewInt(max(diff, -diff)))
	delta.Quo(delta, new(big.Int).SetUint64(target))
	delta.Quo(delta, big.NewInt(8))
	if diff > 0 {
		if delta.Sign() == 0 {
			delta.SetInt64(1)
		}
		return base.Add(base, delta)
	}
	return base.Sub(base, delta)
}

// nextExcessBlobGas mesure la demande de blobs accumulée (EIP-4844, EIP-7918).
func nextExcessBlobGas(parent *block.Header) uint64 {
	sum := parent.ExcessBlobGas + parent.BlobGasUsed
	if sum < blobTarget {
		return 0
	}
	reserve := new(big.Int).Mul(big.NewInt(blobBaseCost), parent.BaseFee)
	price := new(big.Int).Mul(big.NewInt(blobGasPerBlob), blobBaseFee(parent.ExcessBlobGas))
	if reserve.Cmp(price) > 0 {
		return parent.ExcessBlobGas + parent.BlobGasUsed*(blobMax-blobTarget)/blobMax
	}
	return sum - blobTarget
}

// checkHeader vérifie ce qui ne demande pas d'exécuter le bloc.
func checkHeader(b *block.Block, parent *block.Header, size int) error {
	h := b.Header
	diff := max(h.GasLimit, parent.GasLimit) - min(h.GasLimit, parent.GasLimit)
	switch {
	case size > maxBlockRLP:
		return badBlock("bloc trop gros")
	case h.ParentHash != parent.Hash() || h.Number != parent.Number+1:
		return badBlock("parent incorrect")
	case h.Timestamp <= parent.Timestamp:
		return badBlock("timestamp trop ancien")
	case len(h.ExtraData) > maxExtraBytes:
		return badBlock("extraData trop long")
	case diff >= parent.GasLimit/1024 || h.GasLimit < minGasLimit || h.GasLimit > 1<<63-1:
		return badBlock("limite de gas")
	case h.GasUsed > h.GasLimit:
		return badBlock("gas utilisé supérieur à la limite")
	case h.Difficulty.Sign() != 0 || h.Nonce != ([8]byte{}) || h.OmmersHash != crypto.Keccak256(rlp.EncodeList()):
		return badBlock("champs de preuve de travail")
	case h.BaseFee.Cmp(nextBaseFee(parent)) != 0:
		return badBlock("base fee")
	case h.BlobGasUsed > blobMax || h.ExcessBlobGas != nextExcessBlobGas(parent):
		return badBlock("gas des blobs")
	case h.RequestsHash == nil:
		return badBlock("requestsHash absent")
	case h.TransactionsRoot != b.TransactionsRoot():
		return badBlock("racine des transactions")
	case h.WithdrawalsRoot != b.WithdrawalsRoot():
		return badBlock("racine des retraits")
	}
	return nil
}
