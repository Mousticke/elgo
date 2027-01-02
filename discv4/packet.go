// Package discv4 trouve des pairs, en UDP.
package discv4

import (
	"bytes"
	"errors"

	"elgo/crypto"
	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

const (
	pingType      = 1
	pongType      = 2
	findNodeType  = 3
	neighborsType = 4
	headerLen     = 32 + 65 // hash, signature
	maxPacket     = 1280
)

var errPacket = errors.New("discv4: paquet invalide")

// ID est la clé publique d'un nœud.
type ID [64]byte

// encode produit hash || signature || type || données.
func encode(key *secp256k1.PrivateKey, kind byte, data []byte) []byte {
	body := append([]byte{kind}, data...)
	h := crypto.Keccak256(body)
	sig := ecdsa.SignCompact(key, h[:], false) // [27+v, r, s]
	signed := append(append(append([]byte{}, sig[1:]...), sig[0]-27), body...)
	hash := crypto.Keccak256(signed)
	return append(hash[:], signed...)
}

// decode vérifie le paquet et retrouve son auteur à partir de la signature.
func decode(packet []byte) (from ID, kind byte, items []rlp.Item, hash []byte, err error) {
	fail := func() (ID, byte, []rlp.Item, []byte, error) { return ID{}, 0, nil, nil, errPacket }
	if len(packet) <= headerLen {
		return fail()
	}
	h := crypto.Keccak256(packet[32:])
	if !bytes.Equal(h[:], packet[:32]) || packet[96] > 1 {
		return fail()
	}
	signed := crypto.Keccak256(packet[headerLen:])
	sig := append([]byte{27 + packet[96]}, packet[32:96]...)
	pub, _, err := ecdsa.RecoverCompact(sig, signed[:])
	if err != nil {
		return fail()
	}
	copy(from[:], pub.SerializeUncompressed()[1:])
	item, _, err := rlp.DecodeFirst(packet[headerLen+1:])
	if err != nil || !item.IsList {
		return fail()
	}
	return from, packet[headerLen], item.Items, packet[:32], nil
}
