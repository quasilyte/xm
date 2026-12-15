package xmfile

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Encode encodes m as an XM file.
//
// The module is validated before any data is written.
// A zero Version is written as XM 1.04, which is the current
// XM format version used by this package.
func Encode(m *Module) ([]byte, error) {
	if err := Validate(m); err != nil {
		return nil, fmt.Errorf("validate module: %w", err)
	}

	var out bytes.Buffer
	writeHeader(&out, m)
	for i := range m.Patterns {
		writePattern(&out, &m.Patterns[i], m.NumChannels)
	}
	for _, inst := range m.Instruments {
		writeInstrument(&out, inst)
	}

	return out.Bytes(), nil
}

func writeHeader(out *bytes.Buffer, m *Module) {
	out.WriteString("Extended Module: ")
	writeFixedString(out, m.Name, 20)
	out.WriteByte(0x1a)
	writeFixedString(out, m.TrackerName, 20)

	version := uint16(m.Version.Major)<<8 | uint16(m.Version.Minor)
	if version == 0 {
		version = 0x01_04
	}
	writeUint16(out, version)

	// 20 bytes of header fields, then 256 order entries.
	writeUint32(out, 20+256)

	writeUint16(out, uint16(len(m.PatternOrder)))
	writeUint16(out, uint16(m.RestartPosition))
	writeUint16(out, uint16(m.NumChannels))
	writeUint16(out, uint16(len(m.Patterns)))
	writeUint16(out, uint16(len(m.Instruments)))
	writeUint16(out, m.Flags)
	writeUint16(out, uint16(m.DefaultTempo))
	writeUint16(out, uint16(m.DefaultBPM))

	out.Write(m.PatternOrder)
	for i := len(m.PatternOrder); i < 256; i++ {
		out.WriteByte(0)
	}
}

func writePattern(out *bytes.Buffer, pat *Pattern, numChannels int) {
	var packed bytes.Buffer
	isEmpty := pat.IsEmpty && len(pat.Rows) == 64 && patternHasNoNotes(pat)
	if !isEmpty {
		for i := range pat.Rows {
			for j := 0; j < numChannels; j++ {
				writePatternNote(&packed, pat.Rows[i].Notes[j])
			}
		}
	}

	numRows := len(pat.Rows)
	if isEmpty {
		numRows = 64
	}
	writeUint32(out, mandatoryHeaderLen)
	out.WriteByte(0) // Packing type (ignored by our parser)
	writeUint16(out, uint16(numRows))
	writeUint16(out, uint16(packed.Len()))
	out.Write(packed.Bytes())
}

func patternHasNoNotes(pat *Pattern) bool {
	for i := range pat.Rows {
		for _, note := range pat.Rows[i].Notes {
			if note != (PatternNote{}) {
				return false
			}
		}
	}
	return true
}

func writePatternNote(out *bytes.Buffer, note PatternNote) {
	var flags byte
	if note.Note != 0 {
		flags |= 1 << 0
	}
	if note.Instrument != 0 {
		flags |= 1 << 1
	}
	if note.Volume != 0 {
		flags |= 1 << 2
	}
	if note.EffectType != 0 {
		flags |= 1 << 3
	}
	if note.EffectParameter != 0 {
		flags |= 1 << 4
	}

	if flags == 0b11111 {
		out.WriteByte(note.Note)
		out.WriteByte(note.Instrument)
		out.WriteByte(note.Volume)
		out.WriteByte(note.EffectType)
		out.WriteByte(note.EffectParameter)
		return
	}

	// Write MSB, use a compact encoding.
	out.WriteByte(0b10000000 | flags)
	if flags&(1<<0) != 0 {
		out.WriteByte(note.Note)
	}
	if flags&(1<<1) != 0 {
		out.WriteByte(note.Instrument)
	}
	if flags&(1<<2) != 0 {
		out.WriteByte(note.Volume)
	}
	if flags&(1<<3) != 0 {
		out.WriteByte(note.EffectType)
	}
	if flags&(1<<4) != 0 {
		out.WriteByte(note.EffectParameter)
	}
}

func writeInstrument(out *bytes.Buffer, inst *Instrument) {
	if len(inst.Samples) == 0 {
		writeUint32(out, 29)
		writeFixedString(out, inst.Name, 22)
		out.WriteByte(0) // Instrument type (ignored by our parser)
		writeUint16(out, 0)
		return
	}

	writeUint32(out, 263)
	writeFixedString(out, inst.Name, 22)
	out.WriteByte(0) // Instrument type (ignored by our parser)
	writeUint16(out, uint16(len(inst.Samples)))
	writeUint32(out, 40) // Sample header size

	out.Write(inst.KeymapAssignments[:])
	writeEnvelopePoints(out, inst.EnvelopeVolume)
	writeEnvelopePoints(out, inst.EnvelopePanning)
	out.WriteByte(byte(len(inst.EnvelopeVolume)))
	out.WriteByte(byte(len(inst.EnvelopePanning)))
	out.WriteByte(inst.VolumeSustainPoint)
	out.WriteByte(inst.VolumeLoopStartPoint)
	out.WriteByte(inst.VolumeLoopEndPoint)
	out.WriteByte(inst.PanningSustainPoint)
	out.WriteByte(inst.PanningLoopStartPoint)
	out.WriteByte(inst.PanningLoopEndPoint)
	out.WriteByte(byte(inst.VolumeFlags))
	out.WriteByte(byte(inst.PanningFlags))
	out.WriteByte(byte(inst.VibratoType))
	out.WriteByte(inst.VibratoSweep)
	out.WriteByte(inst.VibratoDepth)
	out.WriteByte(inst.VibratoRate)
	writeUint16(out, inst.VolumeFadeout)
	out.Write(make([]byte, 22)) // Reserved instrument header bytes

	// XM stores all sample headers before the sample data.
	for i := range inst.Samples {
		writeSampleHeader(out, &inst.Samples[i])
	}
	for i := range inst.Samples {
		out.Write(inst.Samples[i].encodedData)
	}
}

func writeEnvelopePoints(out *bytes.Buffer, points []EnvelopePoint) {
	for i := 0; i < MaxEnvelopePoints; i++ {
		var point EnvelopePoint
		if i < len(points) {
			point = points[i]
		}
		writeUint16(out, point.X)
		writeUint16(out, point.Y)
	}
}

func writeSampleHeader(out *bytes.Buffer, sample *InstrumentSample) {
	writeUint32(out, uint32(len(sample.encodedData)))
	writeUint32(out, uint32(sample.LoopStart))
	writeUint32(out, uint32(sample.LoopLength))
	out.WriteByte(sample.Volume)
	out.WriteByte(byte(sample.Finetune))

	typeFlags := byte(sample.LoopType)
	if sample.Is16bit() {
		typeFlags |= 1 << 4
	}
	out.WriteByte(typeFlags)
	out.WriteByte(sample.Panning)
	out.WriteByte(byte(sample.RelativeNote))
	if sample.Format == SampleFormatADPCM {
		out.WriteByte(0xad)
	} else {
		out.WriteByte(0)
	}
	writeFixedString(out, sample.Name, 22)
}

func writeFixedString(out *bytes.Buffer, s string, size int) {
	out.WriteString(s)
	for i := len(s); i < size; i++ {
		out.WriteByte(0)
	}
}

func writeUint16(out *bytes.Buffer, v uint16) {
	var buf [2]byte
	binary.LittleEndian.PutUint16(buf[:], v)
	out.Write(buf[:])
}

func writeUint32(out *bytes.Buffer, v uint32) {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	out.Write(buf[:])
}
