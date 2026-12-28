package rlp

// DecodeFirst décode le premier élément et tolère des octets après lui,
// comme le demandent les messages de la poignée de main (EIP-8).
func DecodeFirst(input []byte) (Item, []byte, error) { return decodeItem(input, 0) }
