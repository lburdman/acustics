// Package modal implements the modal regime: the eigenmodes of a rigid-walled
// rectangular room and the metrics that say whether they are well distributed.
//
// Below the Schröder frequency these discrete resonances *are* the sound field
// (ADR 0002). Two of them close together produce an audible peak at one
// frequency and a hole nearby, which no amount of broadband absorption fixes —
// so enumerating them, classifying them and finding the ones that pile up is the
// point of this package.
package modal

import (
	"math"
	"sort"

	"github.com/mburdman/acustics/internal/geom"
)

// Type classifies a mode by how many of its indices are non-zero, which is the
// same thing as how many pairs of surfaces it bounces between.
type Type string

const (
	// Axial modes run between one opposing pair of surfaces. They carry the
	// most energy and cause the most trouble.
	Axial Type = "AXIAL"
	// Tangential modes involve two pairs and carry roughly half the energy.
	Tangential Type = "TANGENTIAL"
	// Oblique modes involve all three pairs and are the weakest.
	Oblique Type = "OBLIQUE"
)

// Energy weights per PRD §B4: an axial mode reflects off two surfaces per
// cycle, a tangential off four, an oblique off eight, losing energy each time.
const (
	AxialWeight      = 1.0
	TangentialWeight = 0.5
	ObliqueWeight    = 0.25
)

// Defaults for [Options].
const (
	DefaultFMaxHz              = 300.0
	DefaultOverlapThresholdPct = 5.0
)

// Mode is one eigenmode of the room.
type Mode struct {
	NX int `json:"nx"`
	NY int `json:"ny"`
	NZ int `json:"nz"`

	FreqHz       float64 `json:"freqHz"`
	Type         Type    `json:"type"`
	EnergyWeight float64 `json:"energyWeight"`
}

// Overlap is a pair of modes close enough in frequency to sum into one audible
// peak.
type Overlap struct {
	A        Mode    `json:"a"`
	B        Mode    `json:"b"`
	DeltaPct float64 `json:"deltaPct"`
}

// BandCount is the number of modes in one third-octave band.
type BandCount struct {
	CenterHz float64 `json:"centerHz"`
	Count    int     `json:"count"`
}

// Proportion holds the room-shape criteria.
type Proportion struct {
	// Ratios are the room dimensions normalised to the smallest and sorted
	// ascending, so Ratios[0] is always 1.
	Ratios [3]float64 `json:"ratios"`

	BoltOK    bool `json:"boltOk"`
	BonelloOK bool `json:"bonelloOk"`

	// ThirdOctaveCounts is the modal census Bonello was judged on, exposed so a
	// caller can see *where* the distribution fails rather than only that it did.
	ThirdOctaveCounts []BandCount `json:"thirdOctaveCounts"`
}

// Counts summarises the mode census by type.
type Counts struct {
	Axial      int `json:"axial"`
	Tangential int `json:"tangential"`
	Oblique    int `json:"oblique"`
	Total      int `json:"total"`
}

// Analysis is the full modal picture of a room.
type Analysis struct {
	SpeedOfSoundMps float64 `json:"speedOfSoundMps"`
	FMaxHz          float64 `json:"fMaxHz"`

	Modes  []Mode `json:"modes"`
	Counts Counts `json:"counts"`

	// SchroederHz is 0 when no RT_mid was supplied: the boundary between the
	// two regimes depends on the statistical result and cannot be invented here.
	SchroederHz float64 `json:"schroederHz"`

	Overlaps            []Overlap `json:"overlaps"`
	OverlapThresholdPct float64   `json:"overlapThresholdPct"`

	Proportion Proportion `json:"proportion"`
}

// Options parametrises [Analyze]. The zero value uses the PRD defaults.
type Options struct {
	// FMaxHz is the enumeration ceiling. 0 means DefaultFMaxHz.
	FMaxHz float64
	// OverlapThresholdPct is the relative separation below which two modes are
	// flagged. 0 means DefaultOverlapThresholdPct.
	OverlapThresholdPct float64
	// RTMid comes from the statistical regime and drives the Schröder
	// frequency. 0 means "not supplied", and SchroederHz is then reported as 0.
	RTMid float64
}

func (o Options) fMax() float64 {
	if o.FMaxHz == 0 {
		return DefaultFMaxHz
	}
	return o.FMaxHz
}

func (o Options) threshold() float64 {
	if o.OverlapThresholdPct == 0 {
		return DefaultOverlapThresholdPct
	}
	return o.OverlapThresholdPct
}

// Classify returns a mode's type and energy weight from its indices.
func Classify(nx, ny, nz int) (Type, float64) {
	nonZero := 0
	for _, n := range [3]int{nx, ny, nz} {
		if n != 0 {
			nonZero++
		}
	}
	switch nonZero {
	case 1:
		return Axial, AxialWeight
	case 2:
		return Tangential, TangentialWeight
	default:
		return Oblique, ObliqueWeight
	}
}

