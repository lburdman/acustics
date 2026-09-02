// Package damping derives how fast each room mode decays, and how wide it is,
// from the room's absorption.
//
// It sits between the two regimes rather than inside either, because neither
// half owns both inputs. The eigenfrequencies and the cos·cos·cos standing-wave
// shapes come from the room's dimensions and the rigid-wall boundary condition
// alone, and live in internal/modal, which knows nothing about materials.
// Reverberation time comes from internal/stats, which knows nothing about
// modes. Damping needs both, so it is computed where they already meet — the
// engine seam — and neither package has to learn about the other (ADR 0017).
//
// The physical point, and the reason this package exists at all: absorption
// changes how a mode *decays*, not what it *is*. Treating a room shortens every
// mode's ringing and broadens its resonance peak. It does not move the mode's
// frequency and it does not reshape its pressure distribution. A visualisation
// that redraws the standing wave when treatment is added is showing something
// that does not happen.
package damping

import (
	"fmt"
	"math"

	"github.com/mburdman/acustics/internal/octave"
)

// BandwidthConstant is the 2.2 in Δf = 2.2/RT60, the standard room-acoustics
// relation for a mode's half-power (−3 dB) bandwidth.
//
// It is not an empirical fit. A resonance whose pressure envelope decays as
// e^(−δt) has a half-power width of δ/π hertz, and δ = 3·ln(10)/RT60 by the
// derivation in [Tau], so Δf = 3·ln(10)/(π·RT60) = 2.1994/RT60. The literature
// rounds that to 2.2 and so does this package, because the goldens and every
// reference are stated at the rounded value.
const BandwidthConstant = 2.2

// decayDecades is the 6 in τ = RT60/(6·ln 10). RT60 is the time to fall 60 dB,
// which is six factors of ten in energy.
const decayDecades = 6

// Tau returns a mode's damping time constant in seconds for a given RT60.
//
// Derivation. RT60 is the time for the level to drop 60 dB. In energy that is a
// factor of 10⁻⁶, so E(t) = E₀·e^(−t/τ) with τ = RT60/(6·ln 10). Pressure is
// the square root of energy, so the pressure envelope decays at half that rate,
// e^(−δt) with δ = 1/(2τ) = 3·ln(10)/RT60.
//
// One τ, two readings, and they are worth keeping straight: energy falls by 1/e
// in τ, the pressure envelope in 2τ. This is the τ that satisfies
// Δf = 1/(2π·τ), which is exactly [Bandwidth] — the two functions are the same
// damping stated in the time and frequency domains, not two approximations that
// happen to agree.
//
// For the PRD reference room untreated, RT_mid = 2.785 s gives τ ≈ 202 ms;
// optimally treated, 0.448 s gives τ ≈ 32 ms. A visualisation that fades a mode
// over roughly 3τ shows a treated room settling six times faster than a bare
// one, which is the whole point of the figure.
func Tau(rt60S float64) float64 { return rt60S / (decayDecades * math.Ln10) }

// DecayConstant returns δ, the rate at which a mode's pressure envelope decays
// as e^(−δt), in s⁻¹, for a given RT60. It is 3·ln(10)/RT60 = 1/(2·[Tau]).
//
// δ rather than τ is the quantity the modal calculation produces first, because
// it is what first-order perturbation theory yields directly: a surface integral
// over the mode's own pressure distribution divided by a volume integral, in
// units of c times inverse length. See [Distribution.Delta].
func DecayConstant(rt60S float64) float64 { return decayDecades / 2 * math.Ln10 / rt60S }

// ReverberationTime returns the RT60 whose pressure envelope decays at δ. It is
// [DecayConstant] read backwards, and it is how a modal damping constant is
// stated in the units the rest of the response speaks.
//
// Stating it this way is deliberate: the modal figure and the statistical one
// then differ in value, not in kind, so a client can put them side by side and
// a reader can see how far placement moved the answer.
func ReverberationTime(deltaPerS float64) float64 { return decayDecades / 2 * math.Ln10 / deltaPerS }

// Bandwidth returns a mode's half-power bandwidth in hertz for a given RT60.
//
// A long decay is a narrow, sharply tuned resonance; a short one is a broad,
// gentle bump. That is the frequency-domain statement of exactly what [Tau]
// says in the time domain, and it is why absorption audibly smooths a room's
// low end without moving a single mode: neighbouring peaks that were two
// separate spikes broaden until they overlap into one shelf.
func Bandwidth(rt60S float64) float64 { return BandwidthConstant / rt60S }

// Source says how a mode's damping was derived.
type Source string

const (
	// Banded means the figures come from the octave band's reverberation time
	// alone, so every mode in a band shares them. This is what a plan that
	// positions no absorption gets, and it is what this package has always
	// returned.
	Banded Source = "BANDED"

	// Placed means the figures come from the overlap of the room's absorption
	// with this mode's own pressure distribution, so two modes in one band
	// differ and moving a panel moves the number. See [Distribution.Delta].
	Placed Source = "PLACED"
)

