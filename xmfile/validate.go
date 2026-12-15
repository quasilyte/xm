package xmfile

import (
	"fmt"
	"strings"
)

// The XM format limits.
const (
	MaxChannels             = 32
	MaxPatterns             = 256
	MaxRows                 = 256
	MaxSongLength           = 256
	MaxInstruments          = 128
	MaxSamplesPerInstrument = 16
	MaxEnvelopePoints       = 12
)

const (
	maxNameLength     = 20
	maxInstrumentName = 22
	maxSampleName     = 22
	maxNote           = 97 // 97 is a key-off
	maxEffectType     = 0x21
	maxEnvelopeValue  = 64
	maxVolumeFadeout  = 0xfff
)

// ValidationError describes the first problem found by Validate.
type ValidationError struct {
	// The problem location, -1 means "unknown" or "not applicable".
	Pattern int // m.Patterns[Pattern]
	Row     int // m.Patterns[Pattern].Rows[Row]
	Channel int // m.Patterns[Pattern].Rows[Row].Notes[Channel]

	Instrument int // m.Instruments[Instrument]
	Sample     int // m.Instruments[Instrument].Samples[Sample]

	Message string
}

func (e *ValidationError) Error() string {
	var parts []string
	if e.Pattern != -1 {
		parts = append(parts, fmt.Sprintf("pattern %d:", e.Pattern))
	}
	if e.Row != -1 {
		parts = append(parts, fmt.Sprintf("row %d:", e.Row))
	}
	if e.Channel != -1 {
		parts = append(parts, fmt.Sprintf("channel %d:", e.Channel))
	}
	if e.Instrument != -1 {
		parts = append(parts, fmt.Sprintf("instrument %d:", e.Instrument))
	}
	if e.Sample != -1 {
		parts = append(parts, fmt.Sprintf("sample %d:", e.Sample))
	}
	parts = append(parts, e.Message)
	return strings.Join(parts, " ")
}

type validator struct {
	module *Module

	currentPattern    int
	currentRow        int
	currentChannel    int
	currentInstrument int
	currentSample     int
}

// Validate checks that the module can be represented in the XM file format.
//
// It only checks the format constraints. For instance, it doesn't care whether
// a module can be played by our xm package player.
//
// It returns nil or the first problem found as a *ValidationError.
func Validate(m *Module) error {
	if m == nil {
		return &ValidationError{
			Pattern:    -1,
			Row:        -1,
			Channel:    -1,
			Instrument: -1,
			Sample:     -1,
			Message:    "module is nil",
		}
	}

	v := validator{module: m}
	v.resetLocation()
	if err := v.validate(); err != nil {
		return &ValidationError{
			Pattern:    v.currentPattern,
			Row:        v.currentRow,
			Channel:    v.currentChannel,
			Instrument: v.currentInstrument,
			Sample:     v.currentSample,
			Message:    err.Error(),
		}
	}
	return nil
}

func (v *validator) resetLocation() {
	v.currentPattern = -1
	v.currentRow = -1
	v.currentChannel = -1
	v.currentInstrument = -1
	v.currentSample = -1
}

func (v *validator) validate() error {
	if err := v.validateHeader(); err != nil {
		return err
	}

	for i := range v.module.Patterns {
		v.resetLocation()
		v.currentPattern = i
		if err := v.validatePattern(&v.module.Patterns[i]); err != nil {
			return err
		}
	}

	for i := range v.module.Instruments {
		v.resetLocation()
		v.currentInstrument = i
		if v.module.Instruments[i] == nil {
			return fmt.Errorf("instrument is nil")
		}
		if err := v.validateInstrument(v.module.Instruments[i]); err != nil {
			return err
		}
	}

	return nil
}

