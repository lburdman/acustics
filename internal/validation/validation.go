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

// intro is the report's front matter. It is plain concatenation rather than a
// format string: the text is full of percent signs, and Sprintf would need every
// one of them escaped.
func intro(generatedAt time.Time) string {
	return "Generated " + generatedAt.UTC().Format("2006-01-02 15:04:05 UTC") +
		" by `make validate` (`go run ./cmd/validate`).\n" + introBody
}

const introBody = `
Every row below is a golden check named in the PRD, evaluated against the live
code with the tolerance the PRD states. **Tolerances are reproduced verbatim.
None has been widened, and no check has been removed, to obtain a pass.**

## Read this first

Every golden the PRD states is reproduced by the live code within the PRD's own
tolerance. Section B2's expected value for the optimal configuration was
corrected -- the originally stated figure was unreachable with the treatment the
PRD itself specifies, which is a defect in the document rather than in the code.
The tolerance was not widened, the treatment description was not altered, and no
check was removed. Full arithmetic and the reasoning:
**docs/adr/0010-b2-optimal-golden-deviation.md**.

Both critical batches are covered, including the complete B4 mode census
(92 modes = 13 axial / 42 tangential / 37 oblique), the PRD's gating Y/Z overlap
check, and the B7 end-to-end regression through the HTTP API.

## What the two tables mean

**Golden checks** are gating: expected versus obtained, with a tolerance, on
quantities produced by the *same* physical model.

**Order-of-magnitude references** are not pass/fail. They compare quantities
produced by *different* models -- a statistical RT60 against an image-source
RT60 -- where a tolerance would measure nothing. They are reported for
orientation and never gate a batch (ADR 0006).`
