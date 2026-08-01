package golden_test

import (
	"math"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/octave"
)

func TestRelativeToleranceAcceptsInsideBand(t *testing.T) {
	tol := golden.RelPct(5)
	// 100 +/- 5% -> [95, 105]
	for _, got := range []float64{95, 100, 105, 99.9} {
		if err := tol.Check(100, got); err != nil {
			t.Errorf("Check(100, %v) = %v, want nil", got, err)
		}
	}
}

func TestRelativeToleranceRejectsOutsideBand(t *testing.T) {
	tol := golden.RelPct(5)
	for _, got := range []float64{94.9, 105.1, 0, 200} {
		if err := tol.Check(100, got); err == nil {
			t.Errorf("Check(100, %v) = nil, want out-of-tolerance error", got)
		}
	}
}

func TestRelativeToleranceIsSymmetricForNegativeExpectations(t *testing.T) {
	tol := golden.RelPct(10)
	if err := tol.Check(-100, -105); err != nil {
		t.Errorf("Check(-100, -105) = %v, want nil (relative band uses |want|)", err)
	}
	if err := tol.Check(-100, -120); err == nil {
		t.Error("Check(-100, -120) = nil, want out-of-tolerance error")
	}
}

func TestAbsoluteTolerance(t *testing.T) {
	tol := golden.Abs(0.1)
	if err := tol.Check(57.17, 57.25); err != nil {
		t.Errorf("Check(57.17, 57.25) with +/-0.1 = %v, want nil", err)
	}
	if err := tol.Check(57.17, 57.30); err == nil {
		t.Error("Check(57.17, 57.30) with +/-0.1 = nil, want out-of-tolerance error")
	}
}

// A zero expectation has no meaningful relative band; only an absolute
// tolerance can decide it. This guards against a silent divide-by-zero pass.
func TestRelativeToleranceAgainstZeroExpectationRequiresExactness(t *testing.T) {
	tol := golden.RelPct(5)
	if err := tol.Check(0, 0); err != nil {
		t.Errorf("Check(0, 0) = %v, want nil", err)
	}
	if err := tol.Check(0, 0.001); err == nil {
		t.Error("Check(0, 0.001) with only a relative tolerance = nil, want error")
	}
}

// When both bands are configured, either one satisfying is enough. This is what
// lets a near-zero expected value pass on the absolute band.
func TestCombinedToleranceAcceptsIfEitherBandSatisfied(t *testing.T) {
	tol := golden.RelPct(5).WithAbs(0.01)
	if err := tol.Check(0, 0.005); err != nil {
		t.Errorf("Check(0, 0.005) with abs 0.01 = %v, want nil", err)
	}
	if err := tol.Check(100, 104); err != nil {
		t.Errorf("Check(100, 104) with rel 5%% = %v, want nil", err)
	}
	if err := tol.Check(100, 120); err == nil {
		t.Error("Check(100, 120) = nil, want error: neither band satisfied")
	}
}

func TestCheckErrorMessageCarriesWantGotAndDeviation(t *testing.T) {
	err := golden.RelPct(5).Check(100, 120)
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	for _, want := range []string{"100", "120", "20"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not mention %q; a golden failure must be diagnosable without a debugger", msg, want)
		}
	}
}

func TestCheckRejectsNaNAndInf(t *testing.T) {
	tol := golden.RelPct(5)
	if err := tol.Check(100, nan()); err == nil {
		t.Error("NaN must never satisfy a tolerance check")
	}
	if err := tol.Check(100, inf()); err == nil {
		t.Error("+Inf must never satisfy a tolerance check")
	}
}

func TestCheckVectorPassesWhenEveryBandIsInside(t *testing.T) {
	want := octave.Values{2.47, 3.09, 2.51, 2.78, 3.06, 2.30}
	got := want
	if err := golden.RelPct(5).CheckVector(want, got); err != nil {
		t.Errorf("identical vectors reported as mismatched: %v", err)
	}
}

func TestCheckVectorFailsAndNamesTheOffendingBand(t *testing.T) {
	want := octave.Values{2.47, 3.09, 2.51, 2.78, 3.06, 2.30}
	got := want
	got[octave.B2k] = 4.0 // ~31% off
	err := golden.RelPct(5).CheckVector(want, got)
	if err == nil {
		t.Fatal("expected a vector mismatch error")
	}
	if !strings.Contains(err.Error(), "2k") {
		t.Errorf("error %q must name the offending band (2k)", err.Error())
	}
}

func TestDeviationPct(t *testing.T) {
	cases := []struct{ want, got, dev float64 }{
		{100, 120, 20},
		{100, 80, -20},
		{0.40, 0.4477, 11.925},
	}
	for _, c := range cases {
		got := golden.DeviationPct(c.want, c.got)
		if diff := got - c.dev; diff > 0.01 || diff < -0.01 {
			t.Errorf("DeviationPct(%v, %v) = %v, want ~%v", c.want, c.got, got, c.dev)
		}
	}
}

func nan() float64 { return math.NaN() }
func inf() float64 { return math.Inf(1) }
