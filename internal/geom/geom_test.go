package geom_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/reference"
)

// The PRD §8 end-to-end fixture: 3.0 x 2.7 x 2.63 m with a wooden door on wall
// A and a single-glazed window on wall B. It lives in internal/reference so the
// test suite and cmd/validate assert against the same room.
func referenceRoom() geom.Room            { return reference.Room() }
func referenceApertures() []geom.Aperture { return reference.Apertures() }

func referenceGeometry(t *testing.T) geom.Geometry {
	t.Helper()
	g, err := geom.New(referenceRoom(), referenceApertures())
	if err != nil {
		t.Fatalf("building reference geometry: %v", err)
	}
	return g
}

// --- Room primitives -------------------------------------------------------

func TestRoomVolume(t *testing.T) {
	if got, want := referenceRoom().Volume(), 21.303; math.Abs(got-want) > 1e-9 {
		t.Fatalf("Volume() = %v, want %v", got, want)
	}
}

func TestRoomFloorAndCeilingAreEqual(t *testing.T) {
	r := referenceRoom()
	if got, want := r.FloorArea(), 8.1; math.Abs(got-want) > 1e-9 {
		t.Errorf("FloorArea() = %v, want %v", got, want)
	}
	if r.FloorArea() != r.CeilingArea() {
		t.Errorf("floor %v and ceiling %v must be equal in a shoebox", r.FloorArea(), r.CeilingArea())
	}
}

func TestRoomPerimeter(t *testing.T) {
	if got, want := referenceRoom().Perimeter(), 11.4; math.Abs(got-want) > 1e-9 {
		t.Fatalf("Perimeter() = %v, want %v", got, want)
	}
}

func TestRoomGrossWallArea(t *testing.T) {
	// 2*(3.0*2.63) + 2*(2.7*2.63) = 15.78 + 14.202
	if got, want := referenceRoom().GrossWallArea(), 29.982; math.Abs(got-want) > 1e-9 {
		t.Fatalf("GrossWallArea() = %v, want %v", got, want)
	}
}

func TestWallGrossAreasPairUpByAxis(t *testing.T) {
	r := referenceRoom()
	cases := []struct {
		wall geom.SurfaceID
		want float64
	}{
		{geom.WallA, 3.0 * 2.63},
		{geom.WallC, 3.0 * 2.63},
		{geom.WallB, 2.7 * 2.63},
		{geom.WallD, 2.7 * 2.63},
	}
	for _, c := range cases {
		got, err := r.WallGrossArea(c.wall)
		if err != nil {
			t.Fatalf("WallGrossArea(%s): %v", c.wall, err)
		}
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("WallGrossArea(%s) = %v, want %v", c.wall, got, c.want)
		}
	}
}

func TestWallGrossAreaRejectsNonWallSurface(t *testing.T) {
	if _, err := referenceRoom().WallGrossArea(geom.Floor); err == nil {
		t.Fatal("WallGrossArea(FLOOR) = nil error, want a typed error")
	}
}

// --- Speed of sound --------------------------------------------------------

func TestSpeedOfSoundDefaultsTo343(t *testing.T) {
	// The default is the PRD's flat 343.0, not the 20 C value of the formula
	// (343.21). The modal goldens are stated at c = 343 exactly.
	if got, want := referenceRoom().SpeedOfSound(), 343.0; got != want {
		t.Fatalf("SpeedOfSound() = %v, want exactly %v", got, want)
	}
}

func TestSpeedOfSoundFollowsTemperatureWhenGiven(t *testing.T) {
	r := referenceRoom()
	r.TemperatureC = geom.Temp(20)
	want := 331.3 * math.Sqrt(1+20/273.15)
	if got := r.SpeedOfSound(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("SpeedOfSound(20C) = %v, want %v", got, want)
	}
	if math.Abs(r.SpeedOfSound()-343.0) < 1e-6 {
		t.Error("the 20 C formula value should be distinguishable from the flat 343 default")
	}
}

func TestSpeedOfSoundAtZeroCelsius(t *testing.T) {
	r := referenceRoom()
	r.TemperatureC = geom.Temp(0)
	if got, want := r.SpeedOfSound(), 331.3; math.Abs(got-want) > 1e-9 {
		t.Fatalf("SpeedOfSound(0C) = %v, want %v", got, want)
	}
}

