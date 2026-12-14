package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/reference"
)

// renderReference is the figure the repository actually ships: the reference
// room, at the default ceiling.
func renderReference(t *testing.T) (string, modal.Analysis) {
	t.Helper()
	room := reference.Room()
	analysis, err := modal.Analyze(room, modal.Options{FMaxHz: modal.DefaultFMaxHz})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	svg, err := render(room, modal.DefaultFMaxHz, analysis)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return svg, analysis
}

// The whole reason this command exists: the picture must carry the engine's
// census, not a number typed in beside it.
//
// Asserting the reference figure alone would not show that — a hardcoded "92"
// passes it. So this renders a second, deliberately lower ceiling as well: a
// figure whose headline is really derived reports a *smaller* census there,
// while a literal reports the same number twice.
func TestHeadlineFollowsTheEngineAcrossCeilings(t *testing.T) {
	room := reference.Room()

	headlineAt := func(fMax float64) (string, int) {
		t.Helper()
		analysis, err := modal.Analyze(room, modal.Options{FMaxHz: fMax})
		if err != nil {
			t.Fatalf("Analyze at %.0f Hz: %v", fMax, err)
		}
		svg, err := render(room, fMax, analysis)
		if err != nil {
			t.Fatalf("render at %.0f Hz: %v", fMax, err)
		}
		want := strconv.Itoa(analysis.Counts.Total) + " modes below " + strconv.FormatFloat(fMax, 'f', 0, 64) + " Hz"
		if !strings.Contains(svg, want) {
			t.Errorf("headline at %.0f Hz missing %q", fMax, want)
		}
		return svg, analysis.Counts.Total
	}

	_, full := headlineAt(modal.DefaultFMaxHz)
	_, half := headlineAt(150)

	if half >= full {
		t.Fatalf("a 150 Hz ceiling reported %d modes against %d at 300 Hz — the census is not being read", half, full)
	}
}

// One hairline per mode, and no extras. Counted per lane, because a lane that
// silently dropped its modes would still leave the headline correct.
func TestEveryModeIsDrawnExactlyOnce(t *testing.T) {
	svg, analysis := renderReference(t)

	perLane := map[modal.Type]int{
		modal.Axial:      analysis.Counts.Axial,
		modal.Tangential: analysis.Counts.Tangential,
		modal.Oblique:    analysis.Counts.Oblique,
	}

	for _, ln := range lanes {
		// Mode hairlines are the only strokes drawn at each lane's own width.
		pattern := `stroke="` + ln.colour + `" stroke-width="` + strconv.FormatFloat(ln.stroke, 'f', 1, 64) + `"`
		got := strings.Count(svg, pattern)
		if want := perLane[ln.kind]; got != want {
			t.Errorf("%s: drew %d hairlines, engine reports %d", ln.kind, got, want)
		}
	}

	total := 0
	for _, n := range perLane {
		total += n
	}
	if total != analysis.Counts.Total {
		t.Fatalf("lane counts sum to %d, census total is %d", total, analysis.Counts.Total)
	}
}

// A mode plotted outside the frame is a mode the reader cannot see, which is
// the same defect as not drawing it. The x scale is only correct while every
// frequency lands inside the plot area.
func TestNoMarkEscapesTheFrame(t *testing.T) {
	svg, _ := renderReference(t)

	re := regexp.MustCompile(`<line x1="([0-9.]+)"`)
	matches := re.FindAllStringSubmatch(svg, -1)
	if len(matches) == 0 {
		t.Fatal("no lines in the SVG at all")
	}
	for _, m := range matches {
		x, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatalf("unparseable x1 %q: %v", m[1], err)
		}
		if x < marginL-1 || x > width-marginR+1 {
			t.Errorf("mark at x=%.2f is outside the plot area [%.0f, %.0f]", x, marginL, width-marginR)
		}
	}
}

// The fundamental is the one number the figure calls out, so it must be the
// actual lowest mode rather than the first one enumeration happened to yield.
func TestFundamentalIsTheLowestMode(t *testing.T) {
	svg, analysis := renderReference(t)

	lowest := analysis.Modes[0].FreqHz
	for _, m := range analysis.Modes {
		if m.FreqHz < lowest {
			lowest = m.FreqHz
		}
	}

	want := "f₀ = " + strconv.FormatFloat(lowest, 'f', 2, 64) + " Hz"
	if !strings.Contains(svg, want) {
		t.Errorf("figure does not label the lowest mode; wanted %q", want)
	}
}

