// Package evm est la machine virtuelle d'Ethereum.
package evm

import (
	"errors"

	"github.com/holiman/uint256"
)

const maxStack = 1024

var (
	ErrStackUnderflow = errors.New("evm: pile vide")
	ErrStackOverflow  = errors.New("evm: pile pleine")
)

// Stack est la pile de mots de 256 bits.
type Stack struct {
	data []uint256.Int
}

func (s *Stack) push(v uint256.Int) error {
	if len(s.data) == maxStack {
		return ErrStackOverflow
	}
	s.data = append(s.data, v)
	return nil
}

func (s *Stack) pop() (uint256.Int, error) {
	if len(s.data) == 0 {
		return uint256.Int{}, ErrStackUnderflow
	}
	v := s.data[len(s.data)-1]
	s.data = s.data[:len(s.data)-1]
	return v, nil
}