// --- Validation ------------------------------------------------------------

func TestRoomRejectsNonPositiveDimensions(t *testing.T) {
	for _, bad := range []geom.Room{
		{Lx: 0, Ly: 2.7, Lz: 2.63},
		{Lx: 3, Ly: -1, Lz: 2.63},
		{Lx: 3, Ly: 2.7, Lz: 0},
	} {
		err := bad.Validate()
		if err == nil {
			t.Errorf("Validate(%+v) = nil, want a dimension error", bad)
			continue
		}
		var de *geom.DimensionError
		if !errors.As(err, &de) {
			t.Errorf("Validate(%+v) returned %T, want *geom.DimensionError", bad, err)
		}
	}
}

func TestRoomRejectsNonFiniteDimensions(t *testing.T) {
	bad := geom.Room{Lx: math.NaN(), Ly: 2.7, Lz: 2.63}
	if err := bad.Validate(); err == nil {
		t.Fatal("a NaN dimension must be rejected")
	}
}

func TestApertureExceedingItsWallIsRejected(t *testing.T) {
	// Wall B is 2.7 x 2.63 = 7.101 m2; ask for 8 m2 of window.
	_, err := geom.New(referenceRoom(), []geom.Aperture{
		{Kind: geom.WindowKind, WidthM: 4.0, HeightM: 2.0, OnWall: geom.WallB},
	})
	if err == nil {
		t.Fatal("an aperture larger than its wall must be rejected")
	}
	var oe *geom.ApertureOverflowError
	if !errors.As(err, &oe) {
		t.Fatalf("got %T, want *geom.ApertureOverflowError", err)
	}
	if oe.Wall != geom.WallB {
		t.Errorf("error names wall %s, want %s", oe.Wall, geom.WallB)
	}
}

func TestApertureOverflowIsCheckedPerWallNotGlobally(t *testing.T) {
	// Each aperture fits its own wall, but their sum exceeds wall B alone.
	// Placing both on B must fail; splitting them across B and D must not.
	half := geom.Aperture{Kind: geom.WindowKind, WidthM: 2.0, HeightM: 1.9, OnWall: geom.WallB} // 3.8 m2
	if _, err := geom.New(referenceRoom(), []geom.Aperture{half, half}); err == nil {
		t.Error("two 3.8 m2 apertures on the same 7.101 m2 wall must overflow")
	}
	other := half
	other.OnWall = geom.WallD
	if _, err := geom.New(referenceRoom(), []geom.Aperture{half, other}); err != nil {
		t.Errorf("the same apertures split across two walls must be accepted, got %v", err)
	}
}

// Area is not fit. A 5.0 x 0.5 m window is 2.5 m2 and passes the wall's 7.101 m2
// area check outright, yet it is nearly twice as wide as the 2.7 m wall it was
// placed on, so each dimension has to be checked as well.
func TestApertureMustFitTheWallsDimensions(t *testing.T) {
	cases := []struct {
		name      string
		aperture  geom.Aperture
		dimension string // "" means the aperture is expected to be accepted
		limit     float64
	}{
		{
			name:      "too wide for wall B, but well inside its area",
			aperture:  geom.Aperture{Kind: geom.WindowKind, WidthM: 5.0, HeightM: 0.5, OnWall: geom.WallB},
			dimension: "widthM",
			limit:     2.7,
		},
		{
			name:      "too wide for wall A, but well inside its area",
			aperture:  geom.Aperture{Kind: geom.WindowKind, WidthM: 4.0, HeightM: 0.5, OnWall: geom.WallA},
			dimension: "widthM",
			limit:     3.0,
		},
		{
			name:      "taller than the room, but well inside the wall's area",
			aperture:  geom.Aperture{Kind: geom.DoorKind, WidthM: 0.8, HeightM: 3.0, OnWall: geom.WallA},
			dimension: "heightM",
			limit:     2.63,
		},
		{
			name:     "fills wall B exactly",
			aperture: geom.Aperture{Kind: geom.WindowKind, WidthM: 2.7, HeightM: 2.63, OnWall: geom.WallB},
		},
		{
			name:     "the reference room's window",
			aperture: geom.Aperture{Kind: geom.WindowKind, WidthM: 1.82, HeightM: 1.2, OnWall: geom.WallB},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := geom.New(referenceRoom(), []geom.Aperture{c.aperture})
			if c.dimension == "" {
				if err != nil {
					t.Fatalf("aperture %+v must be accepted, got %v", c.aperture, err)
				}
				return
			}
			var fe *geom.ApertureFitError
			if !errors.As(err, &fe) {
				t.Fatalf("got %T (%v), want *geom.ApertureFitError", err, err)
			}
			if fe.Dimension != c.dimension {
				t.Errorf("error names dimension %q, want %q", fe.Dimension, c.dimension)
			}
			if math.Abs(fe.LimitM-c.limit) > 1e-9 {
				t.Errorf("error reports a limit of %v m, want %v m", fe.LimitM, c.limit)
			}
			if fe.Wall != c.aperture.OnWall {
				t.Errorf("error names wall %s, want %s", fe.Wall, c.aperture.OnWall)
			}
		})
	}
}

