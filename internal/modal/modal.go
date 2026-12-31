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
	"fmt"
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

// Enumeration limits. They bound what one analysis may allocate; passing either
// is a [LimitError] rather than a truncated list, for the reason given there.
const (
	// MaxModes bounds the enumerated mode count.
	//
	// A ceiling on f_max alone does not bound this, which is why the limit is
	// stated in modes and not in hertz: the mode count grows with the room's
	// volume as well as with frequency, so a large hall at a modest f_max
	// enumerates just as many modes as a small room at an absurd one. The PRD
	// reference room at the default 300 Hz has 92 modes, so this is over a
	// hundred times the reference case, and a request that produces more is not
	// asking a question anyone can read the answer to.
	MaxModes = 10000

	// MaxOverlaps bounds the reported overlap pairs.
	//
	// Capping the modes does not cap these either. The pair count grows roughly
	// with the square of the mode count — measured on the reference room, 18947
	// modes produce 23805471 pairs — so the pairs reach a memory-exhausting size
	// at a mode count that is itself unremarkable.
	//
	// The value is taken from the top of the modal regime rather than from a
	// round number. Modal analysis is meaningful below the Schröder frequency
	// (ADR 0002); for the PRD reference room untreated that frequency is 722 Hz,
	// where the census is 998 modes and 62842 pairs. A cap below that would
	// refuse a question the two-regime model says is fair to ask. This leaves
	// roughly three times that headroom and bounds the list near 24 MB, since an
	// Overlap is two Modes and a float64, about 120 bytes.
	MaxOverlaps = 200000

	// maxIndexLimit is the largest per-axis index [maxIndex] may return.
	//
	// Converting a float64 that does not fit in an int is implementation-
	// dependent (Go spec, "Conversions"); on amd64 it yields the most negative
	// int, which would make every loop in Enumerate run zero times and report
	// "no modes" for a request that is in fact unanswerable. The bound is
	// therefore tested in float arithmetic, before the cast, so that the cast
	// never gets to decide anything. Its exact value barely matters — MaxModes
	// stops any real enumeration long before an axis holds a million
	// half-wavelengths — it only has to be safely inside the int range.
	maxIndexLimit = 1 << 20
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

	// ThirdOctaveCounts is the modal census behind Bonello, exposed so a caller
	// can see *where* the distribution fails rather than only that it did. It
	// lists every band, but the verdict skips those reaching above the
	// enumeration ceiling, such as a partial last one.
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
	var bound [3]int
	for i, l := range [3]float64{r.Lx, r.Ly, r.Lz} {
		n, err := maxIndex(l, fMaxHz, c)
		if err != nil {
			return nil, err
		}
		bound[i] = n
	}
	nxMax, nyMax, nzMax := bound[0], bound[1], bound[2]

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
				// Checked here rather than from a predicted total: the count is
				// the exact thing being bounded, and stopping at the first mode
				// past the limit is what keeps an oversized request cheap
				// instead of merely detectable.
				if len(modes) > MaxModes {
					return nil, &LimitError{What: "modes", Count: len(modes), Limit: MaxModes}
				}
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

// maxIndex returns the largest index n along an axis of length l that can still
// satisfy f ≤ f_max, that is floor(2·l·f_max/c), and rejects any value that
// cannot be converted to an int. See [maxIndexLimit] for why the check has to
// happen before the conversion rather than after it.
func maxIndex(l, fMaxHz, c float64) (int, error) {
	n := math.Floor(2 * l * fMaxHz / c)
	if math.IsNaN(n) || n > maxIndexLimit {
		return 0, &OptionError{
			Field: "fMaxHz", Value: fMaxHz,
			Reason: fmt.Sprintf("needs mode indices up to %v along the %v m axis, over the limit of %d: lower fMaxHz",
				n, l, maxIndexLimit),
		}
	}
	return int(n), nil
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
//
// It returns a [LimitError] past [MaxOverlaps]. That limit is not implied by
// [MaxModes]: the pair count grows with the square of the mode count, so a mode
// list well inside its own limit can still generate more pairs than any caller
// can use.
func FindOverlaps(modes []Mode, thresholdPct float64) ([]Overlap, error) {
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
			if len(out) > MaxOverlaps {
				return nil, &LimitError{What: "mode overlaps", Count: len(out), Limit: MaxOverlaps}
			}
		}
	}
	return out, nil
}

// Analyze runs the whole modal picture for a room.
func Analyze(r geom.Room, opts Options) (Analysis, error) {
	modes, err := Enumerate(r, opts.fMax())
	if err != nil {
		return Analysis{}, err
	}
	overlaps, err := FindOverlaps(modes, opts.threshold())
	if err != nil {
		return Analysis{}, err
	}

	a := Analysis{
		SpeedOfSoundMps:     r.SpeedOfSound(),
		FMaxHz:              opts.fMax(),
		Modes:               modes,
		SchroederHz:         SchroederHz(opts.RTMid, r.Volume()),
		OverlapThresholdPct: opts.threshold(),
		Overlaps:            overlaps,
		Proportion:          CheckProportions(r, modes, opts.fMax()),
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
