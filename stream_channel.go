package xm

import (
	"github.com/quasilyte/xm/xmfile"
)

const (
	// maxRampPoints is the largest rampPointsFor value among the supported rates.
	maxRampPoints = 35
)

type streamChannel struct {
	// These values are used in the hottest code path (readTick).
	// Keep them closer to the head of the struct.
	computedVolume [2]float64
	targetVolume   [2]float64
	sampleOffset   float64

	// Note-related data.
	inst       *instrument
	note       *patternNote
	period     float64
	sampleStep float64
	effect     effectKey
	keyOn      bool

	panning float64

	volume        float64
	fadeoutVolume float64

	// Ramping state.
	rampFrame   uint
	rampSamples [maxRampPoints]float64

	// Arpeggio effect state.
	arpeggioRunning    bool
	arpeggioNoteOffset float64

	panningSlideValue      float64
	volumeSlideValue       float64
	globalVolumeSlideValue float64
	portamentoUpValue      float64
	portamentoDownValue    float64

	notePortamentoTargetPeriod float64
	notePortamentoValue        float64

	// Vibrato effect state.
	vibratoRunning      bool
	vibratoPeriodOffset float64
	vibratoDepth        float64
	vibratoStep         uint8
	vibratoSpeed        uint8

	// Ping-pong loop state.
	reverse bool

	volumeEnvelope  envelopeRunner
	panningEnvelope envelopeRunner

	// This ID is needed mostly for debugging,
	// therefore we put it to the object's tail.
	id int
}

type envelopeRunner struct {
	envelope

	value float64
	frame int
}

func (ch *streamChannel) Reset() {
	*ch = streamChannel{}
}

func (ch *streamChannel) resetEnvelopes() {
	ch.fadeoutVolume = 1
	ch.volumeEnvelope.value = 1
	ch.volumeEnvelope.frame = 0
	ch.panningEnvelope.value = 0.5
	ch.panningEnvelope.frame = 0
}

func (ch *streamChannel) assignNote(n *patternNote, rampPoints int) {
	// Some sensible row note states:
	//
	//	[note] [instrument]
	//	no     no           keep playing the current note (if any)
	//	no     yes          "ghost instrument" (keeps the sample offset)
	//	yes    no           "ghost note" (keeps the volume)
	//	yes    yes          normal note play
	//
	// In practice, it's more complicated due to various effects
	// that may affect the logical consistency.

	ch.note = n
	ch.effect = n.effect
	noteKind := n.Kind()

	if noteKind == noteEmpty {
		return
	}

	hasNotePortamento := n.flags.Contains(noteHasNotePortamento)
	if !hasNotePortamento && noteKind == noteNormal {
		if n.flags.Contains(noteBadInstrument) {
			// Cut the current note.
			ch.inst = nil
			ch.volume = 0
		} else {
			// Read some trailing samples for the transition.
			if ch.inst == nil {
				ch.rampSamples = [maxRampPoints]float64{}
			} else {
				for i := 0; i < rampPoints; i++ {
					ch.rampSamples[i] = float64(ch.NextSample())
				}
			}
			ch.rampFrame = 0
			ch.inst = n.inst
			ch.volumeEnvelope.envelope = n.inst.volumeEnvelope
			ch.panningEnvelope.envelope = n.inst.panningEnvelope
		}
	}

	ch.vibratoPeriodOffset = 0
	// Like in FT2, only a triggered instrument restarts the vibrato wave.
	if !hasNotePortamento && noteKind != noteGhost {
		ch.vibratoStep = 0
	}
	ch.keyOn = true
	ch.resetEnvelopes()

	if !hasNotePortamento && n.flags.Contains(noteValid) {
		if n.period == 0 {
			ch.period = linearPeriod(calcRealNote(n.raw, ch.inst))
		} else {
			ch.period = n.period
		}
	}

	if !hasNotePortamento && noteKind != noteGhostInstrument {
		ch.sampleOffset = 0
		ch.reverse = false
	}

	if ch.inst != nil {
		if noteKind != noteGhost {
			ch.volume = ch.inst.volume
		}
		ch.panning = ch.inst.panning
	}
}

func (ch *streamChannel) NextSample() int16 {
	sampleOffset := int(ch.sampleOffset)
	if sampleOffset >= len(ch.inst.samples) {
		return 0
	}

	v := ch.inst.samples[sampleOffset]

	ch.sampleOffset += ch.sampleStep
	if ch.sampleOffset >= ch.inst.loopEnd {
		for ch.sampleOffset >= ch.inst.loopEnd {
			ch.sampleOffset -= ch.inst.loopLength
		}
	}

	return v
}

func (ch *streamChannel) IsActive() bool {
	if ch.inst == nil {
		return false
	}
	if ch.inst.loopType == xmfile.SampleLoopNone {
		if int(ch.sampleOffset) >= len(ch.inst.samples) {
			return false
		}
	}
	return true
}
