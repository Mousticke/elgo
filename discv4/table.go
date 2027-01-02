package discv4

import (
	"bytes"
	"fmt"
	"net"
	"slices"

	"elgo/crypto"
)

const maxNodes = 256

// Node est un voisin connu.
type Node struct {
	ID  ID
	IP  net.IP
	UDP int
	TCP int
}

func (n Node) String() string {
	return fmt.Sprintf("enode://%x@%s?discport=%d", n.ID[:], net.JoinHostPort(n.IP.String(), fmt.Sprint(n.TCP)), n.UDP)
}

// closest renvoie les n nœuds les plus proches de target. La "distance" est le
// XOR des hashs des clés : c'est le principe de Kademlia.
func closest(nodes []Node, target ID, n int) []Node {
	t := crypto.Keccak256(target[:])
	distance := func(node Node) []byte {
		h := crypto.Keccak256(node.ID[:])
		for i := range h {
			h[i] ^= t[i]
		}
		return h[:]
	}
	slices.SortFunc(nodes, func(a, b Node) int { return bytes.Compare(distance(a), distance(b)) })
	return nodes[:min(n, len(nodes))]
}
