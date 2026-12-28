// Package eth implémente le protocole "eth/69" au-dessus de RLPx.
package eth

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"math/big"
	"net"
	"net/url"
	"time"

	"elgo/crypto"
	"elgo/rlp"
	"elgo/rlpx"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

// Les messages de base, puis ceux de "eth" (à partir de 0x10).
const (
	helloMsg        = 0x00
	disconnectMsg   = 0x01
	pingMsg         = 0x02
	pongMsg         = 0x03
	statusMsg       = 0x10
	getHeadersMsg   = 0x13
	headersMsg      = 0x14
	getBodiesMsg    = 0x15
	bodiesMsg       = 0x16
	protocolVersion = 69
	timeout         = 30 * time.Second
)

var errBadMessage = errors.New("eth: message illisible")

// Local est ce que nous annonçons de notre chaîne.
type Local struct {
	ChainID *big.Int
	Genesis crypto.Hash
	Number  uint64
	Head    crypto.Hash
}

// Peer est un nœud auquel nous sommes connectés.
type Peer struct {
	Name    string
	tcp     net.Conn
	conn    *rlpx.Conn
	request uint64 // numéro de la dernière requête
	chain   Provider
	leave   func()
}

func (p *Peer) Close() error {
	if p.leave != nil {
		p.leave()
	}
	return p.tcp.Close()
}

// Connect appelle un enode, puis échange Hello et Status.
func Connect(enode string, chain Provider) (*Peer, error) {
	u, err := url.Parse(enode)
	if err != nil || u.User == nil {
		return nil, errors.New("eth: enode invalide")
	}
	remote, err := hex.DecodeString(u.User.Username())
	if err != nil || len(remote) != 64 {
		return nil, errors.New("eth: clé publique invalide")
	}
	key, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		return nil, err
	}
	tcp, err := net.DialTimeout("tcp", u.Host, 5*time.Second)
	if err != nil {
		return nil, err
	}
	p := &Peer{tcp: tcp, chain: chain}
	if err := p.handshake(key, remote, chain.Local()); err != nil {
		tcp.Close()
		return nil, err
	}
	p.leave = join(p.conn, chain)
	return p, nil
}

func (p *Peer) handshake(key *secp256k1.PrivateKey, remote []byte, local Local) (err error) {
	p.tcp.SetDeadline(time.Now().Add(timeout))
	if p.conn, err = rlpx.Dial(p.tcp, key, remote); err != nil {
		return err
	}
	if err := p.sendHello(key); err != nil {
		return err
	}
	item, err := p.expect(helloMsg)
	if err != nil {
		return err
	}
	if len(item.Items) < 2 {
		return errBadMessage
	}
	p.Name = string(item.Items[1].Data)
	p.conn.Compress = true
	return p.exchangeStatus(local)
}

func (p *Peer) sendHello(key *secp256k1.PrivateKey) error {
	str, num := rlp.EncodeBytes, rlp.EncodeUint
	return p.conn.Write(helloMsg, rlp.EncodeList(num(5), str([]byte("elgo/0.1.0")),
		rlp.EncodeList(rlp.EncodeList(str([]byte("eth")), num(protocolVersion))),
		num(0), str(key.PubKey().SerializeUncompressed()[1:])))
}

// exchangeStatus envoie notre statut et vérifie celui du pair.
func (p *Peer) exchangeStatus(local Local) error {
	str, num := rlp.EncodeBytes, rlp.EncodeUint
	// Le "fork ID" résume les règles. Tous nos forks étant actifs dès le
	// genesis, c'est le CRC32 de son hash, sans fork à venir.
	forkHash := binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(local.Genesis[:]))
	status := rlp.EncodeList(num(protocolVersion), str(local.ChainID.Bytes()), str(local.Genesis[:]),
		rlp.EncodeList(str(forkHash), num(0)), num(0), num(local.Number), str(local.Head[:]))
	if err := p.conn.Write(statusMsg, status); err != nil {
		return err
	}
	theirs, err := p.expect(statusMsg)
	if err != nil {
		return err
	}
	if len(theirs.Items) < 3 || string(theirs.Items[2].Data) != string(local.Genesis[:]) {
		return errors.New("eth: le pair n'a pas le même genesis")
	}
	return nil
}

