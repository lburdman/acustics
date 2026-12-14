// Command acli prints the reverberation time of a room, per octave band, by
// both Sabine and Eyring-Norris.
//
// With no flags it reports the PRD §8 reference room untreated, which is the
// project's demonstrable vertical slice: one command, correct numbers, no
// server and no configuration.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

func main() {
	var (
		lx       = flag.Float64("lx", 0, "room length in m (default: the reference room's 3.0)")
		ly       = flag.Float64("ly", 0, "room width in m (default: the reference room's 2.7)")
		lz       = flag.Float64("lz", 0, "room height in m (default: the reference room's 2.63)")
		scenario = flag.String("scenario", "untreated", "treatment: untreated | carpet-panels | optimal")
		all      = flag.Bool("all", false, "print every scenario as a comparison table")
		modes    = flag.Bool("modes", false, "append the modal census: mode counts, Schroeder frequency, overlaps and room proportions")
		fmax     = flag.Float64("fmax", 0, "modal enumeration ceiling in Hz with -modes (default: modal.DefaultFMaxHz)")
	)
	flag.Parse()

	if err := run(os.Stdout, *lx, *ly, *lz, *scenario, *all, modalOptions{Enabled: *modes, FMaxHz: *fmax}); err != nil {
		fmt.Fprintf(os.Stderr, "acli: %v\n", err)
		os.Exit(1)
	}
}

// modalOptions controls the optional modal section printed after the RT60 table.
type modalOptions struct {
	// Enabled turns the section on; when false run's output is the RT60 report only.
	Enabled bool
	// FMaxHz is the enumeration ceiling. 0 means modal.DefaultFMaxHz.
	FMaxHz float64
}

// maxOverlapLines caps how many overlap pairs the modal section lists.
const maxOverlapLines = 10

func run(out io.Writer, lx, ly, lz float64, scenario string, all bool, mo modalOptions) error {
	room := reference.Room()
	apertures := reference.Apertures()
	custom := lx > 0 || ly > 0 || lz > 0
	if custom {
		// A custom room keeps no apertures: the reference door and window are
		// sized for the reference walls and may not fit an arbitrary room.
		room = geom.Room{Lx: lx, Ly: ly, Lz: lz}
		apertures = nil
	}

	g, err := geom.New(room, apertures)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Room %.2f x %.2f x %.2f m   V = %.3f m3   S = %.3f m2\n",
		room.Lx, room.Ly, room.Lz, g.Volume(), g.TotalArea())
	if custom {
		fmt.Fprintln(out, "(custom room: no door or window, every surface on its default material)")
	}
	fmt.Fprintf(out, "Catalog %s   c = %.1f m/s\n\n", material.CatalogVersion, room.SpeedOfSound())

	plans := []struct {
		name string
		plan stats.Plan
	}{{scenario, stats.Plan{}}}

	if all {
		plans = []struct {
			name string
			plan stats.Plan
		}{
			{"untreated", reference.Untreated()},
			{"carpet-panels", reference.CarpetAndPanels()},
			{"optimal", reference.Optimal()},
		}
	} else {
		p, err := planFor(scenario)
		if err != nil {
			return err
		}
		plans[0].plan = p
		if plans[0].name == "" {
			plans[0].name = "untreated" // planFor accepts the empty name as untreated
		}
	}
	if custom && (all || scenario != "untreated") {
		return fmt.Errorf("the treatment scenarios are defined against the reference room's surfaces; " +
			"use -scenario untreated with custom dimensions")
	}

	header(out)
	var rtMid float64 // Eyring RT_mid of the first plan: the chosen one, or untreated under -all
	for i, p := range plans {
		res, err := stats.Compute(g, p.plan, material.Catalog())
		if err != nil {
			return err
		}
		if i == 0 {
			rtMid = res.EyringMid
		}
		if len(plans) > 1 {
			fmt.Fprintf(out, "\n%s\n", p.name)
		}
		row(out, "Sabine", res.Sabine, res.SabineMid)
		row(out, "Eyring", res.Eyring, res.EyringMid)
	}

	if len(plans) == 1 {
		res, _ := stats.Compute(g, plans[0].plan, material.Catalog())
		fmt.Fprintf(out, "\nRT_mid (mean of 500 Hz, 1 kHz, 2 kHz): Sabine %.3f s, Eyring %.3f s\n",
			res.SabineMid, res.EyringMid)
	}

	if mo.Enabled {
		basis := "the " + plans[0].name + " scenario"
		if all {
			basis = "the untreated scenario"
		}
		return modalSection(out, room, mo.FMaxHz, rtMid, basis)
	}
	return nil
}

