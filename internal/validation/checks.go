package validation

import (
	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/material"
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

func checkB4(r *golden.Report) {}
func checkB5(r *golden.Report) {}
func checkB7(r *golden.Report) {}
