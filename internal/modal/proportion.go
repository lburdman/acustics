package modal

import (
	"math"
	"sort"

	"github.com/mburdman/acustics/internal/geom"
)

// Bolt's recommended region, as an axis-aligned envelope on the room ratios
// normalised to the smallest dimension and sorted ascending (1 : r2 : r3).
//
// Bolt's 1946 result is a blob on the (r2, r3) plane, not a rectangle. These
// bounds are the corners of the two ratios most often quoted as sitting at
// opposite ends of that blob — 1 : 1.14 : 1.39 and 1 : 1.90 : 2.59 — so the
// envelope contains the region rather than reproducing its outline. It is
// therefore *permissive*: a room can satisfy it and still sit in a corner of
// the rectangle that falls outside Bolt's actual area. See ADR 0011.
const (
	boltMinR2 = 1.14
	boltMaxR2 = 1.90
	boltMinR3 = 1.39
	boltMaxR3 = 2.59
)

// CheckProportions evaluates the room-shape criteria.
func CheckProportions(r geom.Room, modes []Mode) Proportion {
	dims := []float64{r.Lx, r.Ly, r.Lz}
	sort.Float64s(dims)

	var p Proportion
	smallest := dims[0]
	if smallest > 0 {
		for i, d := range dims {
			p.Ratios[i] = d / smallest
		}
	}

	p.BoltOK = p.Ratios[1] >= boltMinR2 && p.Ratios[1] <= boltMaxR2 &&
		p.Ratios[2] >= boltMinR3 && p.Ratios[2] <= boltMaxR3

	p.ThirdOctaveCounts = thirdOctaveCensus(modes)
	p.BonelloOK = bonelloOK(p.ThirdOctaveCounts)
	return p
}

// thirdOctaveCensus bins modes into third-octave bands, from the band holding
// the lowest mode to the band holding the highest.
//
// Empty bands in between are included deliberately: a gap in modal coverage is
// exactly the defect Bonello's criterion is looking for, and dropping empty
// bands would hide it.
func thirdOctaveCensus(modes []Mode) []BandCount {
	if len(modes) == 0 {
		return nil
	}

	lo, hi := math.Inf(1), math.Inf(-1)
	for _, m := range modes {
		if m.FreqHz <= 0 {
			continue
		}
		lo = math.Min(lo, m.FreqHz)
		hi = math.Max(hi, m.FreqHz)
	}
	if math.IsInf(lo, 1) {
		return nil
	}

	first, last := thirdOctaveIndex(lo), thirdOctaveIndex(hi)
	counts := make([]BandCount, 0, last-first+1)
	for n := first; n <= last; n++ {
		counts = append(counts, BandCount{CenterHz: thirdOctaveCenter(n)})
	}
	for _, m := range modes {
		if m.FreqHz <= 0 {
			continue
		}
		counts[thirdOctaveIndex(m.FreqHz)-first].Count++
	}
	return counts
}

// Third-octave bands are the base-2 series centred on 1 kHz: f_c = 1000·2^(n/3),
// with band edges at f_c·2^(±1/6).
func thirdOctaveCenter(n int) float64 { return 1000 * math.Pow(2, float64(n)/3) }

func thirdOctaveIndex(f float64) int {
	return int(math.Round(3 * math.Log2(f/1000)))
}

// bonelloOK reports whether the modal count per third-octave band never
// decreases as frequency rises.
//
// A drop means a band with fewer resonances than the one below it: a hole in
// the modal distribution, heard as an uneven bass response. The criterion is
// evaluated from the first band that actually contains a mode, since bands
// below the room's fundamental are empty for trivial reasons.
func bonelloOK(counts []BandCount) bool {
	started := false
	prev := 0
	for _, b := range counts {
		if !started {
			if b.Count == 0 {
				continue
			}
			started, prev = true, b.Count
			continue
		}
		if b.Count < prev {
			return false
		}
		prev = b.Count
	}
	return started
}
