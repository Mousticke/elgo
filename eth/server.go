package eth

import (
	"errors"
	"log"
	"net"
	"time"

	"elgo/crypto"
	"elgo/rlp"
	"elgo/rlpx"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

const (
	getPooledMsg = 0x19
	maxPeers     = 25
	maxItems     = 1024    // en-têtes ou corps par réponse
	maxResponse  = 2 << 20 // octets
	idleTimeout  = 2 * time.Minute
)

// Provider est la chaîne que nous servons.
type Provider interface {
	Local() Local
	Header(number uint64) (encoded []byte, ok bool) // branche principale
	Number(hash crypto.Hash) (number uint64, ok bool)
	Body(hash crypto.Hash) (encoded []byte, ok bool)

	AddTx(raw []byte)
	Tx(hash crypto.Hash) (raw []byte, ok bool)
	Join(push func([][]byte)) (leave func())
}

// Serve accepte des pairs jusqu'à la fermeture du listener.
func Serve(listener net.Listener, key *secp256k1.PrivateKey, chain Provider) error {
	slots := make(chan struct{}, maxPeers) // un jeton par pair connecté
	for {
		tcp, err := listener.Accept()
		if err != nil {
			return err
		}
		select {
		case slots <- struct{}{}:
		default: // complet
			tcp.Close()
			continue
		}
		go func() {
			defer func() { <-slots }()
			defer tcp.Close()
			// Un message hostile ne doit pas arrêter tout le nœud.
			defer func() {
				if r := recover(); r != nil {
					log.Print("pair : erreur interne : ", r)
				}
			}()
			if err := servePeer(tcp, key, chain); err != nil {
				log.Printf("pair %s : %v", tcp.RemoteAddr(), err)
			}
		}()
	}
}

func servePeer(tcp net.Conn, key *secp256k1.PrivateKey, chain Provider) error {
	tcp.SetDeadline(time.Now().Add(timeout))
	conn, err := rlpx.Accept(tcp, key)
	if err != nil {
		return err
	}
	p := &Peer{tcp: tcp, conn: conn}
	hello, err := p.expect(helloMsg)
	if err != nil || len(hello.Items) < 2 {
		return errBadMessage
	}
	if err := p.sendHello(key); err != nil {
		return err
	}
	conn.Compress = true
	if err := p.exchangeStatus(chain.Local()); err != nil {
		return err
	}
	log.Printf("pair connecté : %s", hello.Items[1].Data)
	defer join(conn, chain)()

	for {
		tcp.SetDeadline(time.Now().Add(idleTimeout))
		code, payload, err := conn.Read()
		if err != nil {
			return err
		}
		switch code {
		case disconnectMsg:
			return errors.New("déconnecté par le pair")
		case pingMsg:
			err = conn.Write(pongMsg, rlp.EncodeList())
		case getHeadersMsg, getBodiesMsg, getPooledMsg:
			err = answer(conn, chain, code, payload)
		case transactionsMsg, newHashesMsg, pooledMsg:
			err = gossip(conn, chain, code, payload)
		}
		if err != nil {
			return err
		}
	}
}

// answer répond à une requête [numéro, contenu].
func answer(conn *rlpx.Conn, chain Provider, code uint64, payload []byte) error {
	item, _, err := rlp.DecodeFirst(payload)
	if err != nil || !item.IsList || len(item.Items) != 2 || !item.Items[1].IsList {
		return errBadMessage
	}
	var results [][]byte
	switch code {
	case getPooledMsg:
		for _, h := range item.Items[1].Items {
			if len(h.Data) != 32 || len(results) == txBatch {
				break
			}
			if raw, ok := chain.Tx(crypto.Hash(h.Data)); ok {
				results = append(results, encodeTx(raw))
			}
		}
	case getHeadersMsg:
		if results, err = headers(chain, item.Items[1].Items); err != nil {
			return err
		}
	case getBodiesMsg:
		size := 0
		for _, h := range item.Items[1].Items {
			if len(h.Data) != 32 || len(results) == maxItems || size > maxResponse {
				break
			}
			body, ok := chain.Body(crypto.Hash(h.Data))
			if !ok {
				break
			}
			size += len(body)
			results = append(results, body)
		}
	}
	return conn.Write(code+1, rlp.EncodeList(item.Items[0].Encode(), rlp.EncodeList(results...)))
}

// headers lit [départ, nombre, sauts, à rebours].
func headers(chain Provider, query []rlp.Item) (out [][]byte, err error) {
	if len(query) != 4 {
		return nil, errBadMessage
	}
	var number uint64
	if len(query[0].Data) == 32 { // départ donné par un hash
		n, ok := chain.Number(crypto.Hash(query[0].Data))
		if !ok {
			return nil, nil
		}
		number = n
	} else if number, err = query[0].Uint(); err != nil {
		return nil, errBadMessage
	}
	limit, err1 := query[1].Uint()
	skip, err2 := query[2].Uint()
	reverse, err3 := query[3].Uint()
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, errBadMessage
	}
	size := 0
	for uint64(len(out)) < min(limit, maxItems) && size <= maxResponse {
		h, ok := chain.Header(number)
		if !ok {
			break
		}
		out, size = append(out, h), size+len(h)
		previous := number
		if reverse == 1 {
			number -= skip + 1
			if number >= previous {
				break // dépassement : on est sous le bloc 0
			}
		} else {
			number += skip + 1
			if number <= previous {
				break
			}
		}
	}
	return out, nil
}
