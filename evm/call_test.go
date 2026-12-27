package evm

import (
	"encoding/hex"
	"testing"

	"elgo/crypto"
	"elgo/state"

	"github.com/holiman/uint256"
)

// Deux contrats compilés par solc 0.8.30 :
//
//	contract Target {
//	    uint256 public x;
//	    function set(uint256 v) external { x = v; }
//	    function fail() external { x = 1; revert(); }
//	}
//	contract Proxy {
//	    function run(Target t) external returns (uint256) {
//	        t.set(42);
//	        try t.fail() {} catch {}
//	        return t.x();
//	    }
//	}
const targetCode = "6080604052348015600e575f5ffd5b5060043610603a575f3560e01c80630c55" +
	"699c14603e57806360fe47b1146057578063a9cc4718146068575b5f5ffd5b60" +
	"455f5481565b60405190815260200160405180910390f35b6066606236600460" +
	"73565b5f55565b005b606660015f81815580fd5b5f602082840312156082575f" +
	"5ffd5b503591905056"

const proxyCode = "608060405234801561000f575f5ffd5b5060043610610029575f3560e01c8063" +
	"522bb7041461002d575b5f5ffd5b61004061003b366004610159565b61005256" +
	"5b60405190815260200160405180910390f35b6040516360fe47b160e01b8152" +
	"602a60048201525f906001600160a01b038316906360fe47b1906024015f6040" +
	"51808303815f87803b158015610093575f5ffd5b505af11580156100a5573d5f" +
	"5f3e3d5ffd5b50505050816001600160a01b031663a9cc47186040518163ffff" +
	"ffff1660e01b81526004015f604051808303815f87803b1580156100e1575f5f" +
	"fd5b505af19250505080156100f2575060015b50816001600160a01b0316630c" +
	"55699c6040518163ffffffff1660e01b8152600401602060405180830381865a" +
	"fa15801561012f573d5f5f3e3d5ffd5b505050506040513d601f19601f820116" +
	"820180604052508101906101539190610186565b92915050565b5f6020828403" +
	"1215610169575f5ffd5b81356001600160a01b038116811461017f575f5ffd5b" +
	"9392505050565b5f60208284031215610196575f5ffd5b505191905056"

func TestCallBetweenContracts(t *testing.T) {
	target, _ := hex.DecodeString(targetCode)
	proxy, _ := hex.DecodeString(proxyCode)
	targetAddr, proxyAddr := state.Address{19: 0xaa}, state.Address{19: 0xbb}
	s := state.State{
		targetAddr: {Code: target},
		proxyAddr:  {Code: proxy},
	}

	input := make([]byte, 36)
	selector := crypto.Keccak256([]byte("run(address)"))
	copy(input, selector[:4])
	copy(input[16:], targetAddr[:])

	f := Frame{Code: proxy, Gas: 200_000, Input: input, State: state.NewDB(s), Address: proxyAddr}
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	// set(42) est conservé, l'écriture de fail() est annulée.
	got := new(uint256.Int).SetBytes(f.Output)
	if got.Uint64() != 42 {
		t.Errorf("obtenu %v, attendu 42", got)
	}
}

func TestStaticCallCannotWrite(t *testing.T) {
	writer := state.Address{19: 0xaa}
	s := state.State{writer: {Code: []byte{PUSH1, 1, PUSH0, SSTORE}}}
	f := newFrame(s,
		PUSH0, PUSH0, PUSH0, PUSH0, // sortie et entrée vides
		PUSH1, 0xaa, PUSH2, 0xff, 0xff, STATICCALL,
	)
	if err := f.Run(); err != nil {
		t.Fatal(err)
	}
	ok, _ := f.Stack.pop()
	if !ok.IsZero() || s[writer].Storage[crypto.Hash{}] != (crypto.Hash{}) {
		t.Error("l'appel devait échouer sans rien écrire")
	}
}
