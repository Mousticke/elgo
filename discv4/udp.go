package discv4

import (
	"bytes"
	"errors"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"

	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

const (
	expiry       = 20 * time.Second
	refreshEvery = 3 * time.Second
	perPacket    = 12 // voisins par paquet, pour rester sous 1280 octets
)

// Discovery répond aux autres nœuds et en cherche de nouveaux.
type Discovery struct {
	key  *secp256k1.PrivateKey
	conn *net.UDPConn
	self Node
	boot []Node

	mu    sync.Mutex
	known map[ID]Node      // ont prouvé leur adresse (Pong reçu)
	pings map[ID]ping      // en attente de Pong
	asked map[ID]time.Time // FindNode envoyés
	done  chan struct{}
}

type ping struct {
	hash []byte
	node Node
	sent time.Time
}

// ParseNode lit enode://<clé>@ip:port[?discport=n].
func ParseNode(enode string) (n Node, err error) {
	bad := errors.New("discv4: enode invalide")
	u, err := url.Parse(enode)
	if err != nil || u.User == nil || len(u.User.Username()) != 128 {
		return n, bad
	}
	id, err := secp256k1ID(u.User.Username())
	if err != nil {
		return n, bad
	}
	addr, err := net.ResolveTCPAddr("tcp", u.Host)
	if err != nil {
		return n, bad
	}
	n = Node{ID: id, IP: addr.IP, TCP: addr.Port, UDP: addr.Port}
	if p := u.Query().Get("discport"); p != "" {
		if n.UDP, err = strconv.Atoi(p); err != nil {
			return n, bad
		}
	}
	return n, nil
}

// Listen ouvre le port UDP (le même numéro que le port TCP).
func Listen(address string, key *secp256k1.PrivateKey, bootnodes []Node) (*Discovery, error) {
	addr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return nil, err
	}
	local := conn.LocalAddr().(*net.UDPAddr)
	d := &Discovery{
		key: key, conn: conn, boot: bootnodes,
		self:  Node{IP: local.IP, UDP: local.Port, TCP: local.Port},
		known: map[ID]Node{}, pings: map[ID]ping{}, asked: map[ID]time.Time{},
		done: make(chan struct{}),
	}
	copy(d.self.ID[:], key.PubKey().SerializeUncompressed()[1:])
	go d.read()
	go d.refresh()
	return d, nil
}

func (d *Discovery) Close() error {
	close(d.done)
	return d.conn.Close()
}

// Nodes renvoie les voisins vérifiés.
func (d *Discovery) Nodes() []Node {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Node, 0, len(d.known))
	for _, n := range d.known {
		out = append(out, n)
	}
	return out
}

func endpoint(n Node) []byte {
	ip := n.IP.To4()
	if ip == nil {
		ip = n.IP.To16()
	}
	return rlp.EncodeList(rlp.EncodeBytes(ip), rlp.EncodeUint(uint64(n.UDP)), rlp.EncodeUint(uint64(n.TCP)))
}

func expiration() []byte { return rlp.EncodeUint(uint64(time.Now().Add(expiry).Unix())) }

func (d *Discovery) send(to Node, kind byte, fields ...[]byte) []byte {
	packet := encode(d.key, kind, rlp.EncodeList(fields...))
	d.conn.WriteToUDP(packet, &net.UDPAddr{IP: to.IP, Port: to.UDP}) // UDP : une perte est normale
	return packet[:32]
}

// ping suppose le verrou pris.
func (d *Discovery) ping(n Node) {
	if p, ok := d.pings[n.ID]; (ok && time.Since(p.sent) < time.Second) || n.ID == d.self.ID || len(d.pings) >= maxNodes {
		return
	}
	hash := d.send(n, pingType, rlp.EncodeUint(4), endpoint(d.self), endpoint(n), expiration())
	d.pings[n.ID] = ping{hash, n, time.Now()}
}

