// Package rlpx implémente le transport chiffré entre nœuds Ethereum.
package rlpx

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

const eciesOverhead = 65 + 16 + 32 // clé éphémère, vecteur initial, MAC

var errDecrypt = errors.New("rlpx: message indéchiffrable")

// eciesKeys dérive les clés de chiffrement et d'authentification.
func eciesKeys(priv *secp256k1.PrivateKey, pub *secp256k1.PublicKey) (enc, mac []byte) {
	shared := secp256k1.GenerateSharedSecret(priv, pub)
	k := sha256.Sum256(append([]byte{0, 0, 0, 1}, shared...))
	m := sha256.Sum256(k[16:])
	return k[:16], m[:]
}

func aesCTR(key, iv, in []byte) []byte {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // impossible : nos clés ont la bonne taille
	}
	out := make([]byte, len(in))
	cipher.NewCTR(block, iv).XORKeyStream(out, in)
	return out
}

func tag(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

// encrypt chiffre pour le propriétaire de pub : lui seul pourra lire.
func encrypt(pub *secp256k1.PublicKey, msg, extra []byte) ([]byte, error) {
	eph, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		return nil, err
	}
	iv := make([]byte, 16)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	enc, mac := eciesKeys(eph, pub)
	c := aesCTR(enc, iv, msg)
	out := append(eph.PubKey().SerializeUncompressed(), iv...)
	out = append(out, c...)
	return append(out, tag(mac, iv, c, extra)...), nil
}

func decrypt(priv *secp256k1.PrivateKey, in, extra []byte) ([]byte, error) {
	if len(in) < eciesOverhead {
		return nil, errDecrypt
	}
	pub, err := secp256k1.ParsePubKey(in[:65])
	if err != nil {
		return nil, errDecrypt
	}
	iv, c, got := in[65:81], in[81:len(in)-32], in[len(in)-32:]
	enc, mac := eciesKeys(priv, pub)
	if !hmac.Equal(got, tag(mac, iv, c, extra)) {
		return nil, errDecrypt
	}
	return aesCTR(enc, iv, c), nil
}
