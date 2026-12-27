package evm

import (
	"errors"
	"fmt"

	"elgo/state"

	"github.com/holiman/uint256"
)

var (
	ErrOutOfGas      = errors.New("evm: plus assez de gas")
	ErrInvalidOpcode = errors.New("evm: opcode non géré")
	ErrReverted      = errors.New("evm: exécution annulée (REVERT)")
)

// Frame est l'état d'une exécution.
type Frame struct {
	Code  []byte
	Gas   uint64
	Stack Stack

	State   *state.DB
	Address state.Address // le contrat en cours d'exécution

	Caller   state.Address // qui appelle ce contrat
	Origin   state.Address // qui a signé la transaction
	Value    uint256.Int   // wei envoyés
	Input    []byte        // les "calldata"
	GasPrice uint256.Int

	Memory []byte
	Output []byte // ce que RETURN a renvoyé

	ReturnData []byte // retour du dernier appel

	Block *Block

	depth     int
	static    bool
	pc        int // position de la prochaine instruction
	halted    bool
	jumpDests []bool
}

// Run exécute le code. En cas d'échec, les changements d'état sont annulés.
// REVERT conserve le gas restant ; les autres erreurs le consomment en entier.
func (f *Frame) Run() error {
	var snapshot int
	if f.State != nil {
		snapshot = f.State.Snapshot()
	}
	err := f.loop()
	if err == nil {
		return nil
	}
	if f.State != nil {
		f.State.Revert(snapshot)
	}
	if !errors.Is(err, ErrReverted) {
		f.Gas = 0
	}
	return err
}

func (f *Frame) loop() error {
	// Arriver à la fin du code équivaut à STOP.
	for !f.halted && f.pc < len(f.Code) {
		op := f.Code[f.pc]
		f.pc++

		if op == STOP {
			return nil
		}
		if err := f.step(op); err != nil {
			return err
		}
	}
	return nil
}

// step exécute une instruction.
func (f *Frame) step(op byte) error {
	if b, ok := binaryOps[op]; ok {
		return f.binary(b)
	}
	switch {
	case op == EXP:
		return f.exp()
	case op == KECCAK256:
		return f.keccak()
	case op == ADDRESS:
		return f.pushWord(f.Address[:])
	case op == ORIGIN:
		return f.pushWord(f.Origin[:])
	case op == CALLER:
		return f.pushWord(f.Caller[:])
	case op == CALLVALUE:
		return f.pushWord(f.Value.Bytes())
	case op == GASPRICE:
		return f.pushWord(f.GasPrice.Bytes())
	case op == CALLDATALOAD:
		return f.calldataload()
	case op == CALLDATASIZE:
		return f.pushValue(func() uint64 { return uint64(len(f.Input)) })
	case op == CALLDATACOPY:
		return f.copyToMemory(f.Input)
	case op == CODESIZE:
		return f.pushValue(func() uint64 { return uint64(len(f.Code)) })
	case op == CODECOPY:
		return f.copyToMemory(f.Code)
	case op >= LOG0 && op <= LOG4:
		return f.log(int(op - LOG0))
	case op == INVALID:
		return ErrInvalidOpcode
	case op == CLZ:
		return f.clz()
	case op == BALANCE:
		return f.balance()
	case op == SELFBALANCE:
		return f.selfbalance()
	case op == EXTCODECOPY:
		return f.extcodecopy()
	case op == EXTCODEHASH:
		return f.extcodehash()
	case op == TLOAD:
		return f.tload()
	case op == TSTORE:
		return f.tstore()
	case op == SELFDESTRUCT:
		return f.selfdestruct()
	case op == BLOCKHASH:
		return f.blockhash()
	case op == BLOBHASH:
		return f.blobhash()
	case op >= COINBASE && op <= BLOBBASEFEE:
		return f.blockInfo(op)
	case op == CREATE || op == CREATE2:
		return f.create(op)
	case op == CALL || op == CALLCODE || op == DELEGATECALL || op == STATICCALL:
		return f.call(op)
	case op == RETURNDATASIZE:
		return f.pushValue(func() uint64 { return uint64(len(f.ReturnData)) })
	case op == RETURNDATACOPY:
		return f.returndatacopy()
	case op == MCOPY:
		return f.mcopy()
	case op == EXTCODESIZE:
		return f.extcodesize()
	case op == SLOAD:
		return f.sload()
	case op == SSTORE:
		return f.sstore()
	case op == REVERT:
		if err := f.doReturn(); err != nil {
			return err
		}
		return ErrReverted
	case op == MLOAD:
		return f.mload()
	case op == MSTORE:
		return f.mstore(32)
	case op == MSTORE8:
		return f.mstore(1)
	case op == JUMP:
		return f.jump()
	case op == JUMPI:
		return f.jumpi()
	case op == JUMPDEST:
		return f.useGas(1)
	case op == PC:
		return f.pushValue(func() uint64 { return uint64(f.pc - 1) })
	case op == MSIZE:
		return f.pushValue(func() uint64 { return uint64(len(f.Memory)) })
	case op == GAS:
		return f.pushValue(func() uint64 { return f.Gas })
	case op == RETURN:
		return f.doReturn()
	case op == ISZERO:
		return f.unary(func(z, a *uint256.Int) { setBool(z, a.IsZero()) })
	case op == NOT:
		return f.unary(func(z, a *uint256.Int) { z.Not(a) })
	case op == ADDMOD || op == MULMOD:
		return f.modular(op)
	case op == POP:
		return f.popOp()
	case op >= PUSH0 && op <= PUSH32:
		return f.push(int(op - PUSH0))
	case op >= DUP1 && op <= DUP16:
		return f.dup(int(op-DUP1) + 1)
	case op >= SWAP1 && op <= SWAP16:
		return f.swap(int(op-SWAP1) + 1)
	}
	return fmt.Errorf("%w : 0x%02x", ErrInvalidOpcode, op)
}

// useGas débite le coût d'une instruction.
func (f *Frame) useGas(cost uint64) error {
	if f.Gas < cost {
		return ErrOutOfGas
	}
	f.Gas -= cost
	return nil
}
