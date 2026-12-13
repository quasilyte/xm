package xmfile

import (
	"errors"
	"strings"
	"testing"
)

func newExampleModule() *Module {
	m := &Module{
		NumChannels:     2,
		Flags:           1,
		DefaultTempo:    6,
		DefaultBPM:      125,
		PatternOrder:    []uint8{0, 1},
		RestartPosition: 0,
	}

	for i := 0; i < 2; i++ {
		pat := Pattern{Rows: make([]PatternRow, 4)}
		for j := range pat.Rows {
			pat.Rows[j].Notes = make([]PatternNote, m.NumChannels)
		}
		m.Patterns = append(m.Patterns, pat)
	}

	m.Instruments = []Instrument{{
		Name:                 "inst",
		KeymapAssignments:    make([]byte, 96),
		EnvelopeVolume:       []EnvelopePoint{{X: 0, Y: 64}, {X: 10, Y: 32}, {X: 20, Y: 0}},
		VolumeFlags:          0b111,
		VolumeSustainPoint:   1,
		VolumeLoopStartPoint: 1,
		VolumeLoopEndPoint:   2,
		Samples: []InstrumentSample{{
			Name:        "smp",
			Volume:      64,
			LoopType:    SampleLoopForward,
			LoopStart:   2,
			LoopLength:  6,
			encodedData: make([]byte, 8),
		}},
	}}
	return m
}

func TestValidate(t *testing.T) {
	if err := Validate(newExampleModule()); err != nil {
		t.Fatalf("valid module: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(m *Module)
		want   string // The full Error() text
	}{
		{
			"Channels",
			func(m *Module) { m.NumChannels = 33 },
			"invalid number of channels: 33",
		},
		{
			"OrderRef",
			func(m *Module) { m.PatternOrder[1] = 5 },
			"order[1] refers to non-existing pattern 5",
		},
		{
			"EmptyOrder",
			func(m *Module) { m.PatternOrder = nil },
			"invalid song length: 0",
		},
		{
			"Restart",
			func(m *Module) { m.RestartPosition = 2 },
			"restart position 2",
		},
		{
			"Tempo",
			func(m *Module) { m.DefaultTempo = 0 },
			"invalid default tempo: 0",
		},
		{
			"Bpm",
			func(m *Module) { m.DefaultBPM = 20 },
			"invalid default BPM: 20",
		},
		{
			"RowsZero",
			func(m *Module) { m.Patterns[1].Rows = nil },
			"pattern 1: pattern should have rows",
		},
		{
			"RowsTooMany",
			func(m *Module) { m.Patterns[0].Rows = make([]PatternRow, MaxRows+1) },
			"pattern 0: pattern ",
		},
		{
			"RowWidth",
			func(m *Module) { m.Patterns[1].Rows[2].Notes = make([]PatternNote, 3) },
			"pattern 1: row 2: want 2 notes, have 3",
		},
		{
			"Note",
			func(m *Module) { m.Patterns[0].Rows[3].Notes[1].Note = 98 },
			"pattern 0: row 3: channel 1: note 98 is out of range",
		},
		{
			"Volume",
			func(m *Module) { m.Patterns[0].Rows[0].Notes[0].Volume = 0x05 },
			"pattern 0: row 0: channel 0: invalid volume column value: 0x05",
		},
		{
			"Effect",
			func(m *Module) { m.Patterns[0].Rows[0].Notes[1].EffectType = 0x22 },
			"pattern 0: row 0: channel 1: invalid effect type: 0x22",
		},
		{
			"KeymapLen",
			func(m *Module) { m.Instruments[0].KeymapAssignments = nil },
			"instrument 0: keymap assignments length is 0",
		},
		{
			"KeymapRef",
			func(m *Module) { m.Instruments[0].KeymapAssignments[7] = 1 },
			"instrument 0: keymap assignment for note 7 refers to non-existing sample 1",
		},
		{
			"InstName",
			func(m *Module) { m.Instruments[0].Name = strings.Repeat("x", 23) },
			"instrument 0: name is too long",
		},
		{
			"Fadeout",
			func(m *Module) { m.Instruments[0].VolumeFadeout = 0x1000 },
			"instrument 0: invalid volume fadeout: 4096",
		},
		{
			"EnvPoints",
			func(m *Module) { m.Instruments[0].EnvelopePanning = make([]EnvelopePoint, 13) },
			"instrument 0: panning envelope has too many points: 13",
		},
		{
			"EnvXOrder",
			func(m *Module) { m.Instruments[0].EnvelopeVolume[1].X = 0 },
			"instrument 0: volume envelope point 1: X must be greater",
		},
		{
			"EnvSustain",
			func(m *Module) { m.Instruments[0].VolumeSustainPoint = 3 },
			"instrument 0: volume envelope sustain point 3 is out of range",
		},
		{
			"EnvLoop",
			func(m *Module) { m.Instruments[0].VolumeLoopStartPoint = 2; m.Instruments[0].VolumeLoopEndPoint = 1 },
			"instrument 0: volume envelope loop start 2 is after its end 1",
		},
		{
			"SampleLoop",
			func(m *Module) { m.Instruments[0].Samples[0].LoopLength = 7 },
			"instrument 0: sample 0: loop [2, 9) is outside of the sample data (8 bytes)",
		},
		{
			"Sample16bit",
			func(m *Module) {
				m.Instruments[0].Samples[0].Format = SampleFormatDeltaPacked16
				m.Instruments[0].Samples[0].encodedData = make([]byte, 7)
			},
			"instrument 0: sample 0: 16-bit sample has an odd data size (7)",
		},
		{
			"SampleName",
			func(m *Module) { m.Instruments[0].Samples[0].Name = strings.Repeat("x", 23) },
			"instrument 0: sample 0: name is too long",
		},
		{
			"SampleVolume",
			func(m *Module) { m.Instruments[0].Samples[0].Volume = 65 },
			"instrument 0: sample 0: invalid volume: 65",
		},
		{
			"TooManySamples",
			func(m *Module) { m.Instruments[0].Samples = make([]InstrumentSample, 17) },
			"instrument 0: too many samples: 17",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := newExampleModule()
			test.mutate(m)
			err := Validate(m)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("unexpected error type %T", err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want an error containing %q, got:\n%v", test.want, err)
			}
		})
	}
}