// expect lit jusqu'au message voulu. Il répond aux Ping et aux demandes du
// pair, et ignore les annonces.
func (p *Peer) expect(want uint64) (rlp.Item, error) {
	for {
		p.tcp.SetDeadline(time.Now().Add(timeout))
		code, payload, err := p.conn.Read()
		if err != nil {
			return rlp.Item{}, err
		}
		switch code {
		case transactionsMsg, newHashesMsg, pooledMsg:
			if p.chain != nil && p.leave != nil {
				if err := gossip(p.conn, p.chain, code, payload); err != nil {
					return rlp.Item{}, err
				}
			}
		case want:
			item, _, err := rlp.DecodeFirst(payload)
			if err != nil || !item.IsList {
				return rlp.Item{}, errBadMessage
			}
			return item, nil
		case disconnectMsg:
			return rlp.Item{}, fmt.Errorf("eth: déconnecté par le pair (%x)", payload)
		case pingMsg:
			if err := p.conn.Write(pongMsg, rlp.EncodeList()); err != nil {
				return rlp.Item{}, err
			}
		case getHeadersMsg, getBodiesMsg: // nous ne servons rien encore
			item, _, err := rlp.DecodeFirst(payload)
			if err != nil || !item.IsList || len(item.Items) < 1 {
				return rlp.Item{}, errBadMessage
			}
			if err := p.conn.Write(code+1, rlp.EncodeList(item.Items[0].Encode(), rlp.EncodeList())); err != nil {
				return rlp.Item{}, err
			}
		}
	}
}

// ask envoie une requête numérotée et attend la réponse de même numéro.
func (p *Peer) ask(code uint64, body []byte) ([]rlp.Item, error) {
	p.request++
	if err := p.conn.Write(code, rlp.EncodeList(rlp.EncodeUint(p.request), body)); err != nil {
		return nil, err
	}
	item, err := p.expect(code + 1)
	if err != nil {
		return nil, err
	}
	if len(item.Items) != 2 || !item.Items[1].IsList {
		return nil, errBadMessage
	}
	if id, err := item.Items[0].Uint(); err != nil || id != p.request {
		return nil, errBadMessage
	}
	return item.Items[1].Items, nil
}

// Blocks renvoie au plus n blocs encodés en RLP, à partir du numéro from.
func (p *Peer) Blocks(from, n uint64) ([][]byte, error) {
	num := rlp.EncodeUint
	// [départ, nombre, sauts, à rebours]
	headers, err := p.ask(getHeadersMsg, rlp.EncodeList(num(from), num(n), num(0), num(0)))
	if err != nil || len(headers) == 0 {
		return nil, err
	}
	var hashes [][]byte
	for _, h := range headers {
		hash := crypto.Keccak256(h.Encode())
		hashes = append(hashes, rlp.EncodeBytes(hash[:]))
	}
	bodies, err := p.ask(getBodiesMsg, rlp.EncodeList(hashes...))
	if err != nil {
		return nil, err
	}
	// Un bloc est l'en-tête suivi des champs du corps. La vérification des
	// racines détectera un corps qui ne correspond pas.
	var blocks [][]byte
	for i, body := range bodies {
		if i >= len(headers) || !body.IsList || len(body.Items) != 3 {
			return nil, errBadMessage
		}
		blocks = append(blocks, rlp.EncodeList(headers[i].Encode(),
			body.Items[0].Encode(), body.Items[1].Encode(), body.Items[2].Encode()))
	}
	return blocks, nil
}
