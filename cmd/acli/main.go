// Command acli prints the reverberation time of a room, per octave band, by
// both Sabine and Eyring-Norris.
//
// With no flags it reports the PRD §8 reference room untreated, which is the
// project's demonstrable vertical slice: one command, correct numbers, no
// server and no configuration.
package main

import (
	"encoding/json"
	"errors"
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
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr))
}

// realMain executes the acli command and returns its exit code: 0 on success
// (and for -h), 1 when the report cannot be produced, 2 when the flags are
// invalid.
func realMain(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		lx       = fs.Float64("lx", 0, "room length in m (default: the reference room's 3.0)")
		ly       = fs.Float64("ly", 0, "room width in m (default: the reference room's 2.7)")
		lz       = fs.Float64("lz", 0, "room height in m (default: the reference room's 2.63)")
		scenario = fs.String("scenario", "untreated", "treatment: untreated | carpet-panels | optimal")
		all      = fs.Bool("all", false, "print every scenario as a comparison table")
		modes    = fs.Bool("modes", false, "append the modal census: mode counts, Schroeder frequency, overlaps and room proportions")
		fmax     = fs.Float64("fmax", 0, "modal enumeration ceiling in Hz with -modes (default: modal.DefaultFMaxHz)")
		asJSON   = fs.Bool("json", false, "write one JSON document to stdout instead of the text tables")
	)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	render := run
	if *asJSON {
		render = runJSON
	}
	// Reject bad input before the renderer writes anything, so a failed
	// invocation leaves stdout empty.
	if err := validateInputs(*lx, *ly, *lz, *scenario, *all); err != nil {
		fmt.Fprintf(stderr, "acli: %v\n", err)
		return 1
	}
	if err := render(stdout, *lx, *ly, *lz, *scenario, *all, modalOptions{Enabled: *modes, FMaxHz: *fmax}); err != nil {
		fmt.Fprintf(stderr, "acli: %v\n", err)
		return 1
	}
	return 0
}

// validateInputs checks the command-line values the renderers would otherwise
// only reject after printing part of the report, or, for a lone negative
// dimension, silently ignore.
func validateInputs(lx, ly, lz float64, scenario string, all bool) error {
	for _, d := range []struct {
		flag string
		v    float64
	}{{"-lx", lx}, {"-ly", ly}, {"-lz", lz}} {
		if d.v < 0 {
			return fmt.Errorf("%s must not be negative, got %g", d.flag, d.v)
		}
	}
	if !all {
		if _, err := planFor(scenario); err != nil {
			return err
		}
	}
	return nil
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

// report holds everything run and runJSON print, computed once so the text and
// JSON outputs cannot disagree.
type report struct {
	room     geom.Room
	geometry geom.Geometry
	custom   bool
	volume   float64
	surface  float64
	catalog  string
	speedMps float64
	// scenarios is the resolved scenario list, in print order.
	scenarios []scenarioPlan
	plans     []planResult
	// rtMid is the Eyring RT_mid of the first plan: the chosen one, or untreated under -all.
	rtMid float64
	// basis names the scenario rtMid came from, for the Schroeder frequency.
	basis string
	// modal is the modal census, nil unless -modes was given.
	modal *modal.Analysis
}

// planResult is one scenario and its RT60 result.
type planResult struct {
	name string
	res  stats.Result
}

// scenarioPlan is a named treatment plan to evaluate.
type scenarioPlan struct {
	name string
	plan stats.Plan
}

// newReport resolves the room and its geometry.
func newReport(lx, ly, lz float64) (*report, error) {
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
		return nil, err
	}
	return &report{
		room:     room,
		geometry: g,
		custom:   custom,
		volume:   g.Volume(),
		surface:  g.TotalArea(),
		catalog:  material.CatalogVersion,
		speedMps: room.SpeedOfSound(),
	}, nil
}

