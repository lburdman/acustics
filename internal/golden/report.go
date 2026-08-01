package golden

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Check is one golden check with its verdict, in a form that can be rendered
// straight into VALIDATION_REPORT.md.
type Check struct {
	Batch     string // "B2"
	Name      string // "RT_mid untreated (Eyring)"
	Expected  string // rendered with its unit
	Obtained  string // rendered with its unit
	Tolerance string // "±5%"
	Deviation string // "+11.925%", empty for non-numeric checks
	Pass      bool
	Note      string

	// Reference marks an order-of-magnitude cross-model comparison (ADR 0006).
	// It is reported but never gates: comparing a statistical RT60 against an
	// image-source RT60 as if they were the same quantity is a category error.
	Reference bool
}

// Report accumulates golden checks. The zero value is ready to use.
type Report struct {
	// Title and Intro are optional front matter for the rendered document.
	Title string
	Intro string

	Checks []Check
}

// Num records a numeric check against a tolerance band.
func (r *Report) Num(batch, name string, want, got float64, tol Tolerance, unit string) {
	r.Checks = append(r.Checks, Check{
		Batch:     batch,
		Name:      name,
		Expected:  withUnit(want, unit),
		Obtained:  withUnit(got, unit),
		Tolerance: tol.String(),
		Deviation: formatDeviation(want, got),
		Pass:      tol.Holds(want, got),
	})
}

// NumNote records a numeric check carrying an explanatory note.
func (r *Report) NumNote(batch, name string, want, got float64, tol Tolerance, unit, note string) {
	r.Num(batch, name, want, got, tol, unit)
	r.Checks[len(r.Checks)-1].Note = note
}

// Int records an exact integer check, such as a mode census.
func (r *Report) Int(batch, name string, want, got int) {
	r.Checks = append(r.Checks, Check{
		Batch:     batch,
		Name:      name,
		Expected:  strconv.Itoa(want),
		Obtained:  strconv.Itoa(got),
		Tolerance: "exact",
		Pass:      want == got,
	})
}

// Bool records an exact boolean check, such as "the Y/Z pair is flagged".
func (r *Report) Bool(batch, name string, want, got bool) {
	r.Checks = append(r.Checks, Check{
		Batch:     batch,
		Name:      name,
		Expected:  strconv.FormatBool(want),
		Obtained:  strconv.FormatBool(got),
		Tolerance: "exact",
		Pass:      want == got,
	})
}

// Reference records an informational cross-model comparison. It is always
// reported as a reference and never as pass or fail. See ADR 0006.
func (r *Report) Reference(batch, name, expected, obtained, note string) {
	r.Checks = append(r.Checks, Check{
		Batch:     batch,
		Name:      name,
		Expected:  expected,
		Obtained:  obtained,
		Tolerance: "order of magnitude",
		Pass:      true,
		Note:      note,
		Reference: true,
	})
}

// Failures counts checks that failed. Reference rows never count.
func (r *Report) Failures() int {
	n := 0
	for _, c := range r.Checks {
		if !c.Reference && !c.Pass {
			n++
		}
	}
	return n
}

// Gating counts checks that carry a verdict, excluding reference rows.
func (r *Report) Gating() int {
	n := 0
	for _, c := range r.Checks {
		if !c.Reference {
			n++
		}
	}
	return n
}

// Markdown renders the report as a GitHub-flavoured Markdown document.
func (r *Report) Markdown() string {
	var b strings.Builder

	title := r.Title
	if title == "" {
		title = "Validation Report"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if r.Intro != "" {
		fmt.Fprintf(&b, "%s\n\n", r.Intro)
	}

	fails := r.Failures()
	verdict := "**ALL GOLDEN CHECKS PASS**"
	if fails > 0 {
		verdict = fmt.Sprintf("**%d GOLDEN CHECK(S) FAILING**", fails)
	}
	fmt.Fprintf(&b, "%s — %d gating checks, %d passing, %d failing",
		verdict, r.Gating(), r.Gating()-fails, fails)
	if refs := len(r.Checks) - r.Gating(); refs > 0 {
		fmt.Fprintf(&b, ", plus %d informational reference(s)", refs)
	}
	b.WriteString(".\n\n")

	// Gating checks, grouped by batch in first-seen order.
	b.WriteString("## Golden checks\n\n")
	b.WriteString("| Batch | Check | Expected | Obtained | Tolerance | Deviation | Verdict |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")
	for _, c := range r.Checks {
		if c.Reference {
			continue
		}
		verdict := "PASS"
		if !c.Pass {
			verdict = "**FAIL**"
		}
		name := c.Name
		if c.Note != "" {
			name = name + " <br><sub>" + c.Note + "</sub>"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
			c.Batch, name, c.Expected, c.Obtained, c.Tolerance, dashIfEmpty(c.Deviation), verdict)
	}

	if len(r.Checks) > r.Gating() {
		b.WriteString("\n## Order-of-magnitude references (not pass/fail)\n\n")
		b.WriteString("These compare quantities produced by *different physical models*. ")
		b.WriteString("Per ADR 0006 they are reported for orientation and never gate a batch.\n\n")
		b.WriteString("| Batch | Comparison | Reference | Obtained | Note |\n")
		b.WriteString("|---|---|---|---|---|\n")
		for _, c := range r.Checks {
			if !c.Reference {
				continue
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				c.Batch, c.Name, c.Expected, c.Obtained, dashIfEmpty(c.Note))
		}
	}

	return b.String()
}

// formatDeviation renders the relative deviation, or the absolute difference
// when the expectation is zero and a percentage would be infinite.
func formatDeviation(want, got float64) string {
	d := DeviationPct(want, got)
	if math.IsInf(d, 0) || math.IsNaN(d) {
		return fmt.Sprintf("%+.3g abs", got-want)
	}
	return fmt.Sprintf("%+.3f%%", d)
}

func withUnit(v float64, unit string) string {
	s := strconv.FormatFloat(v, 'g', 6, 64)
	if unit == "" {
		return s
	}
	return s + " " + unit
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