// The B1 goldens all rest on this fixture, so the new dimension check must not
// touch it: the door is 0.62 x 2.0 on a 3.0 m wall and the window 1.82 x 1.2 on
// a 2.7 m one, both inside the room's 2.63 m height.
func TestTheReferenceRoomsAperturesStillFit(t *testing.T) {
	if _, err := geom.New(referenceRoom(), referenceApertures()); err != nil {
		t.Fatalf("the PRD reference room is no longer constructible: %v", err)
	}
}

// --- Aperture position -----------------------------------------------------

// The default placement rule, asserted on the PRD reference room so the numbers
// are checkable by hand: the door is centred on wall A's 3.0 m and rests on the
// floor, the window is centred on wall B's 2.7 m and centred in the 2.63 m
// height.
func TestOmittedPositionsTakeTheDocumentedDefaults(t *testing.T) {
	g := referenceGeometry(t)
	got := g.Placements()
	if len(got) != 2 {
		t.Fatalf("got %d placements, want 2", len(got))
	}

	want := []geom.Placement{
		{
			Kind: geom.DoorKind, OnWall: geom.WallA, WidthM: 0.62, HeightM: 2.0,
			OffsetM: (3.0 - 0.62) / 2, // centred
			SillM:   0,                // a door rests on the floor
		},
		{
			Kind: geom.WindowKind, OnWall: geom.WallB, WidthM: 1.82, HeightM: 1.2,
			OffsetM: (2.7 - 1.82) / 2, // centred
			SillM:   (2.63 - 1.2) / 2, // a window is centred in the height
		},
	}
	for i := range want {
		// The defaults are a subtraction, so the last ulp of the centred offset
		// depends on how the expectation above was written. A nanometre of slack
		// keeps this a test of the rule rather than of float64.
		if got[i].Kind != want[i].Kind || got[i].OnWall != want[i].OnWall ||
			got[i].WidthM != want[i].WidthM || got[i].HeightM != want[i].HeightM ||
			math.Abs(got[i].OffsetM-want[i].OffsetM) > 1e-9 ||
			math.Abs(got[i].SillM-want[i].SillM) > 1e-9 {
			t.Errorf("placement %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestExplicitPositionsAreKeptVerbatim(t *testing.T) {
	g, err := geom.New(referenceRoom(), []geom.Aperture{{
		Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2.0, OnWall: geom.WallA,
		OffsetM: geom.Offset(0.1), SillM: geom.Offset(0.25),
	}})
	if err != nil {
		t.Fatalf("a positioned door inside its wall: %v", err)
	}
	want := geom.Placement{
		Kind: geom.DoorKind, OnWall: geom.WallA, WidthM: 0.62, HeightM: 2.0,
		OffsetM: 0.1, SillM: 0.25,
	}
	if got := g.Placements()[0]; got != want {
		t.Fatalf("placement = %+v, want %+v", got, want)
	}
}

// Zero is a position, not an absence: a door flush with the wall's origin edge
// and on the floor must survive as 0 rather than be re-centred by the default.
func TestAZeroPositionIsNotTreatedAsUnset(t *testing.T) {
	g, err := geom.New(referenceRoom(), []geom.Aperture{{
		Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB,
		OffsetM: geom.Offset(0), SillM: geom.Offset(0),
	}})
	if err != nil {
		t.Fatalf("a window in the corner: %v", err)
	}
	p := g.Placements()[0]
	if p.OffsetM != 0 || p.SillM != 0 {
		t.Fatalf("placement = %+v, want offsetM and sillM both exactly 0", p)
	}
}

// Width and height alone decide whether an aperture fits; position decides
// whether it fits *where it was put*. An opening that clears every size check
// can still hang off an edge.
func TestAperturePositionedOffItsWallIsRejected(t *testing.T) {
	cases := []struct {
		name      string
		aperture  geom.Aperture
		dimension string // "" means the aperture is expected to be accepted
		limit     float64
	}{
		{
			name: "pushed past wall B's far edge",
			aperture: geom.Aperture{
				Kind: geom.WindowKind, WidthM: 1.82, HeightM: 1.2, OnWall: geom.WallB,
				OffsetM: geom.Offset(1.5),
			},
			dimension: "offsetM",
			limit:     2.7 - 1.82,
		},
		{
			name: "flush with wall B's far edge, which is not past it",
			aperture: geom.Aperture{
				Kind: geom.WindowKind, WidthM: 1.82, HeightM: 1.2, OnWall: geom.WallB,
				OffsetM: geom.Offset(2.7 - 1.82),
			},
		},
		{
			name: "a door raised until its head is through the ceiling",
			aperture: geom.Aperture{
				Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2.0, OnWall: geom.WallA,
				SillM: geom.Offset(0.8),
			},
			dimension: "sillM",
			limit:     2.63 - 2.0,
		},
		{
			name: "a door raised exactly to the ceiling",
			aperture: geom.Aperture{
				Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2.0, OnWall: geom.WallA,
				SillM: geom.Offset(2.63 - 2.0),
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := geom.New(referenceRoom(), []geom.Aperture{c.aperture})
			if c.dimension == "" {
				if err != nil {
					t.Fatalf("aperture %+v must be accepted, got %v", c.aperture, err)
				}
				return
			}
			var fe *geom.ApertureFitError
			if !errors.As(err, &fe) {
				t.Fatalf("got %T (%v), want *geom.ApertureFitError", err, err)
			}
			if fe.Dimension != c.dimension {
				t.Errorf("error names dimension %q, want %q", fe.Dimension, c.dimension)
			}
			// The limit reported is the largest position that still fits, not the
			// wall's own extent: that is the number the caller has to come under.
			if math.Abs(fe.LimitM-c.limit) > 1e-9 {
				t.Errorf("error reports a limit of %v m, want %v m", fe.LimitM, c.limit)
			}
		})
	}
}

func TestApertureRejectsNegativeOrNonFinitePosition(t *testing.T) {
	for _, bad := range []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2, OnWall: geom.WallA, OffsetM: geom.Offset(-0.1)},
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2, OnWall: geom.WallA, SillM: geom.Offset(-0.1)},
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2, OnWall: geom.WallA, OffsetM: geom.Offset(math.NaN())},
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2, OnWall: geom.WallA, SillM: geom.Offset(math.Inf(1))},
	} {
		_, err := geom.New(referenceRoom(), []geom.Aperture{bad})
		if err == nil {
			t.Errorf("aperture %+v must be rejected", bad)
			continue
		}
		var ae *geom.ApertureError
		if !errors.As(err, &ae) {
			t.Errorf("got %T (%v), want *geom.ApertureError", err, err)
		}
	}
}

