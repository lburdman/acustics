// Package validation runs every golden check the PRD states, in one place, and
// renders the result as VALIDATION_REPORT.md.
//
// It exists separately from the _test.go files on purpose. `go test` answers
// "did anything regress"; this package answers "what is the state of every
// number the PRD names, right now, obtained versus expected". The two use the
// same tolerance harness (internal/golden) so a check means the same thing in
// both places.
//
// Checks are added here as each batch lands. A check that fails is reported as
// a failure — it is never removed and its tolerance is never widened.
package validation

import (
	"fmt"
	"time"

	"github.com/mburdman/acustics/internal/golden"
)

// Run executes every registered golden check and returns the filled report.
func Run(generatedAt time.Time) golden.Report {
	r := golden.Report{
		Title: "VALIDATION REPORT — Room Acoustics Simulator",
		Intro: intro(generatedAt),
	}

	checkB1(&r)
	checkB2(&r)
	checkB3(&r)
	checkB4(&r)
	checkB5(&r)
	checkB7(&r)
	checkB6(&r)

	return r
}

func intro(generatedAt time.Time) string {
	return fmt.Sprintf(
		"Generated %s by `make validate` (`go run ./cmd/validate`).\n\n"+
			"Every row is a golden check named in the PRD, evaluated against the live code "+
			"with the tolerance the PRD states. Tolerances are reproduced verbatim; none has "+
			"been widened to obtain a pass.",
		generatedAt.UTC().Format("2006-01-02 15:04:05 UTC"))
}
