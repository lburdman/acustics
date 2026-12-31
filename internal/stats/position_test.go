package stats_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

func rect(offset, sill, w, h float64) *geom.Rect {
	return &geom.Rect{OffsetM: offset, SillM: sill, WidthM: w, HeightM: h}
}

// The compatibility rule, asserted at the layer that owns it: a position is
// information for the modal regime and NOTHING to the statistical one. Sabine
// and Eyring see area times alpha, so moving a patch around a wall must leave
// every band of both untouched, to the last bit.
func TestPositioningAPatchMovesNoStatisticalFigure(t *testing.T) {
	loose := stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(1.2)},
	}}
	placements := []*geom.Rect{
		rect(0, 0, 1.0, 1.2),
		rect(1.5, 1.0, 1.0, 1.2),
		rect(2.0, 1.43, 1.0, 1.2),
	}

	base := compute(t, loose)
	for _, p := range placements {
		positioned := stats.Plan{Assignments: []stats.Assignment{
			{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(1.2), Position: p},
		}}
		got := compute(t, positioned)
		for _, b := range octave.Bands() {
			if got.Sabine[b] != base.Sabine[b] || got.Eyring[b] != base.Eyring[b] {
				t.Fatalf("band %s moved when the patch was placed at %+v: sabine %v vs %v, eyring %v vs %v",
					b, *p, got.Sabine[b], base.Sabine[b], got.Eyring[b], base.Eyring[b])
			}
			if got.AbsorptionArea[b] != base.AbsorptionArea[b] {
				t.Fatalf("band %s absorption area moved: %v vs %v", b, got.AbsorptionArea[b], base.AbsorptionArea[b])
			}
		}
		if got.SabineMid != base.SabineMid || got.EyringMid != base.EyringMid {
			t.Fatalf("RT_mid moved when the patch was placed")
		}
	}
}

// A caller who has drawn a rectangle has already stated its area. Making them
// state it twice is how the two drift apart, so an omitted areaM2 takes the
// rectangle's own — and NOT the whole surface, which is what an omitted areaM2
// means when there is no rectangle (ADR 0009).
func TestAnOmittedAreaTakesThePositionsOwnRectangle(t *testing.T) {
	res := compute(t, stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_50", Position: rect(0.2, 0.3, 1.5, 0.8)},
	}})

	var treated float64
	for _, b := range res.Breakdown {
		if b.Surface == geom.WallA && b.MaterialID == "foam_50" {
			treated += b.AreaM2
		}
	}
	if math.Abs(treated-1.2) > 1e-12 {
		t.Errorf("the positioned patch claimed %v m2, want the rectangle's 1.5 x 0.8 = 1.2", treated)
	}

	// The rest of the wall must still be there, or the "whole surface" reading
	// has leaked in.
	wallArea, _ := reference.Geometry().SurfaceArea(geom.WallA)
	var remainder float64
	for _, b := range res.Breakdown {
		if b.Surface == geom.WallA && b.MaterialID != "foam_50" {
			remainder += b.AreaM2
		}
	}
	if math.Abs(treated+remainder-wallArea) > 1e-9 {
		t.Errorf("wall A tiles to %v m2, want %v", treated+remainder, wallArea)
	}
	if remainder <= 0 {
		t.Error("a 1.2 m2 positioned patch consumed the whole wall")
	}
}

// An explicit area still wins. The statistical layer rounds patch areas and
// hands the last patch of a fully covered surface the exact remainder, so the
// two are allowed to disagree in their last digits and the explicit one is the
// one that tiles.
func TestAnExplicitAreaOverridesTheRectanglesOwn(t *testing.T) {
	res := compute(t, stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(0.5), Position: rect(0.2, 0.3, 1.5, 0.8)},
	}})
	var treated float64
	for _, b := range res.Breakdown {
		if b.Surface == geom.WallA && b.MaterialID == "foam_50" {
			treated += b.AreaM2
		}
	}
	if math.Abs(treated-0.5) > 1e-12 {
		t.Errorf("the patch claimed %v m2, want the stated 0.5", treated)
	}
}

// The breakdown is meant to be a complete description of what was resolved, so
// a patch that carried a rectangle has to carry it back out. The untreated
// remainder has none by definition: it is whatever the positioned patches left
// over, which is not a rectangle.
func TestTheBreakdownEchoesThePositionItResolved(t *testing.T) {
	r := rect(0.2, 0.3, 1.5, 0.8)
	res := compute(t, stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_50", Position: r},
	}})
	seen := false
	for _, b := range res.Breakdown {
		switch {
		case b.MaterialID == "foam_50":
			if b.Position == nil || *b.Position != *r {
				t.Errorf("the positioned patch came back with position %v, want %v", b.Position, *r)
			}
			seen = true
		case b.Position != nil:
			t.Errorf("surface %s remainder (%s) came back with a position", b.Surface, b.MaterialID)
		}
	}
	if !seen {
		t.Fatal("the positioned patch is missing from the breakdown")
	}
}

