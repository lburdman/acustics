// Command figure draws the modal census as an SVG.
//
// It exists so the picture and the engine cannot disagree. The figure is used
// outside this repository — it is the cover of the project's portfolio entry —
// and a hand-drawn or hand-edited version of it would be an illustration of a
// claim rather than the claim itself. This command reads the same
// [reference.Room] and calls the same [modal.Analyze] that the golden validator
// does, so if the engine's answer ever changes, `make figure` changes the
// picture with it.
//
// Output is SVG and nothing else. Rasterising is a separate concern with a
// separate toolchain, and pulling one in here would cost this module its only
// real luxury: a core with no third-party dependencies at all. Every consumer
// so far already has a rasteriser.
//
// # Encoding
//
// The three mode classes are NOT a categorical palette. They are ordered by how
// many room dimensions the standing wave involves, and the engine already
// carries that ordering as an energy weight — axial 1, tangential 1/2, oblique
// 1/4 (see [modal.Classify]). The drawing therefore encodes weight
// sequentially, as tick height and ink darkness together, and leaves identity
// to lane position plus a written label. Nothing here is legible only by hue,
// which is what keeps it readable in greyscale, in print, and to a colourblind
// reader without a second version.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/reference"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is main with its environment passed in, so tests can drive the command
// without a subprocess. It returns the process exit code: 0 on success, 1 on an
// engine, render or write failure, 2 on a flag error.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("figure", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		out  = fs.String("out", "docs/modal-distribution.svg", "file to write the SVG to; \"-\" writes to stdout")
		lx   = fs.Float64("lx", 0, "room length in m (default: the reference room's 3.0)")
		ly   = fs.Float64("ly", 0, "room width in m (default: the reference room's 2.7)")
		lz   = fs.Float64("lz", 0, "room height in m (default: the reference room's 2.63)")
		fMax = fs.Float64("fmax", modal.DefaultFMaxHz, "enumeration ceiling in Hz")
	)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	room := reference.Room()
	if *lx > 0 || *ly > 0 || *lz > 0 {
		room = geom.Room{Lx: *lx, Ly: *ly, Lz: *lz}
	}

	analysis, err := modal.Analyze(room, modal.Options{FMaxHz: *fMax})
	if err != nil {
		fmt.Fprintf(stderr, "figure: %v\n", err)
		return 1
	}

	svg, err := render(room, *fMax, analysis)
	if err != nil {
		fmt.Fprintf(stderr, "figure: %v\n", err)
		return 1
	}

	if *out == "-" {
		if _, err := io.WriteString(stdout, svg); err != nil {
			fmt.Fprintf(stderr, "figure: %v\n", err)
			return 1
		}
		return 0
	}
	if err := os.WriteFile(*out, []byte(svg), 0o644); err != nil {
		fmt.Fprintf(stderr, "figure: %v\n", err)
		return 1
	}
	c := analysis.Counts
	fmt.Fprintf(stdout, "wrote %s — %d modes below %.0f Hz (%d axial, %d tangential, %d oblique)\n",
		*out, c.Total, *fMax, c.Axial, c.Tangential, c.Oblique)
	return 0
}

/*
Canvas geometry. The 2.5:1 frame is not arbitrary — it is the shape the
consuming layout gives a wide figure, and a frequency axis wants the width far
more than it wants the height.
*/
const (
	width      = 1500.0
	height     = 600.0
	marginL    = 196.0 // the lane labels live here
	marginR    = 56.0
	marginTop  = 146.0
	marginBot  = 96.0
	axisFloorY = 50.0 // Hz at the left edge
)

/*
The palette is the consuming site's, named here rather than guessed: paper,
ink, slate, rule, accent. Four of the five are a neutral lightness ramp, which
is exactly what a sequential encoding wants; the accent is spent once.
*/
const (
	colPaper  = "#e8e6e0"
	colInk    = "#15171b"
	colSlate  = "#585c64"
	colRule   = "#85827b"
	colAccent = "#1e3fd8"
)

const monoStack = "Menlo, 'IBM Plex Mono', ui-monospace, monospace"

// lane is one mode class, drawn as a rug of hairlines on its own baseline.
type lane struct {
	kind   modal.Type
	label  string
	weight string // written out, because tick height alone should not have to carry it
	tick   float64
	colour string
	stroke float64
}

// Heaviest first, top to bottom, so the eye meets the dominant class first.
var lanes = []lane{
	{modal.Axial, "AXIAL", "1", 74, colInk, 2},
	{modal.Tangential, "TANGENTIAL", "1/2", 50, colSlate, 1.7},
	{modal.Oblique, "OBLIQUE", "1/4", 32, colRule, 1.5},
}

