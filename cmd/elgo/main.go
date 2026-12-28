// La commande elgo charge un genesis puis, avec -jwt, sert l'Engine API.
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"elgo/chain"
	"elgo/diskdb"
	"elgo/engine"
	"elgo/eth"
	"elgo/genesis"
	"elgo/state"
	"elgo/store"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

var (
	jwtPath = flag.String("jwt", "", "fichier du secret partagé avec le client de consensus")
	address = flag.String("authrpc", "127.0.0.1:8551", "adresse d'écoute de l'Engine API")
	rpc     = flag.String("rpc", "127.0.0.1:8545", "adresse du JSON-RPC public")
	datadir = flag.String("datadir", "", "dossier de données (vide : en mémoire)")
	peer    = flag.String("peer", "", "enode à suivre, à la place d'un client de consensus")
	listen  = flag.String("listen", "", "adresse pour accepter des pairs, ex. 127.0.0.1:30304")
)

func main() {
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage : elgo [-jwt jwt.hex] <genesis.json>")
		os.Exit(2)
	}
	if err := run(flag.Arg(0)); err != nil && !errors.Is(err, io.EOF) {
		log.Fatal("erreur : ", err)
	}
}

func run(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s, err := genesis.Load(bytes.NewReader(data))
	if err != nil {
		return err
	}
	root := s.Root()
	header, err := genesis.Header(data, root)
	if err != nil {
		return err
	}
	fmt.Printf("%d comptes\nracine d'état : 0x%x\n", len(s), root)
	fmt.Printf("hash du bloc 0 : 0x%x\n", header.Hash())
	if *jwtPath == "" && *peer == "" {
		return nil
	}

	var file struct {
		Config struct {
			ChainID *big.Int `json:"chainId"`
		} `json:"config"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return err
	}
	if file.Config.ChainID == nil {
		return errors.New("chainId absent")
	}
	var secret []byte
	var text []byte
	if *peer == "" {
		text, err = os.ReadFile(*jwtPath)
	}
	if err != nil {
		return err
	}
	if *peer == "" {
		secret, err = hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(string(text)), "0x"))
		if err != nil || len(secret) != 32 {
			return errors.New("le secret doit faire 32 octets en hexadécimal")
		}
	}
	// Sans -datadir, tout reste dans la map. Sinon l'état va dans la base.
	var backend state.Backend = s
	var blocks *store.Store
	var db *diskdb.DB
	if *datadir != "" {
		if blocks, err = store.Open(*datadir); err != nil {
			return err
		}
		defer blocks.Close()
		if db, err = diskdb.Open(filepath.Join(*datadir, "state.db")); err != nil {
			return err
		}
		defer db.Close()
		if backend, err = state.Import(db, s); err != nil {
			return err
		}
		if err := db.Flush(root); err != nil {
			return err
		}
	}
	c, err := chain.New(file.Config.ChainID, header, backend)
	if err != nil {
		return err
	}

	if *datadir != "" {
		if err := c.Restore(blocks, db); err != nil {
			return err
		}
		log.Printf("chaîne reprise au bloc %d", c.Header(c.Head).Number)
	}
	api := engine.New(c)
	public := &http.Server{Addr: *rpc, Handler: api.PublicHandler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { log.Fatal(public.ListenAndServe()) }()

	if *listen != "" {
		if err := serve(api, blocks); err != nil {
			return err
		}
	}
	if *peer != "" {
		// Pas d'Engine API : la chaîne vient du pair.
		log.Printf("JSON-RPC sur http://%s", *rpc)
		for { // le pair peut redémarrer : on le rappelle
			log.Print("synchronisation interrompue : ", api.Sync(*peer))
			time.Sleep(5 * time.Second)
		}
	}
	log.Printf("Engine API sur http://%s, JSON-RPC sur http://%s", *address, *rpc)
	server := &http.Server{
		Addr: *address, Handler: api.Handler(secret),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return server.ListenAndServe()
}

// serve accepte des pairs en arrière-plan et affiche notre adresse.
func serve(api *engine.API, datadir *store.Store) error {
	key, err := nodeKey(datadir)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	log.Printf("enode://%x@%s", key.PubKey().SerializeUncompressed()[1:], listener.Addr())
	go func() { log.Print(eth.Serve(listener, key, api)) }()
	return nil
}

// nodeKey est l'identité réseau du nœud, conservée d'un démarrage à l'autre.
func nodeKey(datadir *store.Store) (*secp256k1.PrivateKey, error) {
	if datadir != nil {
		saved, err := datadir.Get("nodekey")
		if err != nil {
			return nil, err
		}
		if len(saved) == 32 {
			return secp256k1.PrivKeyFromBytes(saved), nil
		}
	}
	key, err := secp256k1.GeneratePrivateKey()
	if err == nil && datadir != nil {
		err = datadir.Put("nodekey", key.Serialize())
	}
	return key, err
}
