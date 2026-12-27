package core

import (
	"encoding/hex"
	"math/big"
	"testing"

	"elgo/crypto"
	"elgo/evm"
	"elgo/rlp"
	"elgo/tx"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

// Code de déploiement de Factory (solc 0.8.30) :
//
//	contract Factory {
//	    function make() external returns (uint256) {
//	        Target t = new Target();
//	        t.set(7);
//	        return t.x();
//	    }
//	}
const factoryCode = "6080604052348015600e575f5ffd5b506101df8061001c5f395ff3fe60806040" +
	"5234801561000f575f5ffd5b5060043610610029575f3560e01c8063c6dad082" +
	"1461002d575b5f5ffd5b610035610047565b6040519081526020016040518091" +
	"0390f35b5f5f6040516100559061012d565b604051809103905ff08015801561" +
	"006e573d5f5f3e3d5ffd5b506040516360fe47b160e01b815260076004820152" +
	"9091506001600160a01b038216906360fe47b1906024015f604051808303815f" +
	"87803b1580156100b1575f5ffd5b505af11580156100c3573d5f5f3e3d5ffd5b" +
	"50505050806001600160a01b0316630c55699c6040518163ffffffff1660e01b" +
	"8152600401602060405180830381865afa158015610103573d5f5f3e3d5ffd5b" +
	"505050506040513d601f19601f82011682018060405250810190610127919061" +
	"0139565b91505090565b608e8061015183390190565b5f602082840312156101" +
	"49575f5ffd5b505191905056fe6080604052348015600e575f5ffd5b50607480" +
	"601a5f395ff3fe6080604052348015600e575f5ffd5b50600436106030575f35" +
	"60e01c80630c55699c14603457806360fe47b114604d575b5f5ffd5b603b5f54" +
	"81565b60405190815260200160405180910390f35b605c6058366004605e565b" +
	"5f55565b005b5f60208284031215606d575f5ffd5b503591905056"

func signed(t *testing.T, nonce uint64, to, data []byte) *tx.Transaction {
	num, str := rlp.EncodeUint, rlp.EncodeBytes
	fields := [][]byte{
		num(1), num(nonce), num(2), num(20), num(500_000),
		str(to), num(0), str(data), rlp.EncodeList(),
	}
	hash := crypto.Keccak256([]byte{2}, rlp.EncodeList(fields...))
	sig := ecdsa.SignCompact(secp256k1.PrivKeyFromBytes([]byte{1}), hash[:], false)
	r, s := new(big.Int).SetBytes(sig[1:33]), new(big.Int).SetBytes(sig[33:])
	fields = append(fields, num(uint64(sig[0]-27)), str(r.Bytes()), str(s.Bytes()))
	out, err := tx.Decode(append([]byte{2}, rlp.EncodeList(fields...)...))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Déploie Factory, puis l'appelle : elle déploie elle-même un contrat.
func TestDeployAndCall(t *testing.T) {
	s, env := setup()
	s[alice].Balance = big.NewInt(100_000_000) // assez pour deux transactions
	code, err := hex.DecodeString(factoryCode)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Apply(s, signed(t, 0, nil, code), env)
	if err != nil || !res.Success {
		t.Fatalf("déploiement : %+v %v", res, err)
	}
	factory := evm.CreateAddress(alice, 0)
	if s[factory] == nil || len(s[factory].Code) == 0 {
		t.Fatal("aucun code déployé")
	}

	selector := crypto.Keccak256([]byte("make()"))
	res, err = Apply(s, signed(t, 1, factory[:], selector[:4]), env)
	if err != nil || !res.Success {
		t.Fatalf("appel : %+v %v", res, err)
	}
	child := s[evm.CreateAddress(factory, 1)]
	if child == nil || child.Storage[crypto.Hash{}] != (crypto.Hash{31: 7}) {
		t.Errorf("contrat enfant incorrect : %+v", child)
	}
}
