package rlpx

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"

	"elgo/crypto"
	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"golang.org/x/crypto/sha3"
)

var errHandshake = errors.New("rlpx: réponse de poignée de main invalide")

func xor(a, b []byte) []byte {
	out := make([]byte, len(a))
	for i := range a {
		out[i] = a[i] ^ b[i]
	}
	return out
}

// Dial mène la poignée de main en tant qu'initiateur. remote est la clé
// publique du nœud visé (64 octets), telle qu'elle figure dans son enode.
func Dial(conn net.Conn, key *secp256k1.PrivateKey, remote []byte) (*Conn, error) {
	remotePub, err := secp256k1.ParsePubKey(append([]byte{4}, remote...))
	if err != nil {
		return nil, err
	}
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

	// "auth" : nous prouvons qui nous sommes.
	static := secp256k1.GenerateSharedSecret(key, remotePub)
	sig := ecdsa.SignCompact(eph, xor(static, nonce), false) // [27+v, r, s]
	wire := append(append([]byte{}, sig[1:]...), sig[0]-27)  // r, s, v
	body := rlp.EncodeList(
		rlp.EncodeBytes(wire),
		rlp.EncodeBytes(key.PubKey().SerializeUncompressed()[1:]),
		rlp.EncodeBytes(nonce),
		rlp.EncodeUint(4),
	)
	body = append(body, padding...)

	size := binary.BigEndian.AppendUint16(nil, uint16(len(body)+eciesOverhead))
	sealed, err := encrypt(remotePub, body, size)
	if err != nil {
		return nil, err
	}
	auth := append(size, sealed...)
	if _, err := conn.Write(auth); err != nil {
		return nil, err
	}

	// "ack" : la réponse.
	ack := make([]byte, 2)
	if _, err := io.ReadFull(conn, ack); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(ack))
	ack = append(ack, make([]byte, n)...)
	if _, err := io.ReadFull(conn, ack[2:]); err != nil {
		return nil, err
	}
	plain, err := decrypt(key, ack[2:], ack[:2])
	if err != nil {
		return nil, err
	}
	item, _, err := rlp.DecodeFirst(plain)
	if err != nil || !item.IsList || len(item.Items) < 2 || len(item.Items[1].Data) != 32 {
		return nil, errHandshake
	}
	theirEph, err := secp256k1.ParsePubKey(append([]byte{4}, item.Items[0].Data...))
	if err != nil {
		return nil, errHandshake
	}
	theirNonce := item.Items[1].Data

	// Les deux côtés calculent les mêmes secrets sans jamais les transmettre.
	ephemeral := secp256k1.GenerateSharedSecret(eph, theirEph)
	return newConn(conn, ephemeral, secrets{
		initiatorNonce: nonce, receiverNonce: theirNonce, auth: auth, ack: ack,
	}, true)
}

// secrets regroupe ce qui a été échangé pendant la poignée de main.
type secrets struct {
	initiatorNonce, receiverNonce []byte
	auth, ack                     []byte // les messages tels qu'envoyés
}

// newConn dérive les clés. Les deux côtés diffèrent seulement par les MAC.
func newConn(conn net.Conn, ephemeral []byte, x secrets, initiator bool) (*Conn, error) {
	h := crypto.Keccak256(x.receiverNonce, x.initiatorNonce)
	shared := crypto.Keccak256(ephemeral, h[:])
	aesSecret := crypto.Keccak256(ephemeral, shared[:])
	macSecret := crypto.Keccak256(ephemeral, aesSecret[:])

	frames, err := aes.NewCipher(aesSecret[:])
	if err != nil {
		return nil, err
	}
	macBlock, err := aes.NewCipher(macSecret[:])
	if err != nil {
		return nil, err
	}
	iv := make([]byte, 16)
	c := &Conn{
		conn: conn, macBlock: macBlock,
		enc: cipher.NewCTR(frames, iv), dec: cipher.NewCTR(frames, iv),
		egress: sha3.NewLegacyKeccak256(), ingress: sha3.NewLegacyKeccak256(),
	}
	fromInitiator, fromReceiver := c.egress, c.ingress
	if !initiator {
		fromInitiator, fromReceiver = c.ingress, c.egress
	}
	fromInitiator.Write(xor(macSecret[:], x.receiverNonce))
	fromInitiator.Write(x.auth)
	fromReceiver.Write(xor(macSecret[:], x.initiatorNonce))
	fromReceiver.Write(x.ack)
	return c, nil
}
