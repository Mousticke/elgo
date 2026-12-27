package evm

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"

	goethkzg "github.com/crate-crypto/go-eth-kzg"
)

// La préparation de la "trusted setup" est coûteuse : on la fait une fois.
var kzgContext = sync.OnceValues(goethkzg.NewContext4096Secure)

// 4096 éléments par blob, puis le module du corps BLS.
var kzgOutput, _ = hex.DecodeString(
	"0000000000000000000000000000000000000000000000000000000000001000" +
		"73eda753299d7d483339d80809a1d80553bda402fffe5bfeffffffff00000001")

// pointEvaluation vérifie qu'un blob vaut y au point z (précompilé 0x0a).
// Entrée : hash versionné, z, y, engagement, preuve.
func pointEvaluation(in []byte) ([]byte, error) {
	if len(in) != 192 {
		return nil, ErrPrecompileInput
	}
	commitment := goethkzg.KZGCommitment(in[96:144])
	hash := sha256.Sum256(commitment[:])
	hash[0] = 0x01
	if hash != [32]byte(in[:32]) {
		return nil, ErrPrecompileInput
	}
	ctx, err := kzgContext()
	if err != nil {
		return nil, err
	}
	z, y := goethkzg.Scalar(in[32:64]), goethkzg.Scalar(in[64:96])
	if err := ctx.VerifyKZGProof(commitment, z, y, goethkzg.KZGProof(in[144:192])); err != nil {
		return nil, ErrPrecompileInput
	}
	return append([]byte(nil), kzgOutput...), nil
}
