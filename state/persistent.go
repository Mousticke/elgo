package state

import (
	"errors"
	"math/big"

	"elgo/crypto"
	"elgo/rlp"
	"elgo/trie"
)

var errBadAccount = errors.New("state: compte illisible")

var (
	emptyRoot = new(trie.Trie).Hash()
	emptyCode = crypto.Keccak256(nil)
)

// Persistent lit les comptes dans un trie, à la demande.
// Le code des contrats est rangé dans la même base, sous son hash.
type Persistent struct {
	db    trie.Database
	trie  *trie.Trie
	cache map[Address]*Account // nil : absent ou supprimé
	err   error
}

// OpenPersistent rouvre l'état qui a cette racine.
func OpenPersistent(db trie.Database, root crypto.Hash) *Persistent {
	return &Persistent{db: db, trie: trie.Open(db, root), cache: map[Address]*Account{}}
}

// Import écrit un état en mémoire (le genesis) dans une base.
func Import(db trie.Database, s State) (*Persistent, error) {
	p := OpenPersistent(db, emptyRoot)
	for addr, a := range s.Copy() {
		p.cache[addr] = a
	}
	p.Root()
	return p, p.err
}

// fail retient la première erreur. Une lecture ratée ne doit JAMAIS passer
// pour un compte absent : il faut consulter Err avant de croire un résultat.
func (p *Persistent) fail(err error) {
	if p.err == nil {
		p.err = err
	}
}

func (p *Persistent) Err() error { return p.err }

func (p *Persistent) set(a Address, account *Account) { p.cache[a] = account }
func (p *Persistent) remove(a Address)                { p.cache[a] = nil }

func (p *Persistent) Account(addr Address) *Account {
	if a, ok := p.cache[addr]; ok {
		return a
	}
	key := crypto.Keccak256(addr[:])
	raw, err := p.trie.Lookup(key[:])
	if err != nil {
		p.fail(err)
		return nil
	}
	var a *Account
	if raw != nil {
		if a, err = p.decode(raw); err != nil {
			p.fail(err)
		}
	}
	p.cache[addr] = a
	return a
}

// decode lit [nonce, solde, racine de stockage, hash du code].
func (p *Persistent) decode(raw []byte) (*Account, error) {
	item, err := rlp.Decode(raw)
	if err != nil || !item.IsList || len(item.Items) != 4 ||
		len(item.Items[2].Data) != 32 || len(item.Items[3].Data) != 32 {
		return nil, errBadAccount
	}
	nonce, err := item.Items[0].Uint()
	if err != nil {
		return nil, errBadAccount
	}
	a := &Account{
		Nonce:   nonce,
		Balance: new(big.Int).SetBytes(item.Items[1].Data),
		Storage: map[crypto.Hash]crypto.Hash{},
		storage: trie.Open(p.db, crypto.Hash(item.Items[2].Data)),
		fail:    p.fail,
	}
	if hash := crypto.Hash(item.Items[3].Data); hash != emptyCode {
		if a.Code, err = p.db.Get(hash); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Root reporte les changements dans le trie, écrit les nœuds et le code
// dans la base, et renvoie la racine.
func (p *Persistent) Root() crypto.Hash {
	for addr, a := range p.cache {
		key := crypto.Keccak256(addr[:])
		if a == nil {
			p.check(p.trie.Put(key[:], nil))
			continue
		}
		if a.storage == nil { // compte neuf
			a.storage, a.fail = trie.Open(p.db, emptyRoot), p.fail
		}
		for slot, value := range a.Storage {
			var encoded []byte // vide : suppression
			if trimmed := new(big.Int).SetBytes(value[:]).Bytes(); len(trimmed) > 0 {
				encoded = rlp.EncodeBytes(trimmed)
			}
			k := crypto.Keccak256(slot[:])
			p.check(a.storage.Put(k[:], encoded))
		}
		storageRoot, err := a.storage.Commit()
		p.check(err)
		codeHash := crypto.Keccak256(a.Code)
		if len(a.Code) > 0 {
			p.check(p.db.Put(codeHash, a.Code))
		}
		p.check(p.trie.Put(key[:], a.encodeWith(storageRoot, codeHash)))
	}
	root, err := p.trie.Commit()
	p.check(err)
	return root
}

func (p *Persistent) check(err error) {
	if err != nil {
		p.fail(err)
	}
}

// Child ouvre un nouvel état à partir de la racine actuelle. Rien n'est copié.
func (p *Persistent) Child() (Backend, error) {
	root := p.Root()
	return OpenPersistent(p.db, root), p.err
}