// refresh appelle les nœuds de départ puis demande à chacun ses voisins.
func (d *Discovery) refresh() {
	ticker := time.NewTicker(refreshEvery)
	defer ticker.Stop()
	for {
		d.mu.Lock()
		for id, p := range d.pings {
			if time.Since(p.sent) > expiry {
				delete(d.pings, id)
			}
		}
		for _, b := range d.boot {
			if _, ok := d.known[b.ID]; !ok {
				d.ping(b)
			}
		}
		for id, n := range d.known {
			d.asked[id] = time.Now()
			d.send(n, findNodeType, rlp.EncodeBytes(d.self.ID[:]), expiration())
		}
		d.mu.Unlock()
		select {
		case <-ticker.C:
		case <-d.done:
			return
		}
	}
}

func (d *Discovery) read() {
	buf := make([]byte, maxPacket)
	for {
		n, addr, err := d.conn.ReadFromUDP(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			continue
		}
		from, kind, items, hash, err := decode(buf[:n])
		if err != nil || from == d.self.ID {
			continue
		}
		d.handle(from, addr, kind, items, hash)
	}
}

// expired refuse les vieux paquets, qu'on pourrait rejouer.
func expired(it rlp.Item) bool {
	at, err := it.Uint()
	return err != nil || at < uint64(time.Now().Unix())
}

func (d *Discovery) handle(from ID, addr *net.UDPAddr, kind byte, items []rlp.Item, hash []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	sender := Node{ID: from, IP: addr.IP, UDP: addr.Port}
	known, verified := d.known[from]
	verified = verified && known.IP.Equal(addr.IP) // la preuve vaut pour UNE adresse

	switch {
	case kind == pingType && len(items) >= 4 && !expired(items[3]) && len(items[1].Items) == 3:
		tcp, err := items[1].Items[2].Uint()
		if err != nil || tcp > 65535 {
			return
		}
		sender.TCP = int(tcp)
		d.send(sender, pongType, endpoint(sender), rlp.EncodeBytes(hash), expiration())
		if !verified {
			d.ping(sender)
		}
	case kind == pongType && len(items) >= 3 && !expired(items[2]):
		p, ok := d.pings[from]
		if !ok || !bytes.Equal(items[1].Data, p.hash) || !p.node.IP.Equal(addr.IP) || len(d.known) >= maxNodes {
			return // nous n'avons rien demandé
		}
		delete(d.pings, from)
		d.known[from] = p.node
	case kind == findNodeType && len(items) >= 2 && !expired(items[1]) && verified && len(items[0].Data) == 64:
		// Seulement aux nœuds vérifiés : sinon on pourrait nous faire
		// inonder une victime avec une fausse adresse.
		all := make([]Node, 0, len(d.known))
		for _, n := range d.known {
			all = append(all, n)
		}
		var list [][]byte
		for _, n := range closest(all, ID(items[0].Data), 16) {
			ip := n.IP.To4()
			if ip == nil {
				ip = n.IP.To16()
			}
			list = append(list, rlp.EncodeList(rlp.EncodeBytes(ip), rlp.EncodeUint(uint64(n.UDP)),
				rlp.EncodeUint(uint64(n.TCP)), rlp.EncodeBytes(n.ID[:])))
		}
		for len(list) > 0 {
			k := min(len(list), perPacket)
			d.send(known, neighborsType, rlp.EncodeList(list[:k]...), expiration())
			list = list[k:]
		}
	case kind == neighborsType && len(items) >= 2 && !expired(items[1]) && verified && time.Since(d.asked[from]) < expiry:
		for _, it := range items[0].Items {
			if len(it.Items) != 4 || len(it.Items[3].Data) != 64 {
				continue
			}
			ip := net.IP(it.Items[0].Data)
			udp, err1 := it.Items[1].Uint()
			tcp, err2 := it.Items[2].Uint()
			if (len(ip) != 4 && len(ip) != 16) || err1 != nil || err2 != nil || udp > 65535 || tcp > 65535 {
				continue
			}
			n := Node{ID: ID(it.Items[3].Data), IP: ip, UDP: int(udp), TCP: int(tcp)}
			if _, ok := d.known[n.ID]; !ok {
				d.ping(n) // à vérifier avant de le retenir
			}
		}
	}
}