// modalSection prints the modal census of room. rtMid is the Eyring RT_mid the
// Schroeder frequency is derived from and basis names the scenario it came from.
func modalSection(out io.Writer, room geom.Room, fMaxHz, rtMid float64, basis string) error {
	a, err := modal.Analyze(room, modal.Options{FMaxHz: fMaxHz, RTMid: rtMid})
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "\nModal analysis   f_max = %g Hz   c = %.1f m/s\n", a.FMaxHz, a.SpeedOfSoundMps)
	fmt.Fprintf(out, "Modes: %d axial, %d tangential, %d oblique, %d total\n",
		a.Counts.Axial, a.Counts.Tangential, a.Counts.Oblique, a.Counts.Total)
	fmt.Fprintf(out, "Schroeder frequency: %.1f Hz (from Eyring RT_mid = %.3f s, %s)\n",
		a.SchroederHz, rtMid, basis)

	var axial []string
	for _, m := range a.Modes {
		if m.Type == modal.Axial {
			axial = append(axial, fmt.Sprintf("%.2f Hz (%d,%d,%d)", m.FreqHz, m.NX, m.NY, m.NZ))
			if len(axial) == 3 {
				break
			}
		}
	}
	if len(axial) == 0 {
		fmt.Fprintln(out, "Lowest axial modes: none below f_max")
	} else {
		fmt.Fprintf(out, "Lowest axial modes: %s\n", strings.Join(axial, ", "))
	}

	fmt.Fprintf(out, "\nMode overlaps closer than %.1f%%: %d\n", a.OverlapThresholdPct, len(a.Overlaps))
	for i, o := range a.Overlaps {
		if i == maxOverlapLines {
			fmt.Fprintf(out, "  ... and %d more\n", len(a.Overlaps)-maxOverlapLines)
			break
		}
		fmt.Fprintf(out, "  (%d,%d,%d) %.2f Hz  vs  (%d,%d,%d) %.2f Hz   delta %.2f%%\n",
			o.A.NX, o.A.NY, o.A.NZ, o.A.FreqHz, o.B.NX, o.B.NY, o.B.NZ, o.B.FreqHz, o.DeltaPct)
	}

	p := a.Proportion
	fmt.Fprintf(out, "\nRoom ratios: 1 : %.2f : %.2f\n", p.Ratios[1], p.Ratios[2])
	fmt.Fprintf(out, "Bolt: %s   Bonello: %s\n", verdict(p.BoltOK), verdict(p.BonelloOK))
	return nil
}

func verdict(ok bool) string {
	if ok {
		return "pass"
	}
	return "fail"
}

func planFor(name string) (stats.Plan, error) {
	switch strings.ToLower(name) {
	case "untreated", "":
		return reference.Untreated(), nil
	case "carpet-panels", "carpet":
		return reference.CarpetAndPanels(), nil
	case "optimal":
		return reference.Optimal(), nil
	}
	return stats.Plan{}, fmt.Errorf("unknown scenario %q: want untreated, carpet-panels or optimal", name)
}

func header(out io.Writer) {
	fmt.Fprintf(out, "%-8s", "band")
	for _, b := range octave.Bands() {
		fmt.Fprintf(out, "%7s", b)
	}
	fmt.Fprintf(out, "%10s\n", "RT_mid")
}

func row(out io.Writer, label string, v octave.Values, mid float64) {
	fmt.Fprintf(out, "%-8s", label)
	for _, b := range octave.Bands() {
		fmt.Fprintf(out, "%7.2f", v[b])
	}
	fmt.Fprintf(out, "%9.3f s\n", mid)
}
