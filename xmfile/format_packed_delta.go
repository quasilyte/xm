package xmfile

import "encoding/binary"

func decodeDeltaPacked(dst, encoded []byte, is16bit bool) []byte {
	if is16bit {
		var v int16
		for i := 0; i < len(encoded)-1; i += 2 {
			v += int16(binary.LittleEndian.Uint16(encoded[i:]))
			dst = binary.LittleEndian.AppendUint16(dst, uint16(v))
		}
		return dst
	}

	var v int8
	for _, delta := range encoded {
		v += int8(delta)
		dst = append(dst, byte(v))
	}
	return dst
}
