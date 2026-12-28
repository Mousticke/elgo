package core

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"

	"elgo/crypto"
	"elgo/evm"
	"elgo/state"
)

func address(s string) (a state.Address) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 20 {
		panic("adresse système invalide")
	}
	return state.Address(b)
}

var (
	systemCaller    = address("fffffffffffffffffffffffffffffffffffffffe")
	beaconRoots     = address("000f3df6d732807ef1319fb7b8bb8522d0beac02") // EIP-4788
	historyStorage  = address("0000f90827f1c53a10cb7a02335b175320002935") // EIP-2935
	withdrawalQueue = address("00000961ef480eb55e80d19ad83579a64c007002") // EIP-7002
	consolidations  = address("0000bbddc7ce488642fb579f8b00f3a590007251") // EIP-7251
	depositContract = address("00000000219ab540356cbb839cbe05303d7705fa") // EIP-6110
)

var depositTopic = func() (h crypto.Hash) {
	b, _ := hex.DecodeString("649bbc62d0e31342afea4e5cd82d4049e7e1ee912fc0889aa790803be39038c5")
	return crypto.Hash(b)
}()

// systemCall exécute un contrat système : sans signature ni frais.
func systemCall(s state.Backend, to state.Address, input []byte, env Env) ([]byte, error) {
	db := state.NewDB(s)
	frame := evm.Frame{
		Code: db.Code(to), Input: input, Gas: 30_000_000,
		State: db, Address: to, Caller: systemCaller, Origin: systemCaller,
		Block: blockContext(env),
	}
	if err := frame.Run(); err != nil {
		return nil, err
	}
	db.Finalize()
	return frame.Output, nil
}

// depositData extrait une demande de dépôt d'un log (format ABI fixe).
func depositData(data []byte) ([]byte, error) {
	if len(data) != 576 {
		return nil, badBlock("log de dépôt")
	}
	word := func(at int) uint64 {
		v := new(big.Int).SetBytes(data[at : at+32])
		if !v.IsUint64() {
			return 0
		}
		return v.Uint64()
	}
	offsets := []int{160, 256, 320, 384, 512}
	sizes := []uint64{48, 32, 8, 96, 8}
	var out []byte
	for i, off := range offsets {
		if word(32*i) != uint64(off) || word(off) != sizes[i] {
			return nil, badBlock("log de dépôt")
		}
		out = append(out, data[off+32:off+32+int(sizes[i])]...)
	}
	return out, nil
}

// requestsHash résume les demandes adressées à la couche de consensus (EIP-7685).
func requestsHash(requests [3][]byte) crypto.Hash {
	var all []byte
	for kind, data := range requests {
		if len(data) > 0 {
			h := sha256.Sum256(append([]byte{byte(kind)}, data...))
			all = append(all, h[:]...)
		}
	}
	return sha256.Sum256(all)
}

// weiFromGwei convertit le montant d'un retrait.
func weiFromGwei(gwei uint64) *big.Int {
	v := new(big.Int).SetUint64(gwei)
	return v.Mul(v, big.NewInt(1_000_000_000))
}
