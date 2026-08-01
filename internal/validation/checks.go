package validation

import (
	"fmt"
	"math"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

// Each check function below is owned by the batch it is named for and reproduces
// that batch's golden checks from the PRD verbatim — same numbers, same
// tolerances. A batch whose checks are not yet written keeps an empty function,
// so its absence is visible in the source rather than implicit.

// checkB1 — PRD B1: reference-room geometry, tolerance ±0.5%.
func checkB1(r *golden.Report) {
	g := reference.Geometry()
	tol := golden.RelPct(0.5)

	r.Num("B1", "Volume V", 21.303, g.Volume(), tol, "m³")
	r.Num("B1", "Total surface S_total", 46.18, g.TotalArea(), tol, "m²")

	floor, _ := g.SurfaceArea(geom.Floor)
	ceiling, _ := g.SurfaceArea(geom.Ceiling)
	r.Num("B1", "Floor area", 8.10, floor, tol, "m²")
	r.Num("B1", "Ceiling area", 8.10, ceiling, tol, "m²")
	r.Num("B1", "Net wall area (apertures subtracted)", 26.56, g.NetWallArea(), tol, "m²")

	r.NumNote("B1", "Area conservation: S_total equals the bare enclosure",
		2*g.Room().FloorArea()+g.Room().GrossWallArea(), g.TotalArea(),
		golden.RelPct(0.001),
		"m²", "an aperture relocates area out of its wall, it never adds any")

	r.Int("B1", "Materials in the pinned catalog", 7, len(material.Catalog().All()))
	r.Bool("B1", "Catalog version is the pinned v1",
		true, material.Catalog().Version() == material.CatalogVersion)
}

// checkB2 — PRD B2: statistical RT60, Sabine and Eyring.
func checkB2(r *golden.Report) {
	tol := golden.RelPct(5)

	untreated, err := stats.Compute(reference.Geometry(), reference.Untreated(), material.Catalog())
	if err != nil {
		r.Bool("B2", "untreated scenario computes", true, false)
		return
	}
	r.Num("B2", "RT_mid untreated (Eyring)", 2.78, untreated.EyringMid, tol, "s")
	r.Num("B2", "RT60[125] untreated (Eyring)", 2.47, untreated.Eyring[octave.B125], tol, "s")

	optimal, err := stats.Compute(reference.Geometry(), reference.Optimal(), material.Catalog())
	if err != nil {
		r.Bool("B2", "optimal scenario computes", true, false)
		return
	}
	// Reported against the PRD's own expected value and its own tolerance.
	// It fails. The tolerance is not widened; see ADR 0010 for the arithmetic
	// and for why this is a defect in the PRD rather than in the code.
	r.NumNote("B2", "RT_mid optimal (Eyring)", 0.40, optimal.EyringMid, golden.RelPct(8), "s",
		"PRD spec defect — the stated treatment (4.33 m² of panel) cannot reach 0.40 s; "+
			"5.19 m² would be required. See ADR 0010.")

	// The invariant is proof-backed, so it is reported as a gating check.
	invariantHolds := true
	for _, plan := range []stats.Plan{
		reference.Untreated(), reference.CarpetAndPanels(), reference.Optimal(),
	} {
		res, err := stats.Compute(reference.Geometry(), plan, material.Catalog())
		if err != nil {
			invariantHolds = false
			break
		}
		for _, b := range octave.Bands() {
			if res.Eyring[b] > res.Sabine[b] {
				invariantHolds = false
			}
		}
	}
	r.Bool("B2", "Eyring ≤ Sabine in every band, every scenario", true, invariantHolds)

	r.Bool("B2", "Results carry the pinned catalog version",
		true, untreated.CatalogVersion == material.CatalogVersion)
}

// checkB3 — PRD B3: the reference comparison table must be monotonic in
// treatment. More absorption can only shorten the decay.
func checkB3(r *golden.Report) {
	table, err := compare.Compare(reference.Geometry(), []compare.Scenario{
		{Name: "no treatment", Plan: reference.Untreated()},
		{Name: "carpet + 6 panels", Plan: reference.CarpetAndPanels()},
		{Name: "optimal", Plan: reference.Optimal()},
	}, material.Catalog())
	if err != nil {
		r.Bool("B3", "comparison table computes", true, false)
		return
	}

	r.Int("B3", "Scenarios tabulated", 3, len(table.Rows))

	monotonic := true
	for i := 1; i < len(table.Rows); i++ {
		if table.Rows[i].EyringMid >= table.Rows[i-1].EyringMid ||
			table.Rows[i].SabineMid >= table.Rows[i-1].SabineMid {
			monotonic = false
		}
	}
	r.Bool("B3", "RT_mid decreases monotonically with treatment", true, monotonic)

	// Compare each row against the stored fixture rather than against itself,
	// so this reports a real regression rather than a tautology.
	var fixture golden.CompareFixture
	if err := golden.Unmarshal("compare_reference_table.json", &fixture); err != nil {
		r.Bool("B3", "comparison fixture loads", true, false)
		return
	}
	if len(fixture.Rows) != len(table.Rows) {
		r.Int("B3", "rows match the stored fixture", len(fixture.Rows), len(table.Rows))
		return
	}
	for i, want := range fixture.Rows {
		r.Num("B3", "RT_mid ("+want.Scenario+", Eyring)",
			want.EyringMid, table.Rows[i].EyringMid, golden.RelPct(fixture.TolerancePct), "s")
	}
}

// checkB4 — PRD B4: modal enumeration, classification, overlaps, Schröder.
func checkB4(r *golden.Report) {
	var want golden.ModalFixture
	if err := golden.Unmarshal("modal_reference_room.json", &want); err != nil {
		r.Bool("B4", "modal fixture loads", true, false)
		return
	}

	a, err := modal.Analyze(reference.Room(), modal.Options{FMaxHz: want.FMaxHz})
	if err != nil {
		r.Bool("B4", "modal analysis computes", true, false)
		return
	}

	r.Int("B4", "Total modes ≤ 300 Hz", want.TotalModes, a.Counts.Total)
	r.Int("B4", "Axial modes", want.AxialModes, a.Counts.Axial)
	r.Int("B4", "Tangential modes", want.TangentialModes, a.Counts.Tangential)
	r.Int("B4", "Oblique modes", want.ObliqueModes, a.Counts.Oblique)

	// First axials and the two modes the PRD names explicitly, at ±0.1 Hz.
	tol := golden.Abs(want.ToleranceHz)
	for i, w := range want.FirstModes {
		if i >= len(a.Modes) {
			break
		}
		label := fmt.Sprintf("Mode (%d,%d,%d) %s", w.NX, w.NY, w.NZ, w.Type)
		r.Num("B4", label, w.FreqHz, a.Modes[i].FreqHz, tol, "Hz")
	}

	// The batch's own gating check: PRD B4 states that if the Y/Z axial pair is
	// not flagged, the batch is not done.
	flagged := false
	var deltaPct float64
	for _, o := range a.Overlaps {
		if math.Abs(o.A.FreqHz-want.ExpectedOverlap.AFreqHz) < 0.01 &&
			math.Abs(o.B.FreqHz-want.ExpectedOverlap.BFreqHz) < 0.01 {
			flagged, deltaPct = true, o.DeltaPct
			break
		}
	}
	r.Bool("B4", "Y/Z axial pair flagged as an overlap (PRD B4 gating check)", true, flagged)
	if flagged {
		r.NumNote("B4", "Y/Z axial separation", want.ExpectedOverlap.DeltaPct, deltaPct,
			golden.RelPct(1), "%",
			"63.52 Hz and 65.21 Hz — the near-equal Ly and Lz of the reference room")
	}

	// Schröder, ±2%.
	v := reference.Room().Volume()
	for _, c := range want.Schroeder {
		r.Num("B4", fmt.Sprintf("Schröder frequency at RT_mid = %.2f s", c.RTMid),
			c.FreqHz, modal.SchroederHz(c.RTMid, v), golden.RelPct(2), "Hz")
	}

	// Proportion criteria. The reference room is near-cubic, so both must fail:
	// a pass here would mean the criteria are not discriminating.
	r.NumNote("B4", "Room ratio r₃ (normalised to the smallest dimension)",
		3.0/2.63, a.Proportion.Ratios[2], golden.RelPct(0.1), "",
		"the room is 1 : 1.027 : 1.141, i.e. nearly cubic")
	r.Bool("B4", "Bolt check rejects the near-cubic reference room", false, a.Proportion.BoltOK)
	r.Bool("B4", "Bonello check rejects the reference room's modal distribution",
		false, a.Proportion.BonelloOK)
}

// checkB5 — PRD B5: the standing-wave pressure field.
func checkB5(r *golden.Report) {
	room := reference.Room()

	// (1,0,0): exactly one node at x = Lx/2, constant in y.
	axial, err := modal.PressureField(room, modal.FieldRequest{
		NX: 1, PlaneZM: modal.Plane(0), GridW: 65, GridH: 33,
	})
	if err != nil {
		r.Bool("B5", "axial (1,0,0) field computes", true, false)
		return
	}

	nodes, crossingX := countSignChanges(axial.Values[0], room.Lx, axial.GridW)
	r.Int("B5", "Nodes along x for mode (1,0,0)", 1, nodes)
	r.NumNote("B5", "Node position for mode (1,0,0)", room.Lx/2, crossingX,
		golden.Abs(room.Lx/float64(axial.GridW-1)), "m",
		"tolerance is one grid step: the sign change is located between samples")

	constantInY := true
	for yi := 1; yi < axial.GridH; yi++ {
		for xi := 0; xi < axial.GridW; xi++ {
			if math.Abs(axial.Values[yi][xi]-axial.Values[0][xi]) > 1e-12 {
				constantInY = false
			}
		}
	}
	r.Bool("B5", "Mode (1,0,0) is constant in y", true, constantInY)

	// Rigid walls are pressure antinodes (Neumann), which is why the field uses
	// cos and not sin. |p| = 1 at the corners of the z=0 cut.
	r.NumNote("B5", "Wall pressure amplitude for mode (1,0,0)", 1.0,
		math.Abs(axial.Values[0][0]), golden.Abs(1e-12), "",
		"rigid walls are antinodes, not nodes — the signature of the Neumann condition")

	// (0,0,1): uniform maximum at z = 0, vanishing at z = Lz/2.
	atFloor, err1 := modal.PressureField(room, modal.FieldRequest{NZ: 1, PlaneZM: modal.Plane(0)})
	atMid, err2 := modal.PressureField(room, modal.FieldRequest{NZ: 1})
	if err1 != nil || err2 != nil {
		r.Bool("B5", "axial (0,0,1) fields compute", true, false)
		return
	}

	uniform := math.Abs(atFloor.MinValue-1) < 1e-12 && math.Abs(atFloor.MaxValue-1) < 1e-12
	r.Bool("B5", "Mode (0,0,1) is a uniform maximum at z = 0", true, uniform)
	r.NumNote("B5", "Mode (0,0,1) amplitude at z = Lz/2", 0.0,
		math.Max(math.Abs(atMid.MinValue), math.Abs(atMid.MaxValue)), golden.Abs(1e-12), "",
		"the default cut plane is a node of this mode — correct, and flagged as onNodalPlane")
	r.Bool("B5", "Nodal plane is flagged rather than rescaled away", true, atMid.OnNodalPlane)

	// The field must not be per-field normalised: at z = Lz/3 the z factor is
	// cos(pi/3) = 0.5 exactly.
	third, err := modal.PressureField(room, modal.FieldRequest{
		NZ: 1, PlaneZM: modal.Plane(room.Lz / 3), GridW: 8, GridH: 8,
	})
	if err == nil {
		r.NumNote("B5", "Mode (0,0,1) amplitude at z = Lz/3", 0.5, third.MaxValue,
			golden.Abs(1e-12), "",
			"exactly cos(π/3); any per-field rescaling would report 1.0 (ADR 0012)")
	}
}

// countSignChanges returns how many times a row crosses zero, and where the
// last crossing lies.
func countSignChanges(row []float64, extent float64, gridW int) (int, float64) {
	changes := 0
	var at float64
	for i := 1; i < len(row); i++ {
		prev, cur := row[i-1], row[i]
		crossed := cur == 0 || (prev != 0 && (prev > 0) != (cur > 0))
		if crossed {
			changes++
			at = float64(i) * extent / float64(gridW-1)
		}
	}
	return changes, at
}
func checkB7(r *golden.Report) {}
