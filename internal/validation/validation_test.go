package validation

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mburdman/acustics/internal/golden"
)

// Run can take a few seconds, so every subtest shares one report.
var (
	runOnce sync.Once
	report  golden.Report
	md      string
)

// fixedTime is deliberately not UTC: the report must convert it.
var fixedTime = time.Date(2026, time.March, 4, 23, 30, 15, 0, time.FixedZone("UTC-5", -5*3600))

const fixedStamp = "2026-03-05 04:30:15 UTC"

func sharedReport(t *testing.T) (golden.Report, string) {
	t.Helper()
	runOnce.Do(func() {
		report = Run(fixedTime)
		md = report.Markdown()
	})
	return report, md
}

func TestRunHasNoFailures(t *testing.T) {
	r, _ := sharedReport(t)
	if n := r.Failures(); n != 0 {
		for _, c := range r.Checks {
			if !c.Reference && !c.Pass {
				t.Errorf("FAIL %s %s: expected %s, obtained %s (%s)", c.Batch, c.Name, c.Expected, c.Obtained, c.Tolerance)
			}
		}
		t.Fatalf("report has %d failing gating checks", n)
	}
}

func TestGatingCountMatchesTheMarkdownHeader(t *testing.T) {
	r, doc := sharedReport(t)
	if r.Gating() <= 0 {
		t.Fatalf("Gating() = %d, want > 0", r.Gating())
	}
	want := fmt.Sprintf("**ALL GOLDEN CHECKS PASS** — %d gating checks, %d passing, 0 failing",
		r.Gating(), r.Gating())
	if !strings.Contains(doc, want) {
		t.Errorf("markdown header does not contain %q", want)
	}
}

func TestMarkdownTitleAndUTCTimestamp(t *testing.T) {
	r, doc := sharedReport(t)

	if !strings.HasPrefix(doc, "# "+r.Title+"\n") {
		t.Errorf("markdown does not start with the title %q", r.Title)
	}
	if !strings.Contains(r.Title, "VALIDATION REPORT") {
		t.Errorf("unexpected title %q", r.Title)
	}
	if want := "Generated " + fixedStamp; !strings.Contains(doc, want) {
		t.Errorf("markdown lacks %q (non-UTC input must be converted to UTC)", want)
	}
	if strings.Contains(doc, "23:30:15") {
		t.Error("markdown contains the local wall-clock time instead of UTC")
	}
}

func TestIntroFormatsTimeInUTC(t *testing.T) {
	for _, c := range []struct {
		name string
		in   time.Time
		want string
	}{
		{"utc", time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), "Generated 2025-01-02 03:04:05 UTC by"},
		{"east of utc", time.Date(2025, 1, 2, 1, 0, 0, 0, time.FixedZone("UTC+3", 3*3600)), "Generated 2025-01-01 22:00:00 UTC by"},
		{"west of utc crossing midnight", time.Date(2025, 12, 31, 22, 0, 0, 0, time.FixedZone("UTC-4", -4*3600)), "Generated 2026-01-01 02:00:00 UTC by"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := intro(c.in); !strings.HasPrefix(got, c.want) {
				t.Errorf("intro() = %.60q..., want prefix %q", got, c.want)
			}
		})
	}
}

func TestEveryBatchAppearsInTheMarkdown(t *testing.T) {
	_, doc := sharedReport(t)
	for _, b := range []string{"B1", "B2", "B3", "B4", "B5", "B7"} {
		t.Run(b, func(t *testing.T) {
			if !strings.Contains(doc, "| "+b+" |") {
				t.Errorf("no %s row in the markdown", b)
			}
		})
	}
}

// B6 needs the Python worker. Without it the batch degrades to Reference rows;
// with it, it contributes gating checks. Either is acceptable, absence is not.
func TestB6IsPresentAsGatingOrReferenceRows(t *testing.T) {
	r, doc := sharedReport(t)
	var gating, refs int
	for _, c := range r.Checks {
		if c.Batch != "B6" {
			continue
		}
		if c.Reference {
			refs++
		} else {
			gating++
		}
	}
	if gating+refs == 0 {
		t.Fatal("no B6 rows at all")
	}
	if !strings.Contains(doc, "| B6 |") {
		t.Error("B6 rows exist but none rendered in the markdown")
	}
	t.Logf("B6: %d gating, %d reference rows", gating, refs)
}
