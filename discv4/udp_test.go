package discv4

import (
	"testing"
	"time"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

// B et C ne connaissent que A, et doivent finir par se trouver.
func TestDiscoverThroughBootnode(t *testing.T) {
	start := func(boot ...Node) *Discovery {
		key, err := secp256k1.GeneratePrivateKey()
		if err != nil {
			t.Fatal(err)
		}
		d, err := Listen("127.0.0.1:0", key, boot)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	a := start()
	boot, err := ParseNode(a.self.String())
	if err != nil {
		t.Fatal(err)
	}
	b, c := start(boot), start(boot)

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		for _, n := range b.Nodes() {
			if n.ID == c.self.ID {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("C introuvable ; B connaît %v", b.Nodes())
}
