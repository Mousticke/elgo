package core

import (
	"math/big"

	"elgo/evm"
)

// Fraction de mise à jour du prix des blobs (Prague et Osaka).
const blobUpdateFraction = 5007716

func blockContext(env Env) *evm.Block {
	b := &evm.Block{
		Coinbase: env.Coinbase, Number: env.Number, Timestamp: env.Timestamp,
		GasLimit: env.GasAvailable, Random: env.Random, Hash: env.BlockHash,
	}
	b.ChainID.SetFromBig(env.ChainID)
	b.BaseFee.SetFromBig(env.BaseFee)
	b.BlobBaseFee.SetFromBig(blobBaseFee(env.ExcessBlobGas))
	return b
}

// blobBaseFee approxime exp(excess / fraction) en entiers (EIP-4844).
func blobBaseFee(excess uint64) *big.Int {
	num := new(big.Int).SetUint64(excess)
	den := big.NewInt(blobUpdateFraction)
	sum := new(big.Int)
	term := new(big.Int).Set(den)
	for i := int64(1); term.Sign() > 0; i++ {
		sum.Add(sum, term)
		term.Mul(term, num)
		term.Quo(term, new(big.Int).Mul(den, big.NewInt(i)))
	}
	return sum.Quo(sum, den)
}