func render(room geom.Room, fMax float64, analysis modal.Analysis) (string, error) {
	if len(analysis.Modes) == 0 {
		return "", fmt.Errorf("no modes below %.0f Hz — nothing to draw", fMax)
	}

	x := func(f float64) float64 {
		return marginL + (f-axisFloorY)/(fMax-axisFloorY)*(width-marginL-marginR)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f">`,
		width, height, width, height)
	fmt.Fprintf(&b, `<rect width="%.0f" height="%.0f" fill="%s"/>`, width, height, colPaper)

	// Title block. The headline is the census, because that is the result.
	fmt.Fprintf(&b, `<text x="%.0f" y="56" font-family="%s" font-size="34" font-weight="600" fill="%s" letter-spacing="0.5">%d modes below %.0f Hz</text>`,
		marginL, monoStack, colInk, analysis.Counts.Total, fMax)
	fmt.Fprintf(&b, `<text x="%.0f" y="84" font-family="%s" font-size="16" fill="%s" letter-spacing="0.6">%.2f × %.2f × %.2f m   ·   V = %.3f m³   ·   c = %.0f m/s</text>`,
		marginL, monoStack, colSlate, room.Lx, room.Ly, room.Lz, room.Volume(), room.SpeedOfSound())
	fmt.Fprintf(&b, `<line x1="%.0f" y1="98" x2="%.0f" y2="98" stroke="%s" stroke-width="1" opacity="0.5"/>`,
		marginL, width-marginR, colRule)

	laneGap := (height - marginTop - marginBot) / float64(len(lanes))
	for i, ln := range lanes {
		rows := modesOfType(analysis.Modes, ln.kind)
		base := marginTop + laneGap*float64(i) + laneGap*0.8

		fmt.Fprintf(&b, `<text x="%.0f" y="%.2f" text-anchor="end" font-family="%s" font-size="15" font-weight="600" fill="%s" letter-spacing="1.2">%s</text>`,
			marginL-22, base-6, monoStack, colInk, ln.label)
		fmt.Fprintf(&b, `<text x="%.0f" y="%.2f" text-anchor="end" font-family="%s" font-size="13" fill="%s">%d · weight %s</text>`,
			marginL-22, base+15, monoStack, colSlate, len(rows), ln.weight)

		fmt.Fprintf(&b, `<line x1="%.0f" y1="%.2f" x2="%.0f" y2="%.2f" stroke="%s" stroke-width="1" opacity="0.42"/>`,
			marginL, base, width-marginR, base, colRule)

		for _, m := range rows {
			px := x(m.FreqHz)
			fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.1f"/>`,
				px, base, px, base-ln.tick, ln.colour, ln.stroke)
		}
	}

	// The fundamental: the lowest frequency the room supports, and the single
	// number a reader should leave with. It gets the only accent on the figure.
	f0 := analysis.Modes[0]
	for _, m := range analysis.Modes {
		if m.FreqHz < f0.FreqHz {
			f0 = m
		}
	}
	fx := x(f0.FreqHz)
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="1.2" stroke-dasharray="3 4" opacity="0.8"/>`,
		fx, marginTop-18, fx, height-marginBot+10, colAccent)
	fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-family="%s" font-size="15" font-weight="600" fill="%s" letter-spacing="0.4">f₀ = %.2f Hz  (%d,%d,%d)</text>`,
		fx+12, marginTop-26, monoStack, colAccent, f0.FreqHz, f0.NX, f0.NY, f0.NZ)

	// Frequency axis.
	axisY := height - marginBot + 10
	fmt.Fprintf(&b, `<line x1="%.0f" y1="%.2f" x2="%.0f" y2="%.2f" stroke="%s" stroke-width="1.2"/>`,
		marginL, axisY, width-marginR, axisY, colInk)
	for f := axisFloorY; f <= fMax+0.001; f += 25 {
		px := x(f)
		major := math.Mod(f, 50) == 0
		tick := 5.0
		if major {
			tick = 9
		}
		fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="1"/>`,
			px, axisY, px, axisY+tick, colInk)
		if major {
			fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" text-anchor="middle" font-family="%s" font-size="15" fill="%s">%.0f</text>`,
				px, axisY+30, monoStack, colSlate, f)
		}
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="%.2f" text-anchor="end" font-family="%s" font-size="14" fill="%s" letter-spacing="1">FREQUENCY / Hz</text>`,
		width-marginR, axisY+54, monoStack, colRule)
	// Height is doing work, so it is stated rather than left to be inferred.
	fmt.Fprintf(&b, `<text x="%.0f" y="%.2f" font-family="%s" font-size="14" fill="%s" letter-spacing="0.4">tick height ∝ modal energy weight</text>`,
		marginL, axisY+54, monoStack, colRule)

	b.WriteString("</svg>")
	return b.String(), nil
}

// modesOfType returns the modes of one class, ascending by frequency.
func modesOfType(modes []modal.Mode, t modal.Type) []modal.Mode {
	var out []modal.Mode
	for _, m := range modes {
		if m.Type == t {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FreqHz < out[j].FreqHz })
	return out
}