// selectScenarios resolves the scenarios to report.
func (r *report) selectScenarios(scenario string, all bool) error {
	plans := []scenarioPlan{{scenario, stats.Plan{}}}

	if all {
		plans = []scenarioPlan{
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
	if r.custom && (all || scenario != "untreated") {
		return fmt.Errorf("the treatment scenarios are defined against the reference room's surfaces; " +
			"use -scenario untreated with custom dimensions")
	}
	r.scenarios = plans
	return nil
}

// computePlan evaluates the i-th scenario and records its result.
func (r *report) computePlan(i int) (planResult, error) {
	p := r.scenarios[i]
	res, err := stats.Compute(r.geometry, p.plan, material.Catalog())
	if err != nil {
		return planResult{}, err
	}
	pr := planResult{name: p.name, res: res}
	r.plans = append(r.plans, pr)
	if i == 0 {
		r.rtMid = res.EyringMid
	}
	return pr, nil
}

// analyzeModal runs the modal census from the first scenario's RT_mid.
func (r *report) analyzeModal(mo modalOptions, all bool) error {
	r.basis = "the " + r.scenarios[0].name + " scenario"
	if all {
		r.basis = "the untreated scenario"
	}
	a, err := modal.Analyze(r.room, modal.Options{FMaxHz: mo.FMaxHz, RTMid: r.rtMid})
	if err != nil {
		return err
	}
	r.modal = &a
	return nil
}

// compute runs every stage; the JSON path writes nothing unless all succeed.
func compute(lx, ly, lz float64, scenario string, all bool, mo modalOptions) (*report, error) {
	rep, err := newReport(lx, ly, lz)
	if err != nil {
		return nil, err
	}
	if err := rep.selectScenarios(scenario, all); err != nil {
		return nil, err
	}
	for i := range rep.scenarios {
		if _, err := rep.computePlan(i); err != nil {
			return nil, err
		}
	}
	if mo.Enabled {
		if err := rep.analyzeModal(mo, all); err != nil {
			return nil, err
		}
	}
	return rep, nil
}

// run writes the text report, emitting each section as soon as its stage
// succeeds so a later failure leaves the same partial output as before.
func run(out io.Writer, lx, ly, lz float64, scenario string, all bool, mo modalOptions) error {
	rep, err := newReport(lx, ly, lz)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Room %.2f x %.2f x %.2f m   V = %.3f m3   S = %.3f m2\n",
		rep.room.Lx, rep.room.Ly, rep.room.Lz, rep.volume, rep.surface)
	if rep.custom {
		fmt.Fprintln(out, "(custom room: no door or window, every surface on its default material)")
	}
	fmt.Fprintf(out, "Catalog %s   c = %.1f m/s\n\n", rep.catalog, rep.speedMps)

	if err := rep.selectScenarios(scenario, all); err != nil {
		return err
	}

	header(out)
	for i := range rep.scenarios {
		p, err := rep.computePlan(i)
		if err != nil {
			return err
		}
		if len(rep.scenarios) > 1 {
			fmt.Fprintf(out, "\n%s\n", p.name)
		}
		row(out, "Sabine", p.res.Sabine, p.res.SabineMid)
		row(out, "Eyring", p.res.Eyring, p.res.EyringMid)
	}

	if len(rep.plans) == 1 {
		res := rep.plans[0].res
		fmt.Fprintf(out, "\nRT_mid (mean of 500 Hz, 1 kHz, 2 kHz): Sabine %.3f s, Eyring %.3f s\n",
			res.SabineMid, res.EyringMid)
	}

	if mo.Enabled {
		if err := rep.analyzeModal(mo, all); err != nil {
			return err
		}
		modalSection(out, *rep.modal, rep.rtMid, rep.basis)
	}
	return nil
}

// jsonReport is the document -json prints. Field names follow internal/api/dto.go.
type jsonReport struct {
	Room            geom.Room      `json:"room"`
	VolumeM3        float64        `json:"volumeM3"`
	TotalAreaM2     float64        `json:"totalAreaM2"`
	CatalogVersion  string         `json:"catalogVersion"`
	SpeedOfSoundMps float64        `json:"speedOfSoundMps"`
	BandsHz         []float64      `json:"bandsHz"`
	Scenarios       []jsonScenario `json:"scenarios"`
	Modal           *jsonModal     `json:"modal,omitempty"`
}

// jsonScenario is one scenario's RT60 per octave band (ordered as bandsHz) and RT_mid.
type jsonScenario struct {
	Name  string   `json:"name"`
	RT60  jsonRT60 `json:"rt60"`
	RTMid jsonMid  `json:"rtMid"`
}

type jsonRT60 struct {
	Sabine octave.Values `json:"sabine"`
	Eyring octave.Values `json:"eyring"`
}

type jsonMid struct {
	Sabine float64 `json:"sabine"`
	Eyring float64 `json:"eyring"`
}

// jsonModal is the modal census: the fields of the text section, with the full
// overlap list rather than the first maxOverlapLines.
type jsonModal struct {
	FMaxHz              float64          `json:"fMaxHz"`
	SpeedOfSoundMps     float64          `json:"speedOfSoundMps"`
	ModeCounts          modal.Counts     `json:"modeCounts"`
	SchroederHz         float64          `json:"schroederHz"`
	RTMidEyring         float64          `json:"rtMidEyring"`
	RTMidBasis          string           `json:"rtMidBasis"`
	LowestAxialModes    []modal.Mode     `json:"lowestAxialModes"`
	OverlapThresholdPct float64          `json:"overlapThresholdPct"`
	Overlaps            []modal.Overlap  `json:"overlaps"`
	Proportion          modal.Proportion `json:"proportion"`
}

// runJSON writes the same report run prints as a single JSON document.
func runJSON(out io.Writer, lx, ly, lz float64, scenario string, all bool, mo modalOptions) error {
	rep, err := compute(lx, ly, lz, scenario, all, mo)
	if err != nil {
		return err
	}

	doc := jsonReport{
		Room:            rep.room,
		VolumeM3:        rep.volume,
		TotalAreaM2:     rep.surface,
		CatalogVersion:  rep.catalog,
		SpeedOfSoundMps: rep.speedMps,
		Scenarios:       make([]jsonScenario, 0, len(rep.plans)),
	}
	for _, b := range octave.Bands() {
		doc.BandsHz = append(doc.BandsHz, b.Hz())
	}
	for _, p := range rep.plans {
		doc.Scenarios = append(doc.Scenarios, jsonScenario{
			Name:  p.name,
			RT60:  jsonRT60{Sabine: p.res.Sabine, Eyring: p.res.Eyring},
			RTMid: jsonMid{Sabine: p.res.SabineMid, Eyring: p.res.EyringMid},
		})
	}
	if a := rep.modal; a != nil {
		m := &jsonModal{
			FMaxHz:              a.FMaxHz,
			SpeedOfSoundMps:     a.SpeedOfSoundMps,
			ModeCounts:          a.Counts,
			SchroederHz:         a.SchroederHz,
			RTMidEyring:         rep.rtMid,
			RTMidBasis:          rep.basis,
			LowestAxialModes:    lowestAxial(a.Modes, 3),
			OverlapThresholdPct: a.OverlapThresholdPct,
			Overlaps:            a.Overlaps,
			Proportion:          a.Proportion,
		}
		if m.Overlaps == nil {
			m.Overlaps = []modal.Overlap{}
		}
		doc.Modal = m
	}

	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

// lowestAxial returns up to n axial modes of modes, which are sorted by frequency.
func lowestAxial(modes []modal.Mode, n int) []modal.Mode {
	axial := []modal.Mode{}
	for _, m := range modes {
		if m.Type == modal.Axial {
			axial = append(axial, m)
			if len(axial) == n {
				break
			}
		}
	}
	return axial
}

// modalSection prints the modal census a. rtMid is the Eyring RT_mid the
// Schroeder frequency is derived from and basis names the scenario it came from.
func modalSection(out io.Writer, a modal.Analysis, rtMid float64, basis string) {
	fmt.Fprintf(out, "\nModal analysis   f_max = %g Hz   c = %.1f m/s\n", a.FMaxHz, a.SpeedOfSoundMps)
	fmt.Fprintf(out, "Modes: %d axial, %d tangential, %d oblique, %d total\n",
		a.Counts.Axial, a.Counts.Tangential, a.Counts.Oblique, a.Counts.Total)
	fmt.Fprintf(out, "Schroeder frequency: %.1f Hz (from Eyring RT_mid = %.3f s, %s)\n",
		a.SchroederHz, rtMid, basis)

	var axial []string
	for _, m := range lowestAxial(a.Modes, 3) {
		axial = append(axial, fmt.Sprintf("%.2f Hz (%d,%d,%d)", m.FreqHz, m.NX, m.NY, m.NZ))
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