func (v *validator) validateHeader() error {
	m := v.module

	if len(m.Name) > maxNameLength {
		return fmt.Errorf("module name is too long (%d > %d)", len(m.Name), maxNameLength)
	}
	if len(m.TrackerName) > maxNameLength {
		return fmt.Errorf("tracker name is too long (%d > %d)", len(m.TrackerName), maxNameLength)
	}

	if m.NumChannels < 1 || m.NumChannels > MaxChannels {
		return fmt.Errorf("invalid number of channels: %d (want 1 ... %d)", m.NumChannels, MaxChannels)
	}
	if len(m.Patterns) > MaxPatterns {
		return fmt.Errorf("too many patterns: %d (max %d)", len(m.Patterns), MaxPatterns)
	}
	if len(m.Instruments) > MaxInstruments {
		return fmt.Errorf("too many instruments: %d (max %d)", len(m.Instruments), MaxInstruments)
	}

	if len(m.PatternOrder) < 1 || len(m.PatternOrder) > MaxSongLength {
		return fmt.Errorf("invalid song length: %d (want 1 ... %d)", len(m.PatternOrder), MaxSongLength)
	}
	for i, patternIndex := range m.PatternOrder {
		if int(patternIndex) >= len(m.Patterns) {
			return fmt.Errorf("order[%d] refers to non-existing pattern %d", i, patternIndex)
		}
	}
	if m.RestartPosition < 0 || m.RestartPosition >= len(m.PatternOrder) {
		return fmt.Errorf("restart position %d is outside of the pattern order (length %d)",
			m.RestartPosition, len(m.PatternOrder))
	}

	if m.DefaultTempo < 1 || m.DefaultTempo > 31 {
		return fmt.Errorf("invalid default tempo: %d (want 1 ... 31)", m.DefaultTempo)
	}
	if m.DefaultBPM < 32 || m.DefaultBPM > 255 {
		return fmt.Errorf("invalid default BPM: %d (want 32 ... 255)", m.DefaultBPM)
	}

	return nil
}

func (v *validator) validatePattern(p *Pattern) error {
	if len(p.Rows) == 0 {
		return fmt.Errorf("pattern should have rows")
	}
	if len(p.Rows) > MaxRows {
		return fmt.Errorf("pattern has too many rows (max %d)", MaxRows)
	}

	for i, row := range p.Rows {
		v.currentRow = i
		v.currentChannel = -1
		if len(row.Notes) != v.module.NumChannels {
			return fmt.Errorf("want %d notes, have %d", v.module.NumChannels, len(row.Notes))
		}
		for j, note := range row.Notes {
			v.currentChannel = j
			if err := v.validateNote(note); err != nil {
				return err
			}
		}
	}

	return nil
}

func (v *validator) validateNote(n PatternNote) error {
	if n.Note > maxNote {
		return fmt.Errorf("note %d is out of range (max %d)", n.Note, maxNote)
	}
	if n.Instrument > MaxInstruments {
		return fmt.Errorf("instrument %d is out of range (max %d)", n.Instrument, MaxInstruments)
	}
	// Volume column values: 0x00 is "empty", 0x10-0x50 is a volume,
	// 0x60-0xff are the volume column effects.
	if n.Volume != 0 && (n.Volume < 0x10 || (n.Volume > 0x50 && n.Volume < 0x60)) {
		return fmt.Errorf("invalid volume column value: 0x%02x", n.Volume)
	}
	if n.EffectType > maxEffectType {
		return fmt.Errorf("invalid effect type: 0x%02x (max 0x%02x)", n.EffectType, maxEffectType)
	}
	return nil
}

func (v *validator) validateInstrument(inst *Instrument) error {
	if len(inst.Name) > maxInstrumentName {
		return fmt.Errorf("name is too long (max %d)", maxInstrumentName)
	}
	if len(inst.Samples) > MaxSamplesPerInstrument {
		return fmt.Errorf("too many samples: %d (max %d)", len(inst.Samples), MaxSamplesPerInstrument)
	}

	// An instrument without samples is encoded as a short header,
	// none of the fields below are stored for it.
	if len(inst.Samples) == 0 {
		return nil
	}

	for i, sampleIndex := range inst.KeymapAssignments {
		if int(sampleIndex) >= len(inst.Samples) {
			return fmt.Errorf("keymap assignment for note %d refers to non-existing sample %d", i, sampleIndex)
		}
	}

	{
		err := v.validateEnvelope("volume",
			inst.EnvelopeVolume, inst.VolumeFlags,
			inst.VolumeSustainPoint, inst.VolumeLoopStartPoint, inst.VolumeLoopEndPoint)
		if err != nil {
			return err
		}
	}
	{
		err := v.validateEnvelope("panning",
			inst.EnvelopePanning, inst.PanningFlags,
			inst.PanningSustainPoint, inst.PanningLoopStartPoint, inst.PanningLoopEndPoint)
		if err != nil {
			return err
		}
	}

	if inst.VibratoType > 3 {
		return fmt.Errorf("invalid vibrato type: %d (want 0 ... 3)", inst.VibratoType)
	}
	if inst.VibratoDepth > 15 {
		return fmt.Errorf("invalid vibrato depth: %d (want 0 ... 15)", inst.VibratoDepth)
	}
	if inst.VibratoRate > 63 {
		return fmt.Errorf("invalid vibrato rate: %d (want 0 ... 63)", inst.VibratoRate)
	}
	if inst.VolumeFadeout > maxVolumeFadeout {
		return fmt.Errorf("invalid volume fadeout: %d (max %d)", inst.VolumeFadeout, maxVolumeFadeout)
	}

	for i := range inst.Samples {
		v.currentSample = i
		if err := v.validateSample(&inst.Samples[i]); err != nil {
			return err
		}
	}

	return nil
}