// Enumerate returns every eigenmode at or below fMaxHz, sorted by frequency.
//
// The per-axis bound is derived rather than guessed. Since every squared term
// in the eigenvalue formula is non-negative, a mode can only satisfy
// f ≤ f_max if (c/2)·(n/L) ≤ f_max on each axis independently, so
// n ≤ 2·L·f_max/c. Deriving it this way is what makes raising f_max purely
// additive — a hand-tuned bound silently drops modes near the ceiling.
func Enumerate(r geom.Room, fMaxHz float64) ([]Mode, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if math.IsNaN(fMaxHz) || math.IsInf(fMaxHz, 0) || fMaxHz <= 0 {
		return nil, &OptionError{Field: "fMaxHz", Value: fMaxHz, Reason: "must be a positive finite frequency"}
	}

	c := r.SpeedOfSound()
	maxIndex := func(l float64) int { return int(math.Floor(2 * l * fMaxHz / c)) }
	nxMax, nyMax, nzMax := maxIndex(r.Lx), maxIndex(r.Ly), maxIndex(r.Lz)

	var modes []Mode
	for nx := 0; nx <= nxMax; nx++ {
		for ny := 0; ny <= nyMax; ny++ {
			for nz := 0; nz <= nzMax; nz++ {
				if nx == 0 && ny == 0 && nz == 0 {
					continue // not a mode: the static pressure case
				}
				f := (c / 2) * math.Sqrt(
					sq(float64(nx)/r.Lx)+sq(float64(ny)/r.Ly)+sq(float64(nz)/r.Lz))
				if f > fMaxHz {
					continue
				}
				t, w := Classify(nx, ny, nz)
				modes = append(modes, Mode{NX: nx, NY: ny, NZ: nz, FreqHz: f, Type: t, EnergyWeight: w})
			}
		}
	}

	// Sort by frequency, then by indices. The tie-break is not cosmetic: in a
	// cube whole families of modes are exactly degenerate, and without it the
	// output order would depend on floating-point comparison order.
	sort.Slice(modes, func(i, j int) bool {
		a, b := modes[i], modes[j]
		if a.FreqHz != b.FreqHz {
			return a.FreqHz < b.FreqHz
		}
		if a.NX != b.NX {
			return a.NX < b.NX
		}
		if a.NY != b.NY {
			return a.NY < b.NY
		}
		return a.NZ < b.NZ
	})
	return modes, nil
}

// SchroederHz returns 2000·√(RT_mid/V), the frequency above which the modal
// density is high enough for the statistical model to apply.
//
// It returns 0 for any unusable input rather than NaN, because this value is
// reported straight out through the API and a NaN would serialise to a JSON
// null that every consumer would have to special-case anyway.
func SchroederHz(rtMid, volumeM3 float64) float64 {
	if rtMid <= 0 || volumeM3 <= 0 ||
		math.IsNaN(rtMid) || math.IsNaN(volumeM3) ||
		math.IsInf(rtMid, 0) || math.IsInf(volumeM3, 0) {
		return 0
	}
	return 2000 * math.Sqrt(rtMid/volumeM3)
}

// FindOverlaps returns every pair of modes separated by less than thresholdPct,
// measured relative to the lower of the two frequencies.
//
// The lower frequency is the denominator because that is what the PRD's own
// worked example uses: 63.52 and 65.21 Hz are quoted as "2.7% apart", which is
// 1.69/63.52. Using the mean or the upper frequency would shift every reported
// separation slightly and put borderline pairs on the wrong side of the
// threshold.
//
// modes need not be sorted; the result is ordered by the lower frequency, and
// each unordered pair appears exactly once with A below B.
func FindOverlaps(modes []Mode, thresholdPct float64) []Overlap {
	sorted := append([]Mode(nil), modes...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].FreqHz < sorted[j].FreqHz })

	var out []Overlap
	for i := 0; i < len(sorted); i++ {
		lo := sorted[i]
		if lo.FreqHz <= 0 {
			continue
		}
		// Sorted input means we can stop as soon as one neighbour is too far:
		// everything after it is further still.
		for j := i + 1; j < len(sorted); j++ {
			hi := sorted[j]
			delta := (hi.FreqHz - lo.FreqHz) / lo.FreqHz * 100
			if delta >= thresholdPct {
				break
			}
			out = append(out, Overlap{A: lo, B: hi, DeltaPct: delta})
		}
	}
	return out
}

// Analyze runs the whole modal picture for a room.
func Analyze(r geom.Room, opts Options) (Analysis, error) {
	modes, err := Enumerate(r, opts.fMax())
	if err != nil {
		return Analysis{}, err
	}

	a := Analysis{
		SpeedOfSoundMps:     r.SpeedOfSound(),
		FMaxHz:              opts.fMax(),
		Modes:               modes,
		SchroederHz:         SchroederHz(opts.RTMid, r.Volume()),
		OverlapThresholdPct: opts.threshold(),
		Overlaps:            FindOverlaps(modes, opts.threshold()),
		Proportion:          CheckProportions(r, modes),
	}
	for _, m := range modes {
		switch m.Type {
		case Axial:
			a.Counts.Axial++
		case Tangential:
			a.Counts.Tangential++
		case Oblique:
			a.Counts.Oblique++
		}
	}
	a.Counts.Total = len(modes)
	return a, nil
}

func sq(x float64) float64 { return x * x }
