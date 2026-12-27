package evm

import "github.com/holiman/uint256"

// Au-delà de cette taille, le coût en gas ne tiendrait plus dans un uint64.
const maxMemory = 0x1FFFFFFFE0

// memoryCost est le coût total d'une mémoire de n mots de 32 octets.
func memoryCost(words uint64) uint64 {
	return 3*words + words*words/512
}

// expand agrandit la mémoire pour accéder à [offset, offset+size[,
// fait payer l'agrandissement et renvoie la zone demandée.
func (f *Frame) expand(offset, size uint256.Int) ([]byte, error) {
	if size.IsZero() {
		return nil, nil // un accès vide ne coûte rien
	}
	if !offset.IsUint64() || !size.IsUint64() ||
		offset.Uint64() > maxMemory || size.Uint64() > maxMemory-offset.Uint64() {
		return nil, ErrOutOfGas
	}
	start := offset.Uint64()
	end := start + size.Uint64()

	if end > uint64(len(f.Memory)) {
		words := (end + 31) / 32
		old := uint64(len(f.Memory)) / 32
		// On ne paie que la différence.
		if err := f.useGas(memoryCost(words) - memoryCost(old)); err != nil {
			return nil, err
		}
		f.Memory = append(f.Memory, make([]byte, words*32-uint64(len(f.Memory)))...)
	}
	return f.Memory[start:end], nil
}

func (f *Frame) mload() error {
	if err := f.useGas(3); err != nil {
		return err
	}
	offset, err := f.Stack.pop()
	if err != nil {
		return err
	}
	word, err := f.expand(offset, *uint256.NewInt(32))
	if err != nil {
		return err
	}
	var v uint256.Int
	v.SetBytes(word)
	return f.Stack.push(v)
}

// mstore écrit 32 octets (MSTORE) ou un seul (MSTORE8).
func (f *Frame) mstore(size uint64) error {
	if err := f.useGas(3); err != nil {
		return err
	}
	offset, err := f.Stack.pop()
	if err != nil {
		return err
	}
	value, err := f.Stack.pop()
	if err != nil {
		return err
	}
	dst, err := f.expand(offset, *uint256.NewInt(size))
	if err != nil {
		return err
	}
	b := value.Bytes32()
	copy(dst, b[32-size:])
	return nil
}