// Identity must survive greyscale and colourblindness, so each class carries a
// written label rather than relying on its ink step.
func TestEachLaneIsLabelledInText(t *testing.T) {
	svg, _ := renderReference(t)

	for _, ln := range lanes {
		if !strings.Contains(svg, ">"+ln.label+"<") {
			t.Errorf("lane %s has no text label", ln.kind)
		}
		if !strings.Contains(svg, "weight "+ln.weight) {
			t.Errorf("lane %s does not state its energy weight", ln.kind)
		}
	}
	if !strings.Contains(svg, "tick height ∝ modal energy weight") {
		t.Error("the height encoding is never stated")
	}
}

// An empty band is a caller error worth reporting, not an empty picture.
func TestEmptyCensusIsAnError(t *testing.T) {
	room := reference.Room()
	if _, err := render(room, 300, modal.Analysis{}); err == nil {
		t.Fatal("rendering an empty census should fail, but it succeeded")
	}
}

// runFigure drives run in-process and returns its exit code and both streams.
func runFigure(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

func TestRunStdoutWritesWellFormedSVG(t *testing.T) {
	code, stdout, stderr := runFigure(t, "-out", "-")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty, got %q", stderr)
	}
	if !strings.HasPrefix(stdout, "<svg") || !strings.HasSuffix(stdout, "</svg>") {
		t.Errorf("stdout is not a bare SVG document (%d bytes)", len(stdout))
	}
}

func TestRunFileModeMatchesStdout(t *testing.T) {
	_, want, _ := runFigure(t, "-out", "-")

	path := filepath.Join(t.TempDir(), "fig.svg")
	code, stdout, stderr := runFigure(t, "-out", path)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty, got %q", stderr)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("output file not written: %v", err)
	}
	if string(got) != want {
		t.Error("file output differs from -out - output")
	}
	if !strings.HasPrefix(stdout, "wrote "+path) || !strings.Contains(stdout, "modes below 300 Hz") {
		t.Errorf("unexpected summary line %q", stdout)
	}
}

func TestRunCustomDimensionsChangeTheFigure(t *testing.T) {
	_, def, _ := runFigure(t, "-out", "-")
	code, custom, stderr := runFigure(t, "-out", "-", "-lx", "5", "-ly", "4", "-lz", "3")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if custom == def {
		t.Error("custom room produced the same figure as the default")
	}
	if !strings.Contains(custom, "5.00 × 4.00 × 3.00 m") {
		t.Error("custom dimensions are not stated in the figure")
	}
}

func TestRunRuntimeErrorsExitOne(t *testing.T) {
	cases := map[string][]string{
		"invalid dimensions": {"-out", "-", "-lx", "0", "-ly", "2", "-lz", "-1"},
		"empty census":       {"-out", "-", "-fmax", "1"},
		"negative ceiling":   {"-out", "-", "-fmax", "-5"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runFigure(t, args...)
			if code != 1 {
				t.Errorf("exit %d, want 1 (stderr %q)", code, stderr)
			}
			if !strings.HasPrefix(stderr, "figure: ") {
				t.Errorf("stderr %q lacks the figure: prefix", stderr)
			}
			if stdout != "" {
				t.Errorf("nothing should reach stdout on failure, got %d bytes", len(stdout))
			}
		})
	}
}

func TestRunUnwritablePathExitsOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "fig.svg")
	code, _, stderr := runFigure(t, "-out", path)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "figure: ") {
		t.Errorf("stderr %q lacks the figure: prefix", stderr)
	}
}

func TestRunUnknownFlagExitsTwo(t *testing.T) {
	code, stdout, stderr := runFigure(t, "-bogus")
	if code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
	if stdout != "" {
		t.Errorf("stdout should be empty, got %d bytes", len(stdout))
	}
	if !strings.Contains(stderr, "bogus") {
		t.Errorf("stderr %q does not name the bad flag", stderr)
	}
}

// The committed figure is the project's cover, so it must be exactly what the
// engine draws today. A hand edit or a stale engine change fails here.
func TestCommittedSVGMatchesEngine(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "docs", "modal-distribution.svg"))
	if err != nil {
		t.Fatalf("read committed figure: %v", err)
	}
	code, got, stderr := runFigure(t, "-out", "-")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if got != string(want) {
		t.Error("docs/modal-distribution.svg is out of date with the engine; run `make figure` and commit the result")
	}
}
