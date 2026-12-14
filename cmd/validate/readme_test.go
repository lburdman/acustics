package main

import (
	"errors"
	"fmt"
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

// emphasis removes Markdown bold/italic/code markers so they cannot split the
// statement; trailingFailing detects any failing mention right after it.
var (
	emphasis        = regexp.MustCompile("[*_`]+")
	trailingFailing = regexp.MustCompile(`(?i)^[\s,;.:()-]*\S*\s*\d*\s*failing`)
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

// countGatingChecks parses the gating-check statement in text. A failing count
// that is omitted is derived as total minus passing; an explicit one must agree.
func countGatingChecks(text string) (total, passing, failing int, err error) {
	text = emphasis.ReplaceAllString(text, "")
	loc := gatingCounts.FindStringSubmatchIndex(text)
	if loc == nil {
		return 0, 0, 0, errors.New(`no "N gating checks, N passing" statement found; has its wording changed?`)
	}
	m := gatingCounts.FindStringSubmatch(text)
	if m[3] == "" && trailingFailing.MatchString(text[loc[1]:]) {
		return 0, 0, 0, errors.New(`a failing count follows the passing count but could not be parsed`)
	}
	total, _ = strconv.Atoi(m[1])
	passing, _ = strconv.Atoi(m[2])
	failing = total - passing
	if m[3] != "" {
		if stated, _ := strconv.Atoi(m[3]); stated != failing {
			return 0, 0, 0, fmt.Errorf("states %d failing but %d gating checks, %d passing imply %d failing", stated, total, passing, failing)
		}
	}
	return total, passing, failing, nil
}

func parseGatingCounts(t *testing.T, name, text string) (total, passing, failing int) {
	t.Helper()
	total, passing, failing, err := countGatingChecks(text)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return total, passing, failing
}

func TestCountGatingChecks(t *testing.T) {
	cases := []struct {
		name, text string
		total      int
		pass       int
		fail       int
		wantErr    bool
	}{
		{"explicit", "**Current state: 78 gating\nchecks, 77 passing, 1 failing.**", 78, 77, 1, false},
		{"omitted failing is derived", "78 gating checks, 78 passing", 78, 78, 0, false},
		{"omitted failing nonzero", "78 gating checks, 77 passing", 78, 77, 1, false},
		{"explicit contradicts arithmetic", "78 gating checks, 78 passing, 1 failing", 0, 0, 0, true},
		{"emphasized failing contradicts", "78 gating checks, 78 passing, **1 failing**", 0, 0, 0, true},
		{"emphasized consistent", "**78 gating checks**, **77 passing**, **1 failing**", 78, 77, 1, false},
		{"unparsable failing", "78 gating checks, 78 passing, one failing", 0, 0, 0, true},
		{"no statement", "nothing here", 0, 0, 0, true},
	}
	for _, c := range cases {
		total, pass, fail, err := countGatingChecks(c.text)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", c.name, err, c.wantErr)
			continue
		}
		if total != c.total || pass != c.pass || fail != c.fail {
			t.Errorf("%s: got %d/%d/%d, want %d/%d/%d", c.name, total, pass, fail, c.total, c.pass, c.fail)
		}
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

	if rTotal != vTotal || rPass != vPass || rFail != vFail {
		t.Errorf("README.md says %d gating checks, %d passing, %d failing; VALIDATION_REPORT.md says %d gating checks, %d passing, %d failing",
			rTotal, rPass, rFail, vTotal, vPass, vFail)
	}
}
