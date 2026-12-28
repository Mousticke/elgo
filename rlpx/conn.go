package rlpx

import (
	"crypto/cipher"
	"crypto/hmac"
	"errors"
	"hash"
	"io"
	"net"
	"sync"

	"elgo/rlp"

	"github.com/golang/snappy"
)

const maxMessage = 1<<24 - 16

var errMAC = errors.New("rlpx: MAC incorrect")

// Conn échange des messages chiffrés et authentifiés.
type Conn struct {
	conn            net.Conn
	enc, dec        cipher.Stream
	macBlock        cipher.Block
	egress, ingress hash.Hash
	Compress        bool       // snappy, à activer après le message Hello
	writing         sync.Mutex // un seul envoi à la fois
}

// mac fait avancer l'empreinte avec seed chiffré, et renvoie 16 octets.
func (c *Conn) mac(h hash.Hash, data []byte) []byte {
	seed := make([]byte, 16)
	c.macBlock.Encrypt(seed, h.Sum(nil)[:16])
	if data == nil { // MAC du contenu : on repart de l'empreinte elle-même
		data = h.Sum(nil)[:16]
	}
	h.Write(xor(seed, data))
	return h.Sum(nil)[:16]
}

func padded(n int) int { return (n + 15) / 16 * 16 }

// Write envoie un message : son code puis son contenu.
func (c *Conn) Write(code uint64, payload []byte) error {
	c.writing.Lock()
	defer c.writing.Unlock()
	if len(payload) > maxMessage {
		return errors.New("rlpx: message trop gros")
	}
	if c.Compress {
		payload = snappy.Encode(nil, payload)
	}
	data := append(rlp.EncodeUint(code), payload...)
	size := len(data)

	header := make([]byte, 16)
	header[0], header[1], header[2] = byte(size>>16), byte(size>>8), byte(size)
	copy(header[3:], []byte{0xc2, 0x80, 0x80})
	c.enc.XORKeyStream(header, header)
	out := append(header, c.mac(c.egress, header)...)

	frame := make([]byte, padded(size))
	copy(frame, data)
	c.enc.XORKeyStream(frame, frame)
	c.egress.Write(frame)
	out = append(append(out, frame...), c.mac(c.egress, nil)...)

	_, err := c.conn.Write(out)
	return err
}

// Read reçoit le message suivant.
func (c *Conn) Read() (code uint64, payload []byte, err error) {
	head := make([]byte, 32)
	if _, err = io.ReadFull(c.conn, head); err != nil {
		return 0, nil, err
	}
	// Vérifier avant de déchiffrer : la taille vient du réseau.
	if !hmac.Equal(c.mac(c.ingress, head[:16]), head[16:]) {
		return 0, nil, errMAC
	}
	c.dec.XORKeyStream(head[:16], head[:16])
	size := int(head[0])<<16 | int(head[1])<<8 | int(head[2])

	body := make([]byte, padded(size)+16)
	if _, err = io.ReadFull(c.conn, body); err != nil {
		return 0, nil, err
	}
	frame, got := body[:len(body)-16], body[len(body)-16:]
	c.ingress.Write(frame)
	if !hmac.Equal(c.mac(c.ingress, nil), got) {
		return 0, nil, errMAC
	}
	c.dec.XORKeyStream(frame, frame)

	item, rest, err := rlp.DecodeFirst(frame[:size])
	if err != nil {
		return 0, nil, err
	}
	if code, err = item.Uint(); err != nil {
		return 0, nil, err
	}
	if c.Compress {
		// La taille annoncée est vérifiée avant de réserver la mémoire.
		n, err := snappy.DecodedLen(rest)
		if err != nil || n > maxMessage {
			return 0, nil, errors.New("rlpx: compression invalide")
		}
		rest, err = snappy.Decode(nil, rest)
		if err != nil {
			return 0, nil, err
		}
	}
	return code, rest, nil
}