// Overlapping openings would subtract their shared region from the wall twice
// and add it to the opening surface twice, so the wall/opening split — and
// therefore RT60 — comes out wrong while the total area still balances.
func TestOverlappingAperturesOnOneWallAreRejected(t *testing.T) {
	cases := []struct {
		name     string
		a, b     geom.Aperture
		overlaps bool
	}{
		{
			name:     "two windows sharing the middle of wall B",
			a:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB, OffsetM: geom.Offset(0.5), SillM: geom.Offset(0.5)},
			b:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB, OffsetM: geom.Offset(1.0), SillM: geom.Offset(0.9)},
			overlaps: true,
		},
		{
			name:     "side by side, touching along one jamb",
			a:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB, OffsetM: geom.Offset(0.2), SillM: geom.Offset(0.5)},
			b:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB, OffsetM: geom.Offset(1.2), SillM: geom.Offset(0.5)},
			overlaps: false,
		},
		{
			name:     "stacked, one directly above the other",
			a:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 0.8, OnWall: geom.WallB, OffsetM: geom.Offset(0.2), SillM: geom.Offset(0.2)},
			b:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 0.8, OnWall: geom.WallB, OffsetM: geom.Offset(0.2), SillM: geom.Offset(1.0)},
			overlaps: false,
		},
		{
			name:     "the same rectangle on two different walls",
			a:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB, OffsetM: geom.Offset(0.5), SillM: geom.Offset(0.5)},
			b:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallD, OffsetM: geom.Offset(0.5), SillM: geom.Offset(0.5)},
			overlaps: false,
		},
		{
			// Both default to centred, so they land on top of each other. The
			// defaults are a placement rule, not a licence to double-count.
			name:     "two default-placed windows on one wall",
			a:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB},
			b:        geom.Aperture{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB},
			overlaps: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := geom.New(referenceRoom(), []geom.Aperture{c.a, c.b})
			if !c.overlaps {
				if err != nil {
					t.Fatalf("these apertures do not intersect and must be accepted, got %v", err)
				}
				return
			}
			var oe *geom.ApertureOverlapError
			if !errors.As(err, &oe) {
				t.Fatalf("got %T (%v), want *geom.ApertureOverlapError", err, err)
			}
			if oe.IndexA != 0 || oe.IndexB != 1 {
				t.Errorf("error names apertures %d and %d, want 0 and 1", oe.IndexA, oe.IndexB)
			}
			if oe.Wall != c.a.OnWall {
				t.Errorf("error names wall %s, want %s", oe.Wall, c.a.OnWall)
			}
		})
	}
}

