// La commande rlpxping salue un autre nœud et affiche qui il est.
package main

import (
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"time"

	"elgo/rlp"
	"elgo/rlpx"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

const (
	helloMsg      = 0x00
	disconnectMsg = 0x01
	statusMsg     = 0x10 // premier message du protocole "eth"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage : rlpxping enode://<clé>@<ip>:<port>")
	}
	u, err := url.Parse(os.Args[1])
	if err != nil || u.User == nil {
		log.Fatal("enode invalide")
	}
	remote, err := hex.DecodeString(u.User.Username())
	if err != nil || len(remote) != 64 {
		log.Fatal("clé publique invalide")
	}

	tcp, err := net.DialTimeout("tcp", u.Host, 5*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer tcp.Close()
	tcp.SetDeadline(time.Now().Add(10 * time.Second))

	key, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		log.Fatal(err)
	}
	conn, err := rlpx.Dial(tcp, key, remote)
	if err != nil {
		log.Fatal("poignée de main : ", err)
	}

	str := rlp.EncodeBytes
	hello := rlp.EncodeList(
		rlp.EncodeUint(5), str([]byte("elgo/0.1.0")),
		rlp.EncodeList(rlp.EncodeList(str([]byte("eth")), rlp.EncodeUint(69))),
		rlp.EncodeUint(0), str(key.PubKey().SerializeUncompressed()[1:]),
	)
	if err := conn.Write(helloMsg, hello); err != nil {
		log.Fatal(err)
	}

	for range 2 {
		code, payload, err := conn.Read()
		if err != nil {
			log.Fatal(err)
		}
		item, _, err := rlp.DecodeFirst(payload)
		if err != nil || !item.IsList {
			log.Fatal("message illisible")
		}
		switch {
		case code == helloMsg && len(item.Items) >= 3:
			fmt.Printf("pair : %s\n", item.Items[1].Data)
			for _, c := range item.Items[2].Items {
				if len(c.Items) == 2 {
					v, _ := c.Items[1].Uint()
					fmt.Printf("  protocole %s/%d\n", c.Items[0].Data, v)
				}
			}
			conn.Compress = true
		case code == statusMsg && len(item.Items) >= 7:
			// eth/69 : [version, réseau, genesis, forkid, premier, dernier, hash]
			network, _ := item.Items[1].Uint()
			fmt.Printf("statut : réseau %d, genesis 0x%x\n", network, item.Items[2].Data)
		case code == disconnectMsg:
			log.Fatalf("déconnecté, raison %x", payload)
		default:
			log.Fatalf("message inattendu %d", code)
		}
	}
}