// Mode is the damping of one eigenmode.
//
// It does not repeat the mode's indices or its type. Callers receive these
// parallel to the mode list they were derived from, one entry per mode in the
// same order, and FreqHz is carried so that pairing can be checked rather than
// assumed.
type Mode struct {
	FreqHz float64 `json:"freqHz"`

	// Band is the octave band whose RT60 was used, as an index into the fixed
	// band grid. It is the same index that addresses the rt60 vectors on the
	// wire, so a client can line the two up directly.
	Band octave.Band `json:"band"`

	// BandHz is that band's nominal centre frequency, so the index does not have
	// to be decoded to be displayed.
	BandHz float64 `json:"bandHz"`

	// RT60S is the reverberation time the two figures below were derived from.
	// It is reported so an entry is self-describing: nothing else in the
	// response says which band's decay a given mode inherited.
	//
	// When Source is [Placed] this is the mode's OWN reverberation time, back
	// out of its damping constant, and it differs from BandRT60S — that is the
	// entire point of positioning absorption. When Source is [Banded] the two
	// are the same number.
	RT60S float64 `json:"rt60S"`

	// BandRT60S is the octave band's statistical reverberation time, always.
	// It is the figure RT60S departs from when placement is taken into account,
	// and carrying it means a client can show both without a second request.
	BandRT60S float64 `json:"bandRT60S"`

	// TauS is the mode's damping time constant in seconds, RT60/(6·ln 10). Its
	// energy falls by 1/e in TauS and its pressure envelope in twice that. See
	// [Tau].
	TauS float64 `json:"tauS"`

	// BandwidthHz is the half-power bandwidth. See [Bandwidth].
	BandwidthHz float64 `json:"bandwidthHz"`

	// DeltaPerS is δ, the decay rate of the pressure envelope in s⁻¹. It is
	// 3·ln(10)/RT60S on either path, and it is the quantity the modal
	// calculation produces before anything is converted. See [DecayConstant].
	DeltaPerS float64 `json:"deltaPerS"`

	// Source says whether the figures came from the band alone or from where
	// the absorption actually sits.
	Source Source `json:"source"`

	// OutOfBandRange marks a mode whose frequency falls outside the catalog's
	// 125–4000 Hz octave grid, so RT60S is the nearest band's value rather than
	// the mode's own. Band says which end it was clamped to.
	//
	// For a small room this is the common case, not an edge case: the reference
	// room's first axial mode is at 57.17 Hz and the 125 Hz band starts at
	// 88.4 Hz, so every mode below that inherits a figure measured an octave
	// away. ADR 0002 already records that statistical RT60 at 125 Hz is outside
	// the model's domain for a room this size; this flag carries the same caveat
	// one level further, to the modes that borrow it. A client should say so
	// rather than present the number as measured.
	OutOfBandRange bool `json:"outOfBandRange"`
}

// BandFor returns the octave band containing freqHz, and whether freqHz fell
// outside the grid and had to be clamped to the nearest edge band.
//
// Octave edges run from f_c/√2 to f_c·√2, so the 125 Hz band covers 88.4 to
// 176.8 Hz and the whole grid covers 88.4 to 5656.9 Hz. The lower edge is
// inclusive and the upper exclusive, which makes the six bands a partition
// rather than six intervals that disagree at their shared boundaries.
func BandFor(freqHz float64) (octave.Band, bool) {
	bands := octave.Bands()
	lowest, highest := bands[0], bands[len(bands)-1]
	if freqHz < lowest.Hz()/math.Sqrt2 {
		return lowest, true
	}
	for _, b := range bands {
		if freqHz < b.Hz()*math.Sqrt2 {
			return b, false
		}
	}
	return highest, true
}

// For returns the damping of a mode at freqHz, given the room's RT60 per octave
// band.
//
// rt60 is one regime's vector, not both: Sabine and Eyring are two models of
// the same physics and are never averaged (ADR 0006), so the caller picks which
// one it is asking about.
//
// Every mode in a band gets the same answer here, because the band's RT60 is the
// only thing this function is given: where the absorption sits is not in the
// input, so it cannot be in the output. [Distribution.ForMode] is the version
// that knows, and this one remains what a caller who has positioned nothing
// gets — unchanged, to the last bit (ADR 0021).
func For(freqHz float64, rt60 octave.Values) (Mode, error) {
	if math.IsNaN(freqHz) || math.IsInf(freqHz, 0) || freqHz <= 0 {
		return Mode{}, &InputError{
			Field: "freqHz", Value: freqHz,
			Reason: "must be a positive finite frequency",
		}
	}

	b, clamped := BandFor(freqHz)
	rt := rt60[b]
	// Both formulas divide by RT60, so an unusable one yields Inf or NaN. Those
	// cannot be serialised — encoding/json refuses them outright — so a caller
	// would get a broken response body rather than a wrong number. Refusing here
	// keeps the failure legible.
	if math.IsNaN(rt) || math.IsInf(rt, 0) || rt <= 0 {
		return Mode{}, &InputError{
			Field: "rt60", Value: rt,
			Reason: fmt.Sprintf("band %s must carry a positive finite reverberation time", b),
		}
	}

	return Mode{
		FreqHz:         freqHz,
		Band:           b,
		BandHz:         b.Hz(),
		RT60S:          rt,
		BandRT60S:      rt,
		TauS:           Tau(rt),
		BandwidthHz:    Bandwidth(rt),
		DeltaPerS:      DecayConstant(rt),
		Source:         Banded,
		OutOfBandRange: clamped,
	}, nil
}
