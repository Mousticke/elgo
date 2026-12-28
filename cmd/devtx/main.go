// La commande devtx envoie un transfert sur le réseau local.
// Elle utilise la clé privée 1, connue de tous : ne jamais y mettre de vrais fonds.
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"elgo/crypto"
	"elgo/rlp"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

var url = "http://127.0.0.1:8545"

const (
	sender = "0x7e5f4552091a69125d5dfcb7b8c2659029395bdf" // clé privée 1
	target = "0x00000000000000000000000000000000000000aa"
)

// call fait un appel JSON-RPC qui renvoie du texte.
func call(method string, params ...any) (string, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return "", err
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Result string `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", errors.New(out.Error.Message)
	}
	return out.Result, nil
}

func quantity(method string, params ...any) *big.Int {
	text, err := call(method, params...)
	if err != nil {
		log.Fatal(method, " : ", err)
	}
	n, ok := new(big.Int).SetString(strings.TrimPrefix(text, "0x"), 16)
	if !ok {
		log.Fatal(method, " : réponse illisible ", text)
	}
	return n
}

func main() {
	flag.StringVar(&url, "rpc", url, "nœud à qui envoyer")
	flag.Parse()
	chainID := quantity("eth_chainId")
	nonce := quantity("eth_getTransactionCount", sender, "latest")
	to, _ := hex.DecodeString(target[2:])

	num, str := rlp.EncodeUint, rlp.EncodeBytes
	big1 := func(n *big.Int) []byte { return str(n.Bytes()) }
	fields := [][]byte{
		big1(chainID), num(nonce.Uint64()),
		num(1_000_000_000),   // pourboire : 1 gwei
		num(100_000_000_000), // prix maximal : 100 gwei
		num(21000), str(to),
		num(1_000_000_000_000_000_000), // 1 ETH en wei
		str(nil), rlp.EncodeList(),
	}
	hash := crypto.Keccak256([]byte{2}, rlp.EncodeList(fields...))
	sig := ecdsa.SignCompact(secp256k1.PrivKeyFromBytes([]byte{1}), hash[:], false)
	fields = append(fields, num(uint64(sig[0]-27)),
		big1(new(big.Int).SetBytes(sig[1:33])), big1(new(big.Int).SetBytes(sig[33:])))
	raw := append([]byte{2}, rlp.EncodeList(fields...)...)

	id, err := call("eth_sendRawTransaction", "0x"+hex.EncodeToString(raw))
	if err != nil {
		log.Fatal("envoi : ", err)
	}
	fmt.Println("transaction envoyée :", id)

	for range 30 {
		time.Sleep(2 * time.Second)
		if quantity("eth_getTransactionCount", sender, "latest").Cmp(nonce) > 0 {
			fmt.Println("incluse, bloc", quantity("eth_blockNumber"))
			fmt.Println("solde du destinataire (wei) :", quantity("eth_getBalance", target, "latest"))
			return
		}
	}
	log.Fatal("pas incluse après une minute")
}
