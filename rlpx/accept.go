package rlpx

import (
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"

	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

// Accept mène la poignée de main en tant que receveur.
func Accept(conn net.Conn, key *secp256k1.PrivateKey) (*Conn, error) {
	// "auth" : qui nous appelle ?
	auth := make([]byte, 2)
	if _, err := io.ReadFull(conn, auth); err != nil {
		return nil, err
	}
	auth = append(auth, make([]byte, binary.BigEndian.Uint16(auth))...)
	if _, err := io.ReadFull(conn, auth[2:]); err != nil {
		return nil, err
	}
	plain, err := decrypt(key, auth[2:], auth[:2])
	if err != nil {
		return nil, err
	}
	item, _, err := rlp.DecodeFirst(plain)
	if err != nil || !item.IsList || len(item.Items) < 3 {
		return nil, errHandshake
	}
	wire, theirID, theirNonce := item.Items[0].Data, item.Items[1].Data, item.Items[2].Data
	if len(wire) != 65 || len(theirNonce) != 32 || wire[64] > 1 {
		return nil, errHandshake
	}
	theirPub, err := secp256k1.ParsePubKey(append([]byte{4}, theirID...))
	if err != nil {
		return nil, errHandshake
	}
	// Sa clé éphémère se retrouve à partir de sa signature.
	static := secp256k1.GenerateSharedSecret(key, theirPub)
	sig := append([]byte{27 + wire[64]}, wire[:64]...)
	theirEph, _, err := ecdsa.RecoverCompact(sig, xor(static, theirNonce))
	if err != nil {
		return nil, errHandshake
	}

	// "ack" : notre réponse.
	eph, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, 32)
	padding := make([]byte, 150)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	if _, err := rand.Read(padding); err != nil {
		return nil, err
	}
	body := rlp.EncodeList(
		rlp.EncodeBytes(eph.PubKey().SerializeUncompressed()[1:]),
		rlp.EncodeBytes(nonce), rlp.EncodeUint(4))
	body = append(body, padding...)
	size := binary.BigEndian.AppendUint16(nil, uint16(len(body)+eciesOverhead))
	sealed, err := encrypt(theirPub, body, size)
	if err != nil {
		return nil, err
	}
	ack := append(size, sealed...)
	if _, err := conn.Write(ack); err != nil {
		return nil, err
	}
	ephemeral := secp256k1.GenerateSharedSecret(eph, theirEph)
	return newConn(conn, ephemeral, secrets{
		initiatorNonce: theirNonce, receiverNonce: nonce, auth: auth, ack: ack,
	}, false)
}
