package evm

import (
	"elgo/crypto"
	"elgo/state"

	"github.com/holiman/uint256"
)

// Block contient ce qu'un contrat peut savoir du bloc en cours.
type Block struct {
	Coinbase    state.Address
	Number      uint64
	Timestamp   uint64
	GasLimit    uint64
	Random      crypto.Hash // PREVRANDAO
	ChainID     uint256.Int
	BaseFee     uint256.Int
	BlobBaseFee uint256.Int
	Hash        func(number uint64) crypto.Hash // blocs précédents
	BlobHashes  []crypto.Hash                   // de la transaction en cours
}

const (
	BLOCKHASH   = 0x40
	COINBASE    = 0x41
	TIMESTAMP   = 0x42
	NUMBER      = 0x43
	PREVRANDAO  = 0x44
	GASLIMIT    = 0x45
	CHAINID     = 0x46
	SELFBALANCE = 0x47
	BASEFEE     = 0x48
	BLOBHASH    = 0x49
	BLOBBASEFEE = 0x4a
)

func (f *Frame) block() Block {
	if f.Block == nil {
		return Block{}
	}
	return *f.Block
}

func (f *Frame) blockInfo(op byte) error {
	b := f.block()
	switch op {
	case COINBASE:
		return f.pushWord(b.Coinbase[:])
	case TIMESTAMP:
		return f.pushValue(func() uint64 { return b.Timestamp })
	case NUMBER:
		return f.pushValue(func() uint64 { return b.Number })
	case PREVRANDAO:
		return f.pushWord(b.Random[:])
	case GASLIMIT:
		return f.pushValue(func() uint64 { return b.GasLimit })
	case CHAINID:
		return f.pushWord(b.ChainID.Bytes())
	case BASEFEE:
		return f.pushWord(b.BaseFee.Bytes())
	}
	return f.pushWord(b.BlobBaseFee.Bytes())
}

// blockhash ne connaît que les 256 blocs précédents.
func (f *Frame) blockhash() error {
	if err := f.useGas(20); err != nil {
		return err
	}
	n, err := f.Stack.pop()
	if err != nil {
		return err
	}
	b := f.block()
	var h crypto.Hash
	if b.Hash != nil && n.IsUint64() && n.Uint64() < b.Number && b.Number-n.Uint64() <= 256 {
		h = b.Hash(n.Uint64())
	}
	n.SetBytes(h[:])
	return f.Stack.push(n)
}

// blobhash lit le hash du blob numéro i de la transaction.
func (f *Frame) blobhash() error {
	if err := f.useGas(3); err != nil {
		return err
	}
	i, err := f.Stack.pop()
	if err != nil {
		return err
	}
	var v uint256.Int
	if hashes := f.block().BlobHashes; i.IsUint64() && i.Uint64() < uint64(len(hashes)) {
		v.SetBytes(hashes[i.Uint64()][:])
	}
	return f.Stack.push(v)
}
