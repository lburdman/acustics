package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mburdman/acustics/internal/golden"
)

var fixedTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func fixedNow() time.Time { return fixedTime }

func passingReport(time.Time) golden.Report {
	r := golden.Report{Title: "Test Report", Intro: "intro"}
	r.Int("B1", "modes", 3, 3)
	return r
}

func failingReport(time.Time) golden.Report {
	r := golden.Report{Title: "Test Report", Intro: "intro"}
	r.Int("B1", "modes", 3, 3)
	r.Int("B1", "other modes", 3, 4)
	return r
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("boom") }

func invoke(runner func(time.Time) golden.Report, args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = runWith(args, &o, &e, fixedNow, runner)
	return code, o.String(), e.String()
}

func TestRunWritesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.md")
	code, stdout, stderr := invoke(passingReport, "-out", path)
	if code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if !strings.HasPrefix(string(data), "# Test Report\n") {
		t.Errorf("report does not start with header: %q", data)
	}
	if !strings.Contains(stderr, "validate: 1 gating checks, 0 failing") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunStdout(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	code, stdout, stderr := invoke(passingReport, "-out", "-")
	if code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if !strings.HasPrefix(stdout, "# Test Report\n") {
		t.Errorf("stdout = %q", stdout)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("unexpected files written: %v", entries)
	}
	if !strings.Contains(stderr, "1 gating checks, 0 failing") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunStdoutWriteError(t *testing.T) {
	for _, tc := range []struct {
		name   string
		runner func(time.Time) golden.Report
		args   []string
	}{
		{"passing", passingReport, []string{"-out", "-"}},
		{"failing strict", failingReport, []string{"-out", "-", "-strict"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var e bytes.Buffer
			code := runWith(tc.args, errWriter{}, &e, fixedNow, tc.runner)
			if code != 2 {
				t.Errorf("code = %d, want 2", code)
			}
			if !strings.Contains(e.String(), "validate: writing report: boom") {
				t.Errorf("stderr = %q", e.String())
			}
			if strings.Contains(e.String(), "gating checks") {
				t.Errorf("summary printed despite write failure: %q", e.String())
			}
		})
	}
}

func TestRunUnwritablePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "report.md")
	code, _, stderr := invoke(passingReport, "-out", path)
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
	if !strings.Contains(stderr, "writing report") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunBadFlag(t *testing.T) {
	code, _, stderr := invoke(passingReport, "-nope")
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
	if !strings.Contains(stderr, "flag provided but not defined") {
		t.Errorf("stderr = %q", stderr)
	}
	// The usage header names the invoked binary, as the global FlagSet did.
	if !strings.Contains(stderr, "Usage of "+os.Args[0]+":") {
		t.Errorf("stderr lacks usage header for %q: %q", os.Args[0], stderr)
	}
}

func TestRunFailingChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"without strict", nil, 0},
		{"with strict", []string{"-strict"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.md")
			code, _, stderr := invoke(failingReport, append([]string{"-out", path}, tc.args...)...)
			if code != tc.want {
				t.Errorf("code = %d, want %d", code, tc.want)
			}
			if !strings.Contains(stderr, "2 gating checks, 1 failing") {
				t.Errorf("stderr = %q", stderr)
			}
			if !strings.Contains(stderr, "see "+path+" for obtained vs expected") {
				t.Errorf("stderr missing pointer line: %q", stderr)
			}
			if _, err := os.Stat(path); err != nil {
				t.Errorf("report not written: %v", err)
			}
		})
	}
}

func TestRunPassingStrict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.md")
	code, _, stderr := invoke(passingReport, "-out", path, "-strict")
	if code != 0 {
		t.Errorf("code = %d, want 0", code)
	}
	if strings.Contains(stderr, "obtained vs expected") {
		t.Errorf("unexpected pointer line: %q", stderr)
	}
}

func TestRunPassesNowToRunner(t *testing.T) {
	var got time.Time
	runner := func(ts time.Time) golden.Report { got = ts; return passingReport(ts) }
	invoke(runner, "-out", "-")
	if !got.Equal(fixedTime) {
		t.Errorf("runner time = %v, want %v", got, fixedTime)
	}
}