// Edges are floating-point sums, so two openings that share one on paper need
// not share it in float64: 0.1 + 0.2 is 0.30000000000000004, a few ulps past a
// neighbour that starts at 0.3. That is still touching. A millimetre is not.
func TestTouchingAperturesAreToleratedButRealOverlapsAreNot(t *testing.T) {
	window := func(offsetM, sillM, widthM, heightM float64) geom.Aperture {
		return geom.Aperture{
			Kind: geom.WindowKind, WidthM: widthM, HeightM: heightM, OnWall: geom.WallB,
			OffsetM: geom.Offset(offsetM), SillM: geom.Offset(sillM),
		}
	}
	cases := []struct {
		name     string
		a, b     geom.Aperture
		overlaps bool
	}{
		{
			name: "touching side by side at 0.1+0.2 and 0.3",
			a:    window(0.1, 0.5, 0.2, 1.0),
			b:    window(0.3, 0.5, 0.2, 1.0),
		},
		{
			name: "touching one above the other at 0.1+0.2 and 0.3",
			a:    window(0.5, 0.1, 1.0, 0.2),
			b:    window(0.5, 0.3, 1.0, 0.2),
		},
		{
			name:     "1 mm into each other horizontally",
			a:        window(0.1, 0.5, 0.2, 1.0),
			b:        window(0.299, 0.5, 0.2, 1.0),
			overlaps: true,
		},
		{
			name:     "1 mm into each other vertically",
			a:        window(0.5, 0.1, 1.0, 0.2),
			b:        window(0.5, 0.299, 1.0, 0.2),
			overlaps: true,
		},
		{
			name:     "identical rectangles",
			a:        window(0.1, 0.1, 0.2, 0.2),
			b:        window(0.1, 0.1, 0.2, 0.2),
			overlaps: true,
		},
	}
	for _, c := range cases {
		// Overlapping is symmetric, so the order the openings arrive in must not
		// change the answer.
		for _, order := range []struct {
			name      string
			apertures []geom.Aperture
		}{
			{"as listed", []geom.Aperture{c.a, c.b}},
			{"reversed", []geom.Aperture{c.b, c.a}},
		} {
			t.Run(c.name+", "+order.name, func(t *testing.T) {
				_, err := geom.New(referenceRoom(), order.apertures)
				if !c.overlaps {
					if err != nil {
						t.Fatalf("these apertures only touch and must be accepted, got %v", err)
					}
					return
				}
				var oe *geom.ApertureOverlapError
				if !errors.As(err, &oe) {
					t.Fatalf("got %T (%v), want *geom.ApertureOverlapError", err, err)
				}
			})
		}
	}
}