// A zero-area assignment is a no-op whether or not it says where it sits.
func TestAZeroAreaAssignmentStaysANoOpEvenWhenPositioned(t *testing.T) {
	base := compute(t, stats.Plan{})
	got := compute(t, stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(0), Position: rect(0, 0, 1, 1)},
	}})
	for _, b := range octave.Bands() {
		if got.Eyring[b] != base.Eyring[b] {
			t.Fatalf("band %s moved: %v vs %v", b, got.Eyring[b], base.Eyring[b])
		}
	}
	for _, b := range got.Breakdown {
		if b.MaterialID == "foam_50" {
			t.Fatal("a zero-area positioned assignment produced a patch")
		}
	}
}

func TestPositionsThatCannotBePlacedAreRefused(t *testing.T) {
	cases := []struct {
		name string
		a    stats.Assignment
	}{
		{"on a door, which is not a face of the room",
			stats.Assignment{Surface: geom.Door, MaterialID: "foam_50", Position: rect(0, 0, 0.5, 0.5)}},
		{"on a window",
			stats.Assignment{Surface: geom.Window, MaterialID: "foam_50", Position: rect(0, 0, 0.5, 0.5)}},
		{"running off the far edge of the wall",
			stats.Assignment{Surface: geom.WallA, MaterialID: "foam_50", Position: rect(2.8, 0, 0.5, 0.5)}},
		{"taller than the room",
			stats.Assignment{Surface: geom.WallA, MaterialID: "foam_50", Position: rect(0, 0, 0.5, 3.0)}},
		{"at a negative offset",
			stats.Assignment{Surface: geom.WallA, MaterialID: "foam_50", Position: rect(-0.1, 0, 0.5, 0.5)}},
		{"of no width",
			stats.Assignment{Surface: geom.WallA, MaterialID: "foam_50", Position: rect(0, 0, 0, 0.5)}},
		{"of NaN height",
			stats.Assignment{Surface: geom.WallA, MaterialID: "foam_50", Position: rect(0, 0, 0.5, math.NaN())}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := stats.Compute(reference.Geometry(),
				stats.Plan{Assignments: []stats.Assignment{tc.a}}, material.Catalog())
			if err == nil {
				t.Fatal("want a typed rejection")
			}
			var ae *stats.AssignmentError
			if !errors.As(err, &ae) {
				t.Fatalf("got %T (%v), want *stats.AssignmentError", err, err)
			}
		})
	}
}

// The modal layer weighs a positioned patch by alpha*areaM2/rectangle, so an
// area larger than the rectangle it claims to occupy is an effective alpha above
// the material's own, without bound. It is refused here.
func TestAnAreaLargerThanThePositionsRectangleIsRefused(t *testing.T) {
	cases := []struct {
		name string
		area float64
		r    *geom.Rect
	}{
		{"most of a wall on a 1 cm square", 6.5, rect(0, 0, 0.01, 0.01)},
		{"just past the tolerance", 1.2 + 6e-4, rect(0.2, 0.3, 1.5, 0.8)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := stats.Compute(reference.Geometry(), stats.Plan{Assignments: []stats.Assignment{
				{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(tc.area), Position: tc.r},
			}}, material.Catalog())
			var ae *stats.AssignmentError
			if !errors.As(err, &ae) {
				t.Fatalf("got %T (%v), want *stats.AssignmentError", err, err)
			}
			if ae.Index != 0 || ae.Surface != geom.WallA {
				t.Errorf("error names assignment %d on %s, want 0 on WALL_A", ae.Index, ae.Surface)
			}
		})
	}
}

// ADR 0021 lets the two differ in their last digits through rounding, so an
// area equal to the rectangle's, or a rounding step above it, is accepted.
func TestAnAreaWithinRoundingOfThePositionsRectangleIsAccepted(t *testing.T) {
	for _, area := range []float64{1.2, 1.2 + 5e-5, 1.2 + 4e-4} {
		if _, err := stats.Compute(reference.Geometry(), stats.Plan{Assignments: []stats.Assignment{
			{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(area), Position: rect(0.2, 0.3, 1.5, 0.8)},
		}}, material.Catalog()); err != nil {
			t.Errorf("areaM2 = %v on a 1.2 m2 rectangle refused: %v", area, err)
		}
	}
}

// A rectangle flush with the far edge is the common case a caller computes as
// span - width, so it lands a few ulps either side of the limit and must be
// accepted. The same nanometre of slack aperture offsets carry.
func TestAPositionFlushWithTheFarEdgeIsAccepted(t *testing.T) {
	const wallSpan = 3.0 // wall A spans Lx
	for _, r := range []*geom.Rect{
		rect(wallSpan-0.6, 0, 0.6, 1.0),
		rect(wallSpan-0.6+5e-10, 0, 0.6, 1.0),
		rect(0, 2.63-1.0, 0.6, 1.0),
	} {
		if _, err := stats.Compute(reference.Geometry(),
			stats.Plan{Assignments: []stats.Assignment{
				{Surface: geom.WallA, MaterialID: "foam_50", Position: r},
			}}, material.Catalog()); err != nil {
			t.Errorf("position %+v refused: %v", *r, err)
		}
	}
}
