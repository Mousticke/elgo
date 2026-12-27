package rlp

// Encode ré-encode un élément décodé. Comme Decode n'accepte que la forme
// canonique, on retrouve exactement les octets d'origine.
func (it Item) Encode() []byte {
	if !it.IsList {
		return EncodeBytes(it.Data)
	}
	parts := make([][]byte, len(it.Items))
	for i, child := range it.Items {
		parts[i] = child.Encode()
	}
	return EncodeList(parts...)
}