func (v *validator) validateEnvelope(name string, points []EnvelopePoint, flags EnvelopeFlags, sustain, loopStart, loopEnd uint8) error {
	if len(points) > MaxEnvelopePoints {
		return fmt.Errorf("%s envelope has too many points: %d (max %d)", name, len(points), MaxEnvelopePoints)
	}
	for i, pt := range points {
		if pt.Y > maxEnvelopeValue {
			return fmt.Errorf("%s envelope point %d: Y is %d (max %d)", name, i, pt.Y, maxEnvelopeValue)
		}
		if i > 0 && pt.X <= points[i-1].X {
			return fmt.Errorf("%s envelope point %d: X must be greater than the previous point X", name, i)
		}
	}

	if !flags.IsOn() {
		return nil
	}
	if len(points) == 0 {
		return fmt.Errorf("%s envelope is enabled, but it has no points", name)
	}

	if flags.SustainEnabled() && int(sustain) >= len(points) {
		return fmt.Errorf("%s envelope sustain point %d is out of range (%d points)", name, sustain, len(points))
	}
	if flags.LoopEnabled() {
		if int(loopStart) >= len(points) || int(loopEnd) >= len(points) {
			return fmt.Errorf("%s envelope loop points %d-%d are out of range (%d points)", name, loopStart, loopEnd, len(points))
		}
		if loopStart > loopEnd {
			return fmt.Errorf("%s envelope loop start %d is after its end %d", name, loopStart, loopEnd)
		}
	}

	return nil
}

func (v *validator) validateSample(s *InstrumentSample) error {
	if len(s.Name) > maxSampleName {
		return fmt.Errorf("name is too long (max %d)", maxSampleName)
	}

	switch s.LoopType {
	case SampleLoopNone, SampleLoopForward, SampleLoopPingPong:
		// OK.
	default:
		return fmt.Errorf("unknown loop type: %d", s.LoopType)
	}

	switch s.Format {
	case SampleFormatDeltaPacked8, SampleFormatDeltaPacked16, SampleFormatADPCM:
		// OK.
	default:
		return fmt.Errorf("unknown sample format: %d", s.Format)
	}

	if s.Volume > 64 {
		return fmt.Errorf("invalid volume: %d (max 64)", s.Volume)
	}
	if s.RelativeNote < -96 || s.RelativeNote > 95 {
		return fmt.Errorf("invalid relative note: %d (want -96 ... 95)", s.RelativeNote)
	}

	size := s.PCMSize()
	if s.Is16bit() && size%2 != 0 {
		return fmt.Errorf("16-bit sample has an odd data size (%d)", size)
	}
	if s.LoopType != SampleLoopNone {
		if s.LoopStart < 0 || s.LoopLength < 0 {
			return fmt.Errorf("negative loop start or length (%d, %d)", s.LoopStart, s.LoopLength)
		}
		if loopEnd := int64(s.LoopStart) + int64(s.LoopLength); loopEnd > int64(size) {
			return fmt.Errorf("loop [%d, %d) is outside of the sample data (%d bytes)", s.LoopStart, loopEnd, size)
		}
	}

	return nil
}
