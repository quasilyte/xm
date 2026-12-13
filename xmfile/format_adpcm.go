package xmfile

// The ModPlug 4-bit ADPCM format implementation.
//
// An encoded sample is a 16-byte delta table followed by one 4-bit table
// index per PCM sample (two per byte, the low nibble goes first).

// The table that's recommended by the XM file format specification.
var adpcmDefaultTable = [...]int8{
	// 00 01 02 04 08 10 20 40 FF FE FC F8 F0 E0 D0 C0
	0, 1, 2, 4, 8, 16, 32, 64, -1, -2, -4, -8, -16, -32, -48, -64,
}

func adpcmEncodedSize(numSamples int) int {
	if numSamples == 0 {
		return 0
	}
	return len(adpcmDefaultTable) + (numSamples+1)/2
}

// encodeADPCM picks the index that brings the decoded value closest to every sample.
func encodeADPCM(pcm []byte) []byte {
	if len(pcm) == 0 {
		return nil
	}

	encoded := make([]byte, len(adpcmDefaultTable), adpcmEncodedSize(len(pcm)))
	for i, delta := range adpcmDefaultTable {
		encoded[i] = byte(delta)
	}

	var decoded int8
	for i, v := range pcm {
		target := int(int8(v))
		bestIndex := 0
		bestDist := 1 << 30
		for index, delta := range adpcmDefaultTable {
			dist := abs(int(decoded+delta) - target)
			if dist < bestDist {
				bestIndex = index
				bestDist = dist
			}
		}
		decoded += adpcmDefaultTable[bestIndex]

		if i%2 == 0 {
			encoded = append(encoded, byte(bestIndex))
		} else {
			encoded[len(encoded)-1] |= byte(bestIndex) << 4
		}
	}

	return encoded
}

func decodeADPCM(dst, encoded []byte, numSamples int) []byte {
	if numSamples == 0 {
		return dst
	}

	table := encoded[:len(adpcmDefaultTable)]
	indexes := encoded[len(adpcmDefaultTable):]
	var decoded int8
	for i := 0; i < numSamples; i++ {
		index := indexes[i/2]
		if i%2 == 0 {
			index &= 0x0f
		} else {
			index >>= 4
		}
		decoded += int8(table[index])
		dst = append(dst, byte(decoded))
	}
	return dst
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
