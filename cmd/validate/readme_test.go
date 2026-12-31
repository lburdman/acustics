package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	readmePath = "../../README.md"
	reportPath = "../../VALIDATION_REPORT.md"
	repoPath   = "../.."
	adrPath    = "../../docs/adr"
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

// layoutRow captures the path in the first cell of a Layout table row.
var layoutRow = regexp.MustCompile("(?m)^\\|\\s*`([^`]+)`\\s*\\|")

// adrRange matches a range of ADR numbers such as "0007–0016".
var adrRange = regexp.MustCompile(`\b\d{4}\s*[-–—]\s*(\d{4})\b`)

// layoutPaths returns the paths that have a row in the "## Layout" section.
func layoutPaths(readme string) (map[string]bool, error) {
	_, section, found := strings.Cut(readme, "\n## Layout\n")
	if !found {
		return nil, errors.New(`no "## Layout" section found`)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	paths := map[string]bool{}
	for _, m := range layoutRow.FindAllStringSubmatch(section, -1) {
		paths[strings.TrimSuffix(m[1], "/")] = true
	}
	return paths, nil
}

// adrRangeEnd returns the highest number that any stated ADR range ends at.
func adrRangeEnd(text string) (int, error) {
	end := 0
	for _, m := range adrRange.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.Atoi(m[1])
		end = max(end, n)
	}
	if end == 0 {
		return 0, errors.New(`no ADR range such as "0001–0006" found; has its wording changed?`)
	}
	return end, nil
}

func TestLayoutPaths(t *testing.T) {
	text := "| `cmd/before` | x |\n\n## Layout\n\n| Path | Contents |\n|---|---|\n" +
		"| `cmd/a` | mentions `cmd/b` |\n| `internal/c/` | x |\n\n## Next\n\n| `cmd/after` | x |\n"
	got, err := layoutPaths(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got["cmd/a"] || !got["internal/c"] {
		t.Errorf("got %v, want cmd/a and internal/c only", got)
	}
	if _, err := layoutPaths("no table here"); err == nil {
		t.Error("a README without a Layout section was accepted")
	}
}

func TestADRRangeEnd(t *testing.T) {
	cases := []struct {
		name, text string
		want       int
		wantErr    bool
	}{
		{"highest of several", "ADRs 0001–0006 came first; 0007–0022 followed", 22, false},
		{"hyphen across a line break", "ADRs 0007-\n0016", 16, false},
		{"a link is not a range", "[0002](docs/adr/0002-two-regime-architecture.md)", 0, true},
		{"no range", "nothing here", 0, true},
	}
	for _, c := range cases {
		got, err := adrRangeEnd(c.text)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%s: got %d, err %v; want %d, wantErr %v", c.name, got, err, c.want, c.wantErr)
		}
	}
}

// Every directory under cmd/ and internal/ must have a row in the README's
// Layout table.
func TestReadmeLayoutListsEveryPackageDirectory(t *testing.T) {
	listed, err := layoutPaths(readFile(t, readmePath))
	if err != nil {
		t.Fatalf("README.md: %v", err)
	}

	repo := os.DirFS(repoPath)
	for _, root := range []string{"cmd", "internal"} {
		err := fs.WalkDir(repo, root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && path != root && !listed[path] {
				t.Errorf("README.md: the Layout table has no row for `%s`", path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
}

// The ADR range the README states must end at the newest ADR.
func TestReadmeADRRangeIsCurrent(t *testing.T) {
	entries, err := os.ReadDir(adrPath)
	if err != nil {
		t.Fatalf("reading %s: %v", adrPath, err)
	}
	highest := 0
	for _, e := range entries {
		prefix, _, _ := strings.Cut(e.Name(), "-")
		if n, err := strconv.Atoi(prefix); err == nil {
			highest = max(highest, n)
		}
	}
	if highest == 0 {
		t.Fatalf("no numbered ADRs found in %s", adrPath)
	}

	end, err := adrRangeEnd(readFile(t, readmePath))
	if err != nil {
		t.Fatalf("README.md: %v", err)
	}
	if end != highest {
		t.Errorf("README.md's ADR range ends at %04d; the highest ADR in docs/adr/ is %04d", end, highest)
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