// Position is presentation geometry. Everything the acoustic core reads off an
// aperture has to be blind to it.
func TestPositionChangesNoArea(t *testing.T) {
	bare := referenceApertures()
	positioned := referenceApertures()
	positioned[0].OffsetM = geom.Offset(0)
	positioned[0].SillM = geom.Offset(0.6)
	positioned[1].OffsetM = geom.Offset(0.85)
	positioned[1].SillM = geom.Offset(1.4)

	for i := range bare {
		if bare[i].Area() != positioned[i].Area() {
			t.Fatalf("aperture %d: Area() moved from %v to %v when it was positioned",
				i, bare[i].Area(), positioned[i].Area())
		}
	}

	before, err := geom.New(referenceRoom(), bare)
	if err != nil {
		t.Fatal(err)
	}
	after, err := geom.New(referenceRoom(), positioned)
	if err != nil {
		t.Fatal(err)
	}
	if before.TotalArea() != after.TotalArea() {
		t.Errorf("TotalArea() moved from %v to %v", before.TotalArea(), after.TotalArea())
	}
	for i, s := range before.Surfaces() {
		if got := after.Surfaces()[i]; got != s {
			t.Errorf("surface %s moved from %+v to %+v", s.ID, s, got)
		}
	}
}

func TestPlacementsSliceIsNotAliasedToInternalState(t *testing.T) {
	g := referenceGeometry(t)
	p := g.Placements()
	p[0].OffsetM = -999
	if again := g.Placements(); again[0].OffsetM == -999 {
		t.Fatal("Placements() hands out the internal slice; a caller can corrupt the geometry")
	}
}

func TestApertureRejectsNonPositiveSize(t *testing.T) {
	for _, bad := range []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0, HeightM: 2, OnWall: geom.WallA},
		{Kind: geom.DoorKind, WidthM: 1, HeightM: -2, OnWall: geom.WallA},
	} {
		if _, err := geom.New(referenceRoom(), []geom.Aperture{bad}); err == nil {
			t.Errorf("aperture %+v must be rejected", bad)
		}
	}
}

func TestApertureRejectsUnknownWall(t *testing.T) {
	_, err := geom.New(referenceRoom(), []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2, OnWall: geom.SurfaceID("WALL_Z")},
	})
	if err == nil {
		t.Fatal("an aperture on an unknown wall must be rejected")
	}
}

func TestApertureRejectsUnknownKind(t *testing.T) {
	// Kind decides which default absorption the opening gets (ADR 0008), so an
	// unset kind cannot be silently defaulted.
	_, err := geom.New(referenceRoom(), []geom.Aperture{
		{WidthM: 0.62, HeightM: 2, OnWall: geom.WallA},
	})
	if err == nil {
		t.Fatal("an aperture with no kind must be rejected, not defaulted")
	}
}

// --- Surfaces --------------------------------------------------------------

func TestSurfacesSubtractAperturesFromTheirOwnWall(t *testing.T) {
	g := referenceGeometry(t)
	want := map[geom.SurfaceID]float64{
		geom.Floor:   8.1,
		geom.Ceiling: 8.1,
		geom.WallA:   3.0*2.63 - 0.62*2.0, // door removed
		geom.WallB:   2.7*2.63 - 1.82*1.2, // window removed
		geom.WallC:   3.0 * 2.63,          // untouched
		geom.WallD:   2.7 * 2.63,          // untouched
		geom.Door:    0.62 * 2.0,
		geom.Window:  1.82 * 1.2,
	}
	for id, w := range want {
		got, ok := g.SurfaceArea(id)
		if !ok {
			t.Errorf("surface %s missing from geometry", id)
			continue
		}
		if math.Abs(got-w) > 1e-9 {
			t.Errorf("area(%s) = %v, want %v", id, got, w)
		}
	}
}

func TestSurfacesAreReturnedInStableOrder(t *testing.T) {
	g := referenceGeometry(t)
	first := g.Surfaces()
	second := g.Surfaces()
	if len(first) != len(second) {
		t.Fatalf("unstable length: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("Surfaces() is not deterministic at index %d: %+v vs %+v", i, first[i], second[i])
		}
	}
}

func TestSurfacesSliceIsNotAliasedToInternalState(t *testing.T) {
	g := referenceGeometry(t)
	s := g.Surfaces()
	s[0].AreaM2 = -999
	if again := g.Surfaces(); again[0].AreaM2 == -999 {
		t.Fatal("Surfaces() hands out the internal slice; a caller can corrupt the geometry")
	}
}

