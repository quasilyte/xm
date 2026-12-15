package xmfile

import (
	"fmt"
	"io"
)

// ParserConfig customizes parser behavior.
type ParserConfig struct {
	// NeedStrings tells whether this parser needs to load optional strings
	// like instrument names. String loading usually means more allocations.
	NeedStrings bool
}

// Parser implements XM file decoding.
//
// It's optimized for multi-use: if you need to load more than one XM module,
// use the same parser to do so.
// See Parse method comments to learn more details.
type Parser struct {
	impl *parser
}

// NewParser creates a ready-to-use XM parser.
// The specified config will be used for all Parse calls.
func NewParser(config ParserConfig) *Parser {
	return &Parser{
		impl: newParser(config),
	}
}

// ParseFromBytes is like Parse, but it uses the byte slide directly.
func (p *Parser) ParseFromBytes(data []byte) (*Module, error) {
	err := p.impl.Parse(data)
	return &p.impl.module, err
}

// Parse decodes the XM module file.
//
// Note that calling Parse again invalidates previously returned module.
// This allows a better memory-reuse inside the parser for multi-use cases.
// If you want to keep more than one module object at time, perform deep cloning.
func (p *Parser) Parse(r io.Reader) (*Module, error) {
	// TODO: may want to re-use data buffer between the Parse calls.
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read data: %w", err)
	}
	return p.ParseFromBytes(data)
}

// Version is an XM file format version.
//
// This package is designed for 1.4, so any other
// version is not guaranteed to work.
type Version struct {
	Minor int
	Major int
}

// Module is a parsed XM file contents.
// This is a raw module format that is not optimized for playback.
type Module struct {
	Name string

	TrackerName string

	Version Version

	RestartPosition int

	NumChannels int

	// 0 - Amiga
	// 1 - Linear
	Flags uint16

	DefaultTempo int
	DefaultBPM   int

	// PatternOrder is the song order table.
	// Its length is the song length.
	PatternOrder []uint8

	Patterns []Pattern

	// This pattern is generated only once and then used for every empty pattern in Patterns.
	EmptyPattern Pattern

	Instruments []*Instrument
}

type Pattern struct {
	// Whether this pattern is an auto-generated empty pattern.
	IsEmpty bool

	Rows []PatternRow
}

type PatternRow struct {
	Notes []PatternNote
}

type PatternNote struct {
	Note            uint8
	Instrument      uint8
	Volume          uint8
	EffectType      uint8
	EffectParameter uint8
}

type Instrument struct {
	Name string

	KeymapAssignments [96]byte
	EnvelopeVolume    []EnvelopePoint
	EnvelopePanning   []EnvelopePoint

	VolumeSustainPoint    uint8
	VolumeLoopStartPoint  uint8
	VolumeLoopEndPoint    uint8
	PanningSustainPoint   uint8
	PanningLoopStartPoint uint8
	PanningLoopEndPoint   uint8

	VolumeFlags  EnvelopeFlags
	PanningFlags EnvelopeFlags

	VibratoType  VibratoType
	VibratoSweep uint8
	VibratoDepth uint8
	VibratoRate  uint8

	VolumeFadeout uint16

	Samples []InstrumentSample
}

type EnvelopePoint struct {
	X uint16
	Y uint16
}

type InstrumentSample struct {
	Name string

	LoopStart  int32
	LoopLength int32
	LoopType   SampleLoopType

	Volume       uint8
	Finetune     int8
	Panning      uint8
	RelativeNote int8
	Format       SampleFormat

	// encodedData is the sample data as it's stored in the XM file:
	// either delta-packed or ADPCM, depending on Format.
	encodedData []uint8

	// decodedSize is the PCM size in bytes (it's only needed for ADPCM).
	decodedSize int32
}

// PCMSize returns the number of bytes that AppendPCM appends.
func (s *InstrumentSample) PCMSize() int {
	if s.Format == SampleFormatADPCM {
		return int(s.decodedSize)
	}
	return len(s.encodedData)
}

// Is16bit reports whether the sample data is 16-bit (otherwise it's 8-bit).
func (s *InstrumentSample) Is16bit() bool {
	return s.Format.Is16bit()
}

// SetPCM encodes the PCM data into the specified format and assigns it as a sample data.
//
// The PCM data is signed 8-bit or signed little-endian 16-bit,
// depending on the format. The pcm slice is not retained.
//
// On error, the sample is left unchanged.
func (s *InstrumentSample) SetPCM(format SampleFormat, pcm []byte) error {
	if int64(len(pcm)) > 1<<31-1 {
		return fmt.Errorf("PCM data is too big (%d bytes)", len(pcm))
	}
	if format.Is16bit() && len(pcm)%2 != 0 {
		return fmt.Errorf("16-bit PCM data has an odd size (%d bytes)", len(pcm))
	}

	switch format {
	case SampleFormatDeltaPacked8, SampleFormatDeltaPacked16:
		s.encodedData = encodeDeltaPacked(pcm, format.Is16bit())
		s.decodedSize = 0 // Irrelevant for delta packing
	case SampleFormatADPCM:
		s.encodedData = encodeADPCM(pcm)
		s.decodedSize = int32(len(pcm))
	default:
		return fmt.Errorf("unknown sample format: %d", format)
	}
	s.Format = format

	return nil
}

// AppendPCM decodes the sample data and appends the result to dst.
// The result is signed 8-bit or signed little-endian 16-bit PCM.
//
// The InstrumentSample should be properly initialized and
// have correct Format set.
func (s *InstrumentSample) AppendPCM(dst []byte) []byte {
	switch s.Format {
	case SampleFormatADPCM:
		return decodeADPCM(dst, s.encodedData, int(s.decodedSize))

	default:
		return decodeDeltaPacked(dst, s.encodedData, s.Is16bit())
	}
}

type VibratoType uint8

const (
	VibratoSine VibratoType = iota
	VibratoSquare
	VibratoRampDown
	VibratoRampUp
)

type SampleLoopType uint8

const (
	SampleLoopNone SampleLoopType = iota
	SampleLoopForward
	SampleLoopPingPong
	SampleLoopUnknown
)

type EnvelopeFlags uint8

func (f EnvelopeFlags) IsOn() bool {
	return f&(1<<0) != 0
}

func (f EnvelopeFlags) SustainEnabled() bool {
	return f&(1<<1) != 0
}

func (f EnvelopeFlags) LoopEnabled() bool {
	return f&(1<<2) != 0
}

// SampleFormat describes the sample PCM bytes encoding format
// for the XM file.
//
// The delta packed formats are lossless. The ADPCM format is lossy,
// so AppendPCM may return slightly different data afterwards.
// An ADPCM sample with an odd number of points gets a padding point
// after it's written and parsed again.
type SampleFormat uint8

const (
	// SampleFormatDeltaPacked8 is a 8-bit delta packed sample.
	SampleFormatDeltaPacked8 SampleFormat = iota
	// SampleFormatDeltaPacked16 is a 16-bit delta packed sample.
	SampleFormatDeltaPacked16
	// SampleFormatADPCM is a ModPlug 4-bit ADPCM encoded 8-bit sample.
	// There is no 16-bit ADPCM variant.
	SampleFormatADPCM
)

// Is16bit reports whether the format stores 16-bit samples (otherwise it's 8-bit).
func (f SampleFormat) Is16bit() bool {
	return f == SampleFormatDeltaPacked16
}
