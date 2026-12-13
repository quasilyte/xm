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

func encodeDeltaPacked(pcm []byte, is16bit bool) []byte {
	if len(pcm) == 0 {
		return nil
	}

	encoded := make([]byte, len(pcm))

	if is16bit {
		var prev uint16
		for i := 0; i < len(pcm)-1; i += 2 {
			v := binary.LittleEndian.Uint16(pcm[i:])
			binary.LittleEndian.PutUint16(encoded[i:], v-prev)
			prev = v
		}
		return encoded
	}

	var prev byte
	for i, v := range pcm {
		encoded[i] = v - prev
		prev = v
	}
	return encoded
}
