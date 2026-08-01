package octave_test

import (
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/octave"
)

func TestCountIsSix(t *testing.T) {
	if octave.Count != 6 {
		t.Fatalf("Count = %d, want 6", octave.Count)
	}
}

func TestBandCenterFrequencies(t *testing.T) {
	want := []struct {
		band octave.Band
		hz   float64
		name string
	}{
		{octave.B125, 125, "125"},
		{octave.B250, 250, "250"},
		{octave.B500, 500, "500"},
		{octave.B1k, 1000, "1k"},
		{octave.B2k, 2000, "2k"},
		{octave.B4k, 4000, "4k"},
	}
	for _, w := range want {
		if got := w.band.Hz(); got != w.hz {
			t.Errorf("Band(%d).Hz() = %v, want %v", w.band, got, w.hz)
		}
		if got := w.band.String(); got != w.name {
			t.Errorf("Band(%d).String() = %q, want %q", w.band, got, w.name)
		}
	}
}

func TestBandIndicesAreContiguousFromZero(t *testing.T) {
	if octave.B125 != 0 || octave.B4k != octave.Count-1 {
		t.Fatalf("bands are not contiguous 0..%d: B125=%d B4k=%d", octave.Count-1, octave.B125, octave.B4k)
	}
}

func TestBandValid(t *testing.T) {
	if !octave.B500.Valid() {
		t.Error("B500 should be valid")
	}
	if octave.Band(-1).Valid() || octave.Band(6).Valid() {
		t.Error("out-of-range bands must be invalid")
	}
}

func TestBandStringOutOfRange(t *testing.T) {
	if got := octave.Band(42).String(); got == "" {
		t.Error("String() on an invalid band must still return a diagnosable label")
	}
}

func TestBandsIterationOrder(t *testing.T) {
	got := octave.Bands()
	if len(got) != octave.Count {
		t.Fatalf("Bands() length = %d, want %d", len(got), octave.Count)
	}
	for i, b := range got {
		if int(b) != i {
			t.Errorf("Bands()[%d] = %d, want %d", i, b, i)
		}
	}
}

func TestMidIsMeanOf500And1kAnd2k(t *testing.T) {
	v := octave.Values{1, 2, 3, 4, 5, 6} // 500->3, 1k->4, 2k->5
	if got, want := v.Mid(), 4.0; math.Abs(got-want) > 1e-12 {
		t.Fatalf("Mid() = %v, want %v", got, want)
	}
}

func TestMidBandsAreTheThreeMidOctaves(t *testing.T) {
	mb := octave.MidBands()
	want := []octave.Band{octave.B500, octave.B1k, octave.B2k}
	if len(mb) != len(want) {
		t.Fatalf("MidBands() length = %d, want %d", len(mb), len(want))
	}
	for i := range want {
		if mb[i] != want[i] {
			t.Errorf("MidBands()[%d] = %v, want %v", i, mb[i], want[i])
		}
	}
}

func TestUniform(t *testing.T) {
	v := octave.Uniform(0.5)
	for i, x := range v {
		if x != 0.5 {
			t.Errorf("Uniform(0.5)[%d] = %v, want 0.5", i, x)
		}
	}
}

func TestScaleAndAddAreElementwise(t *testing.T) {
	a := octave.Values{1, 2, 3, 4, 5, 6}
	b := octave.Values{10, 10, 10, 10, 10, 10}
	sum := a.Add(b)
	scaled := a.Scale(2)
	for i := range a {
		if want := a[i] + 10; sum[i] != want {
			t.Errorf("Add[%d] = %v, want %v", i, sum[i], want)
		}
		if want := a[i] * 2; scaled[i] != want {
			t.Errorf("Scale[%d] = %v, want %v", i, scaled[i], want)
		}
	}
}

func TestAddAndScaleDoNotMutateReceiver(t *testing.T) {
	a := octave.Values{1, 2, 3, 4, 5, 6}
	orig := a
	_ = a.Add(octave.Uniform(99))
	_ = a.Scale(99)
	if a != orig {
		t.Fatalf("receiver mutated: got %v, want %v", a, orig)
	}
}
