package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	readmePath = "../../README.md"
	reportPath = "../../VALIDATION_REPORT.md"
)

// gatingCounts matches "78 gating checks, 78 passing, 0 failing", tolerating
// bold markers, extra whitespace (including line breaks) and case.
var gatingCounts = regexp.MustCompile(`(?i)(\d+)\s+gating\s+checks?,\s*(\d+)\s+passing(?:,\s*(\d+)\s+failing)?`)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

func parseGatingCounts(t *testing.T, name, text string) (total, passing, failing int) {
	t.Helper()
	m := gatingCounts.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("%s: no \"N gating checks, N passing\" statement found; has its wording changed?", name)
	}
	total, _ = strconv.Atoi(m[1])
	passing, _ = strconv.Atoi(m[2])
	failing = -1 // not stated
	if m[3] != "" {
		failing, _ = strconv.Atoi(m[3])
	}
	return total, passing, failing
}

func TestParseGatingCounts(t *testing.T) {
	total, passing, failing := parseGatingCounts(t, "sample", "**Current state: 78 gating\nchecks, 77 passing, 1 failing.**")
	if total != 78 || passing != 77 || failing != 1 {
		t.Errorf("got %d/%d/%d, want 78/77/1", total, passing, failing)
	}
}

// README.md must not claim a deliberate failure, and its gating-check counts
// must agree with the generated VALIDATION_REPORT.md.
func TestReadmeMatchesValidationReport(t *testing.T) {
	readme := readFile(t, readmePath)
	report := readFile(t, reportPath)

	if strings.Contains(strings.ToLower(readme), "one failure, on purpose") {
		t.Errorf("README.md still says validation reports \"one failure, on purpose\"")
	}

	rTotal, rPass, rFail := parseGatingCounts(t, "README.md", readme)
	vTotal, vPass, vFail := parseGatingCounts(t, "VALIDATION_REPORT.md", report)

	if rTotal != vTotal || rPass != vPass {
		t.Errorf("README.md says %d gating checks, %d passing; VALIDATION_REPORT.md says %d gating checks, %d passing",
			rTotal, rPass, vTotal, vPass)
	}
	if rFail >= 0 && vFail >= 0 && rFail != vFail {
		t.Errorf("README.md says %d failing; VALIDATION_REPORT.md says %d failing", rFail, vFail)
	}
}
