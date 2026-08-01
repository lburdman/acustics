package golden_test

import (
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/golden"
)

func TestReportRecordsPassingNumericCheck(t *testing.T) {
	var r golden.Report
	r.Num("B2", "RT_mid untreated (Eyring)", 2.78, 2.7835, golden.RelPct(5), "s")

	if got := r.Failures(); got != 0 {
		t.Fatalf("Failures() = %d, want 0", got)
	}
	if got := len(r.Checks); got != 1 {
		t.Fatalf("len(Checks) = %d, want 1", got)
	}
	if !r.Checks[0].Pass {
		t.Error("check should have passed")
	}
}

func TestReportRecordsFailingNumericCheckWithDeviation(t *testing.T) {
	var r golden.Report
	r.Num("B2", "RT_mid optimal (Eyring)", 0.40, 0.4477, golden.RelPct(8), "s")

	if got := r.Failures(); got != 1 {
		t.Fatalf("Failures() = %d, want 1", got)
	}
	c := r.Checks[0]
	if c.Pass {
		t.Error("check should have failed: 0.4477 is outside 0.40 +/-8%")
	}
	if !strings.Contains(c.Deviation, "11.9") {
		t.Errorf("Deviation = %q, want it to report ~+11.9%%", c.Deviation)
	}
}

func TestReportCountsIntAndBoolChecks(t *testing.T) {
	var r golden.Report
	r.Int("B4", "total modes <= 300 Hz", 92, 92)
	r.Int("B4", "axial modes", 13, 11)
	r.Bool("B4", "Y/Z overlap flagged", true, true)
	r.Bool("B4", "Bolt OK", true, false)

	if got, want := r.Failures(), 2; got != want {
		t.Fatalf("Failures() = %d, want %d", got, want)
	}
}

// An order-of-magnitude reference (ADR 0006) is informational: it is rendered in
// the report but must never count as a failure, because the two numbers come
// from different physical models.
func TestOrderReferenceNeverCountsAsFailure(t *testing.T) {
	var r golden.Report
	r.Reference("B6", "image-source RT60 vs statistical", "2.78 s", "1.90 s",
		"different models; order only")

	if got := r.Failures(); got != 0 {
		t.Fatalf("Failures() = %d, want 0: a reference must not gate", got)
	}
	if !r.Checks[0].Reference {
		t.Error("check should be marked as a reference")
	}
}

func TestMarkdownContainsBatchNameExpectedObtainedAndVerdict(t *testing.T) {
	var r golden.Report
	r.Num("B1", "Volume", 21.303, 21.303, golden.RelPct(0.5), "m3")
	r.Num("B2", "RT_mid optimal (Eyring)", 0.40, 0.4477, golden.RelPct(8), "s")

	md := r.Markdown()
	for _, want := range []string{"B1", "B2", "Volume", "RT_mid optimal", "21.303", "0.4477", "PASS", "FAIL"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown report is missing %q", want)
		}
	}
}

func TestMarkdownReportsSummaryCounts(t *testing.T) {
	var r golden.Report
	r.Int("B4", "modes", 92, 92)
	r.Int("B4", "axial", 13, 13)
	r.Num("B2", "RT_mid optimal", 0.40, 0.4477, golden.RelPct(8), "s")

	md := r.Markdown()
	if !strings.Contains(md, "3") || !strings.Contains(md, "1") {
		t.Errorf("markdown must summarise total and failing check counts, got:\n%s", md)
	}
}

func TestReportIsUsableAsZeroValue(t *testing.T) {
	var r golden.Report
	if r.Failures() != 0 {
		t.Error("zero-value Report should report no failures")
	}
	if md := r.Markdown(); md == "" {
		t.Error("zero-value Report should still render a document")
	}
}
