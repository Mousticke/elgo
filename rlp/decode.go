package rlp

import "errors"

// Les erreurs possibles. Les déclarer ici permet de les reconnaître dans les tests.
var (
	ErrTruncated    = errors.New("rlp: données tronquées")
	ErrNonCanonical = errors.New("rlp: encodage non canonique")
	ErrTrailing     = errors.New("rlp: octets en trop")
	ErrTooDeep      = errors.New("rlp: trop de listes imbriquées")
)

// maxDepth est une protection de notre client contre les entrées hostiles.
const maxDepth = 1024

// Item est un élément décodé : une chaîne d'octets ou une liste.
type Item struct {
	IsList bool
	Data   []byte // rempli si c'est une chaîne
	Items  []Item // rempli si c'est une liste
}

// Decode décode exactement un élément, sans rien après.
func Decode(input []byte) (Item, error) {
	item, rest, err := decodeItem(input, 0)
	if err != nil {
		return Item{}, err
	}
	if len(rest) > 0 {
		return Item{}, ErrTrailing
	}
	return item, nil
}

// decodeItem décode le premier élément et renvoie aussi ce qui reste.
func decodeItem(in []byte, depth int) (Item, []byte, error) {
	if len(in) == 0 {
		return Item{}, nil, ErrTruncated
	}
	if depth > maxDepth {
		return Item{}, nil, ErrTooDeep
	}

	prefix := in[0]
	switch {
	case prefix < 0x80: // un octet qui se représente lui-même
		return Item{Data: in[:1]}, in[1:], nil

	case prefix < 0xc0: // chaîne
		payload, rest, err := split(in, 0x80)
		if err != nil {
			return Item{}, nil, err
		}
		// Un petit octet seul ne doit pas avoir de préfixe.
		if len(payload) == 1 && payload[0] < 0x80 {
			return Item{}, nil, ErrNonCanonical
		}
		return Item{Data: payload}, rest, nil

	default: // liste
		payload, rest, err := split(in, 0xc0)
		if err != nil {
			return Item{}, nil, err
		}
		list := Item{IsList: true}
		for len(payload) > 0 {
			var child Item
			child, payload, err = decodeItem(payload, depth+1)
			if err != nil {
				return Item{}, nil, err
			}
			list.Items = append(list.Items, child)
		}
		return list, rest, nil
	}
}

// split lit l'en-tête et sépare le contenu du reste.
func split(input []byte, offset byte) (payload, rest []byte, err error) {
	n := int(input[0] - offset)

	start := 1
	size := uint64(n)
	if n > 55 { // forme longue : n-55 octets donnent la taille
		lenLen := n - 55
		if len(input) < 1+lenLen {
			return nil, nil, ErrTruncated
		}

		if input[1] == 0 {
			return nil, nil, ErrNonCanonical
		}

		size = 0

		for _, b := range input[1 : 1+lenLen] {
			size = size<<8 | uint64(b)
		}
		if size <= 55 {
			return nil, nil, ErrNonCanonical
		}
		start += lenLen

	}

	// Comparer avant d'additionner évite un dépassement d'entier.
	if size > uint64(len(input)-start) {
		return nil, nil, ErrTruncated
	}
	end := start + int(size)
	return input[start:end], input[end:], nil
}
