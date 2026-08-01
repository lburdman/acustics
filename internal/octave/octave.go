// Package octave defines the fixed octave-band grid used everywhere in this
// project and the six-element vector that carries one value per band.
//
// The PRD calls this vector "OctaveValues". Inside this package Go naming
// conventions win and it is simply [Values], so call sites read octave.Values.
//
// The band set is deliberately fixed and closed: [125, 250, 500, 1000, 2000,
// 4000] Hz, addressed by index 0..5 and never by a loose string. A fixed-size
// array (not a slice) means a malformed band vector cannot be constructed at
// all, and the compiler enforces the arity that every acoustic formula assumes.
package octave

import "strconv"

// Count is the number of octave bands in the fixed grid.
const Count = 6

// Band indexes the fixed octave-band grid.
type Band int

// The six bands, in ascending frequency order. The numeric values are part of
// the wire contract: they index into [Values] and into JSON arrays.
const (
	B125 Band = iota
	B250
	B500
	B1k
	B2k
	B4k
)

// centerHz holds the nominal center frequency of each band.
var centerHz = [Count]float64{125, 250, 500, 1000, 2000, 4000}

// labels holds the short display name of each band.
var labels = [Count]string{"125", "250", "500", "1k", "2k", "4k"}

// Valid reports whether b indexes a real band.
func (b Band) Valid() bool { return b >= 0 && b < Count }

// Hz returns the nominal center frequency of b in hertz, or 0 if b is invalid.
func (b Band) Hz() float64 {
	if !b.Valid() {
		return 0
	}
	return centerHz[b]
}

// String returns the short label of b. An out-of-range band still returns a
// diagnosable string rather than panicking, because band values reach this
// method from decoded JSON.
func (b Band) String() string {
	if !b.Valid() {
		return "band(" + strconv.Itoa(int(b)) + ")"
	}
	return labels[b]
}

// Bands returns the bands in ascending frequency order, for range loops.
func Bands() []Band {
	out := make([]Band, Count)
	for i := range out {
		out[i] = Band(i)
	}
	return out
}

// MidBands returns the three bands that define the mid-frequency average:
// 500 Hz, 1 kHz and 2 kHz. This is the conventional RT_mid basis and the one
// the PRD fixes.
func MidBands() []Band { return []Band{B500, B1k, B2k} }

// Values is one float per octave band: the PRD's OctaveValues. It is an array,
// so it is copied by assignment and every method below is non-mutating.
type Values [Count]float64

// Mid returns the arithmetic mean over [MidBands] — RT_mid when the vector
// holds reverberation times.
func (v Values) Mid() float64 {
	sum := 0.0
	mid := MidBands()
	for _, b := range mid {
		sum += v[b]
	}
	return sum / float64(len(mid))
}

// Uniform returns a vector holding x in every band.
func Uniform(x float64) Values {
	var out Values
	for i := range out {
		out[i] = x
	}
	return out
}

// Add returns the elementwise sum of v and o.
func (v Values) Add(o Values) Values {
	var out Values
	for i := range v {
		out[i] = v[i] + o[i]
	}
	return out
}

// Scale returns v with every band multiplied by k.
func (v Values) Scale(k float64) Values {
	var out Values
	for i := range v {
		out[i] = v[i] * k
	}
	return out
}