func TestGeometryOmitsApertureSurfacesThatDoNotExist(t *testing.T) {
	g, err := geom.New(referenceRoom(), nil)
	if err != nil {
		t.Fatalf("geometry with no apertures: %v", err)
	}
	if _, ok := g.SurfaceArea(geom.Door); ok {
		t.Error("a room with no door must not expose a DOOR surface")
	}
	if _, ok := g.SurfaceArea(geom.Window); ok {
		t.Error("a room with no window must not expose a WINDOW surface")
	}
	// Total area must then be the plain enclosure.
	want := 2*8.1 + 29.982
	if math.Abs(g.TotalArea()-want) > 1e-9 {
		t.Errorf("TotalArea() = %v, want %v", g.TotalArea(), want)
	}
}

func TestMultipleAperturesOfTheSameKindAggregate(t *testing.T) {
	g, err := geom.New(referenceRoom(), []geom.Aperture{
		{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB},
		{Kind: geom.WindowKind, WidthM: 0.5, HeightM: 1.0, OnWall: geom.WallD},
	})
	if err != nil {
		t.Fatalf("two windows: %v", err)
	}
	got, _ := g.SurfaceArea(geom.Window)
	if want := 1.5; math.Abs(got-want) > 1e-9 {
		t.Fatalf("aggregated WINDOW area = %v, want %v", got, want)
	}
}

// TotalArea must equal the true enclosing area: apertures are relocated out of
// their wall, never added on top of it.
func TestTotalAreaIsConserved(t *testing.T) {
	g := referenceGeometry(t)
	bare := 2*8.1 + 29.982
	if math.Abs(g.TotalArea()-bare) > 1e-9 {
		t.Fatalf("TotalArea() = %v, want %v: apertures must move area, not create it", g.TotalArea(), bare)
	}
	sum := 0.0
	for _, s := range g.Surfaces() {
		sum += s.AreaM2
	}
	if math.Abs(sum-g.TotalArea()) > 1e-9 {
		t.Fatalf("sum of surfaces %v != TotalArea() %v", sum, g.TotalArea())
	}
}

func TestGeometryVolumeMatchesRoom(t *testing.T) {
	g := referenceGeometry(t)
	if g.Volume() != referenceRoom().Volume() {
		t.Fatalf("Geometry.Volume() = %v, want %v", g.Volume(), referenceRoom().Volume())
	}
}

// --- B1 golden check -------------------------------------------------------

// PRD B1: V=21.303, S_total~=46.18, floor=ceiling=8.10, net_walls~=26.56,
// tolerance +/-0.5%.
func TestGoldenB1ReferenceRoomGeometry(t *testing.T) {
	var want struct {
		Name      string  `json:"name"`
		Lx        float64 `json:"lx"`
		Ly        float64 `json:"ly"`
		Lz        float64 `json:"lz"`
		VolumeM3  float64 `json:"volumeM3"`
		TotalArea float64 `json:"totalAreaM2"`
		FloorArea float64 `json:"floorAreaM2"`
		NetWalls  float64 `json:"netWallAreaM2"`
		DoorArea  float64 `json:"doorAreaM2"`
		WindowAre float64 `json:"windowAreaM2"`
	}
	golden.Load(t, "reference_room_geometry.json", &want)

	g := referenceGeometry(t)
	tol := golden.RelPct(0.5)

	if err := tol.Check(want.VolumeM3, g.Volume()); err != nil {
		t.Errorf("volume: %v", err)
	}
	if err := tol.Check(want.TotalArea, g.TotalArea()); err != nil {
		t.Errorf("total area: %v", err)
	}
	floor, _ := g.SurfaceArea(geom.Floor)
	if err := tol.Check(want.FloorArea, floor); err != nil {
		t.Errorf("floor area: %v", err)
	}
	if err := tol.Check(want.NetWalls, g.NetWallArea()); err != nil {
		t.Errorf("net wall area: %v", err)
	}
	door, _ := g.SurfaceArea(geom.Door)
	if err := tol.Check(want.DoorArea, door); err != nil {
		t.Errorf("door area: %v", err)
	}
	win, _ := g.SurfaceArea(geom.Window)
	if err := tol.Check(want.WindowAre, win); err != nil {
		t.Errorf("window area: %v", err)
	}
}
