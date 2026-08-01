// Package golden holds the golden-check harness: tolerance comparison of
// scalars and octave-band vectors, plus a loader for the JSON fixtures under
// /testdata/golden.
//
// It is deliberately not a _test.go-only package. The same harness backs both
// `go test` and the `cmd/validate` reporter that writes VALIDATION_REPORT.md,
// so a golden check means exactly the same thing in CI and in the report.
package golden

import (
	"fmt"
	"math"
	"strings"

	"github.com/mburdman/acustics/internal/octave"
)

// Tolerance is an acceptance band around an expected value. It carries a
// relative part (percent of |want|) and an absolute part (in the value's own
// unit). At least one must be set.
//
// When both are set the check passes if EITHER band is satisfied. That is what
// makes near-zero expectations testable: a relative band around zero has zero
// width, so only an absolute epsilon can decide it.
type Tolerance struct {
	Pct float64 // relative half-width, in percent of |want|; 0 disables
	Eps float64 // absolute half-width, in the value's unit; 0 disables
}

// RelPct builds a relative-only tolerance of +/-pct percent.
func RelPct(pct float64) Tolerance { return Tolerance{Pct: pct} }

// Abs builds an absolute-only tolerance of +/-eps.
func Abs(eps float64) Tolerance { return Tolerance{Eps: eps} }

// WithAbs returns t with an absolute band added.
func (t Tolerance) WithAbs(eps float64) Tolerance { t.Eps = eps; return t }

// WithPct returns t with a relative band added.
func (t Tolerance) WithPct(pct float64) Tolerance { t.Pct = pct; return t }

// String renders the tolerance the way the PRD writes it.
func (t Tolerance) String() string {
	var parts []string
	if t.Pct != 0 {
		parts = append(parts, fmt.Sprintf("±%g%%", t.Pct))
	}
	if t.Eps != 0 {
		parts = append(parts, fmt.Sprintf("±%g abs", t.Eps))
	}
	if len(parts) == 0 {
		return "exact"
	}
	return strings.Join(parts, " or ")
}

// Holds reports whether got is inside the tolerance band around want.
// A non-finite got never holds: NaN comparisons are false in IEEE 754, and a
// silent NaN pass is precisely the failure mode a golden check exists to catch.
func (t Tolerance) Holds(want, got float64) bool {
	if math.IsNaN(got) || math.IsInf(got, 0) || math.IsNaN(want) || math.IsInf(want, 0) {
		return false
	}
	diff := math.Abs(got - want)
	if t.Eps > 0 && diff <= t.Eps {
		return true
	}
	if t.Pct > 0 && diff <= t.Pct/100*math.Abs(want) {
		return true
	}
	// Exact equality always holds, including want == got == 0.
	return diff == 0
}

// Check returns nil if got is inside the tolerance band around want, and
// otherwise an error naming want, got and the signed deviation.
func (t Tolerance) Check(want, got float64) error {
	if t.Holds(want, got) {
		return nil
	}
	if math.IsNaN(got) || math.IsInf(got, 0) {
		return fmt.Errorf("got %v (non-finite), want %v within %s", got, want, t)
	}
	return fmt.Errorf("got %.6g, want %.6g within %s (deviation %+.3f%%, absolute %+.6g)",
		got, want, t, DeviationPct(want, got), got-want)
}

// CheckVector applies Check band by band and names the first offending band.
func (t Tolerance) CheckVector(want, got octave.Values) error {
	var failures []string
	for _, b := range octave.Bands() {
		if err := t.Check(want[b], got[b]); err != nil {
			failures = append(failures, fmt.Sprintf("band %s: %v", b, err))
		}
	}
	if len(failures) == 0 {
		return nil
	}
	return fmt.Errorf("%d/%d bands out of tolerance:\n  %s",
		len(failures), octave.Count, strings.Join(failures, "\n  "))
}

// DeviationPct returns the signed deviation of got from want, in percent of
// |want|. It returns 0 when want is 0 and got is 0, and +/-Inf otherwise; the
// caller should prefer the absolute difference near zero.
func DeviationPct(want, got float64) float64 {
	if want == 0 {
		if got == 0 {
			return 0
		}
		return math.Inf(sign(got))
	}
	return (got - want) / math.Abs(want) * 100
}

func sign(x float64) int {
	if x < 0 {
		return -1
	}
	return 1
}
