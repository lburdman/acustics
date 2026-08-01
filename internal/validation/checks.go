package validation

import (
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/reference"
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

func checkB2(r *golden.Report) {}
func checkB3(r *golden.Report) {}
func checkB4(r *golden.Report) {}
func checkB5(r *golden.Report) {}
func checkB7(r *golden.Report) {}
