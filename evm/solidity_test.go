package evm

import (
	"encoding/hex"
	"testing"

	"elgo/crypto"
	"elgo/state"

	"github.com/holiman/uint256"
)

// Code d'exécution d'un compteur compilé par solc 0.8.30 (optimiseur actif) :
//
//	mapping(address => uint256) public counts;
//	event Incremented(address indexed who, uint256 value);
//	function increment(uint256 by) external {
//	    counts[msg.sender] += by;
//	    emit Incremented(msg.sender, counts[msg.sender]);
//	}
const counterCode = "608060405234801561000f575f5ffd5b5060043610610034575f3560e01c8063" +
	"0568e65e146100385780637cf5dab014610069575b5f5ffd5b61005761004636" +
	"60046100e5565b5f6020819052908152604090205481565b6040519081526020" +
	"0160405180910390f35b61007c610077366004610112565b61007e565b005b33" +
	"5f908152602081905260408120805483929061009c908490610129565b909155" +
	"5050335f81815260208181526040918290205491519182527f38ac789ed44572" +
	"701765277c4d0970f2db1c1a571ed39e84358095ae4eaa542091016040518091" +
	"0390a250565b5f602082840312156100f5575f5ffd5b81356001600160a01b03" +
	"8116811461010b575f5ffd5b9392505050565b5f60208284031215610122575f" +
	"5ffd5b5035919050565b8082018082111561014857634e487b7160e01b5f5260" +
	"1160045260245ffd5b9291505056"

func TestSolidityCounter(t *testing.T) {
	code, err := hex.DecodeString(counterCode)
	if err != nil {
		t.Fatal(err)
	}
	s := state.State{}
	caller := state.Address{19: 0xaa}

	// Appel de increment(5), deux fois : sélecteur puis argument.
	input := make([]byte, 36)
	selector := crypto.Keccak256([]byte("increment(uint256)"))
	copy(input, selector[:4])
	input[35] = 5

	var f Frame
	for range 2 {
		f = Frame{
			Code: code, Gas: 100_000, Input: input, Caller: caller,
			State: state.NewDB(s), Address: state.Address{1},
		}
		if err := f.Run(); err != nil {
			t.Fatal(err)
		}
	}

	// La case d'un mapping est keccak(clé . numéro de la variable).
	var key [64]byte
	copy(key[12:32], caller[:])
	stored := s[state.Address{1}].Storage[crypto.Keccak256(key[:])]
	if got := new(uint256.Int).SetBytes(stored[:]); got.Uint64() != 10 {
		t.Errorf("compteur : %v, attendu 10", got)
	}
	if len(f.State.Logs) != 1 || len(f.State.Logs[0].Topics) != 2 {
		t.Errorf("un log avec 2 topics attendu : %+v", f.State.Logs)
	}
}
