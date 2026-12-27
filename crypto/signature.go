package crypto

import (
	"errors"
	"math/big"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

var ErrSignature = errors.New("crypto: signature invalide")

// halfN est la moitié de l'ordre de la courbe.
var halfN = new(big.Int).Rsh(secp256k1.S256().N, 1)

// RecoverAddress retrouve l'expéditeur d'une transaction.
func RecoverAddress(hash Hash, r, s *big.Int, yParity byte) (addr [20]byte, err error) {
	// s doit être dans la moitié basse (EIP-2), sinon une même
	// transaction aurait deux signatures valides.
	if s.Cmp(halfN) > 0 {
		return addr, ErrSignature
	}
	return Ecrecover(hash, r, s, yParity)
}

// Ecrecover est la version sans la règle sur s, pour le précompilé.
func Ecrecover(hash Hash, r, s *big.Int, yParity byte) (addr [20]byte, err error) {
	n := secp256k1.S256().N
	if r.Sign() <= 0 || r.Cmp(n) >= 0 || s.Sign() <= 0 || s.Cmp(n) >= 0 || yParity > 1 {
		return addr, ErrSignature
	}

	// Format attendu par la bibliothèque : [27+parité, r, s].
	var sig [65]byte
	sig[0] = 27 + yParity
	r.FillBytes(sig[1:33])
	s.FillBytes(sig[33:65])

	pub, _, err := ecdsa.RecoverCompact(sig[:], hash[:])
	if err != nil {
		return addr, ErrSignature
	}
	// Adresse = 20 derniers octets du hash de la clé publique (sans son préfixe).
	h := Keccak256(pub.SerializeUncompressed()[1:])
	copy(addr[:], h[12:])
	return addr, nil
}
