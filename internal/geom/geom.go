// Package geom models the rectangular ("shoebox") room: its volume, its six
// bounding surfaces, and the apertures cut out of its walls.
//
// The invariant that governs the whole package is area conservation. An
// aperture does not add surface to the room; it *relocates* area out of the
// wall that contains it and into its own surface, which then carries a
// different absorption coefficient. Total enclosing area is therefore
// unaffected by how many doors and windows a room has, and that is asserted
// directly in the tests.
package geom

import (
	"fmt"
	"math"
)

// SurfaceID names one of the room's addressable surfaces. Wall A and wall C
// span Lx (they face each other across Ly); wall B and wall D span Ly.
type SurfaceID string

const (
	Floor   SurfaceID = "FLOOR"
	Ceiling SurfaceID = "CEILING"
	WallA   SurfaceID = "WALL_A"
	WallB   SurfaceID = "WALL_B"
	WallC   SurfaceID = "WALL_C"
	WallD   SurfaceID = "WALL_D"
	Door    SurfaceID = "DOOR"
	Window  SurfaceID = "WINDOW"
)

// surfaceOrder fixes the iteration order of Surfaces(). Determinism matters:
// these areas feed golden checks and a JSON response.
var surfaceOrder = []SurfaceID{Floor, Ceiling, WallA, WallB, WallC, WallD, Door, Window}

// IsWall reports whether id names one of the four walls.
func (id SurfaceID) IsWall() bool {
	switch id {
	case WallA, WallB, WallC, WallD:
		return true
	}
	return false
}

// Valid reports whether id names a known surface.
func (id SurfaceID) Valid() bool {
	for _, s := range surfaceOrder {
		if s == id {
			return true
		}
	}
	return false
}

// AllSurfaceIDs returns every addressable surface, in canonical order.
func AllSurfaceIDs() []SurfaceID {
	out := make([]SurfaceID, len(surfaceOrder))
	copy(out, surfaceOrder)
	return out
}

// ApertureKind distinguishes a door from a window. It is required rather than
// inferred, because the kind is what selects the opening's default absorption
// (ADR 0008): silently defaulting it would attach the wrong alpha curve to a
// real surface and quietly move every RT60 in the room.
type ApertureKind string

const (
	DoorKind   ApertureKind = "DOOR"
	WindowKind ApertureKind = "WINDOW"
)

// Surface of the aperture kind: the surface an aperture of this kind feeds.
func (k ApertureKind) Surface() (SurfaceID, bool) {
	switch k {
	case DoorKind:
		return Door, true
	case WindowKind:
		return Window, true
	}
	return "", false
}

// Aperture is an opening cut out of one wall.
//
// Position is optional and presentational only. It says where on the wall the
// opening sits so a renderer can draw it, and it takes no part in any acoustic
// result: absorption enters through [Aperture.Area], which is width times
// height and nothing else. Two rooms differing only in where their doors are
// have the same RT60 and the same modes (ADR 0017).
type Aperture struct {
	Kind    ApertureKind `json:"kind"`
	WidthM  float64      `json:"widthM"`
	HeightM float64      `json:"heightM"`
	OnWall  SurfaceID    `json:"onWall"`

	// OffsetM is the distance in metres from the wall's origin edge to the
	// aperture's near edge, measured along the wall. The origin edge is the one
	// at the low end of the axis the wall spans — x = 0 for walls A and C, y = 0
	// for walls B and D — so the convention is stated in room coordinates and
	// needs no notion of which side the viewer is standing on.
	//
	// Nil means centred: (wallWidth − WidthM)/2.
	OffsetM *float64 `json:"offsetM,omitempty"`

	// SillM is the height in metres of the aperture's bottom edge above the
	// floor. Nil means the kind's default placement — a DOOR rests on the floor
	// at 0, a WINDOW is centred in the room's height at (Lz − HeightM)/2.
	//
	// Both fields are pointers rather than plain floats because 0 is a
	// meaningful position — a door on the floor, a window flush with the wall's
	// origin edge — so "unset" and "zero" have to stay distinguishable. Compare
	// [Room.TemperatureC], which is optional for the same reason.
	SillM *float64 `json:"sillM,omitempty"`
}

// Offset is a convenience constructor for the optional aperture position
// fields, [Aperture.OffsetM] and [Aperture.SillM].
func Offset(m float64) *float64 { return &m }

// Area returns the aperture's area in m2.
//
// Position deliberately does not appear here. This is the only quantity the
// acoustic core reads off an aperture, so keeping it a function of width and
// height alone is what makes position provably inert (ADR 0017).
func (a Aperture) Area() float64 { return a.WidthM * a.HeightM }

// Placement is an aperture resolved to an explicit rectangle on its wall, with
// every optional position field replaced by the value the defaults chose.
//
// It exists so a client can draw the opening without re-deriving the default
// placement rule, and so that rule stays owned by one package.
type Placement struct {
	Kind    ApertureKind `json:"kind"`
	OnWall  SurfaceID    `json:"onWall"`
	WidthM  float64      `json:"widthM"`
	HeightM float64      `json:"heightM"`
	OffsetM float64      `json:"offsetM"`
	SillM   float64      `json:"sillM"`
}

// FarEdgeM returns the along-wall coordinate of the aperture's far edge.
func (p Placement) FarEdgeM() float64 { return p.OffsetM + p.WidthM }

// TopM returns the height of the aperture's top edge above the floor.
func (p Placement) TopM() float64 { return p.SillM + p.HeightM }

// Overlaps reports whether p and q occupy intersecting rectangles of the same
// wall. Two apertures that merely touch along an edge do not overlap: a door
// and a sidelight sharing a jamb is a real thing to want to draw.
//
// The far edges are sums, so a shared edge may not be shared in float64 (0.1 +
// 0.2 lands just past 0.3). An intersection no deeper than [fitEpsilonM] on
// either axis therefore counts as touching.
func (p Placement) Overlaps(q Placement) bool {
	if p.OnWall != q.OnWall {
		return false
	}
	return p.OffsetM < q.FarEdgeM()-fitEpsilonM && q.OffsetM < p.FarEdgeM()-fitEpsilonM &&
		p.SillM < q.TopM()-fitEpsilonM && q.SillM < p.TopM()-fitEpsilonM
}

// place resolves one aperture's optional position on a wall of the given width.
//
// It assumes the aperture has already cleared the size checks in [New]: both
// defaults subtract the aperture's own size from the space available, so an
// oversized opening would centre at a negative coordinate. Running the size
// checks first means that case is rejected before it can be silently placed.
func (r Room) place(a Aperture, wallWidthM float64) Placement {
	p := Placement{
		Kind: a.Kind, OnWall: a.OnWall, WidthM: a.WidthM, HeightM: a.HeightM,
		OffsetM: (wallWidthM - a.WidthM) / 2,
	}
	if a.OffsetM != nil {
		p.OffsetM = *a.OffsetM
	}
	switch {
	case a.SillM != nil:
		p.SillM = *a.SillM
	case a.Kind == DoorKind:
		p.SillM = 0 // a door people walk through starts at the floor
	default:
		p.SillM = (r.Lz - a.HeightM) / 2
	}
	return p
}

// Room is the shoebox itself.
type Room struct {
	Lx float64 `json:"lx"`
	Ly float64 `json:"ly"`
	Lz float64 `json:"lz"`

	// TemperatureC is optional. When nil the speed of sound is the PRD's flat
	// 343.0 m/s; when set it is derived from the temperature. See SpeedOfSound.
	TemperatureC *float64 `json:"temperatureC,omitempty"`
}

// Temp is a convenience constructor for the optional temperature field.
func Temp(c float64) *float64 { return &c }

// Volume returns the room volume in m3.
func (r Room) Volume() float64 { return r.Lx * r.Ly * r.Lz }

// FloorArea returns the floor area in m2.
func (r Room) FloorArea() float64 { return r.Lx * r.Ly }

// CeilingArea returns the ceiling area in m2, equal to the floor in a shoebox.
func (r Room) CeilingArea() float64 { return r.FloorArea() }

// Perimeter returns the floor perimeter in m.
func (r Room) Perimeter() float64 { return 2 * (r.Lx + r.Ly) }

// GrossWallArea returns the total wall area in m2, before apertures.
func (r Room) GrossWallArea() float64 { return r.Perimeter() * r.Lz }

// WallGrossArea returns the area of one wall before apertures.
func (r Room) WallGrossArea(id SurfaceID) (float64, error) {
	switch id {
	case WallA, WallC:
		return r.Lx * r.Lz, nil
	case WallB, WallD:
		return r.Ly * r.Lz, nil
	}
	return 0, &SurfaceError{ID: id, Reason: "not a wall"}
}

// wallWidth returns the horizontal span of one wall, the same dispatch
// [Room.WallGrossArea] makes: walls A and C span Lx, walls B and D span Ly.
// Every wall is Lz high, so the height limit needs no dispatch at all.
func (r Room) wallWidth(id SurfaceID) (float64, error) {
	switch id {
	case WallA, WallC:
		return r.Lx, nil
	case WallB, WallD:
		return r.Ly, nil
	}
	return 0, &SurfaceError{ID: id, Reason: "not a wall"}
}

// fitEpsilonM is the slack allowed on an aperture's position limits, and on the
// shared edge of two neighbouring apertures, in metres. A nanometre is below any
// dimension a room is described in, so it can only ever absorb floating-point
// noise from a limit derived arithmetically — the same argument internal/stats
// makes for its own tolerance on assigned areas.
const fitEpsilonM = 1e-9

// DefaultSpeedOfSound is the PRD's nominal speed of sound in m/s. It is used
// whenever no temperature is supplied, and the modal goldens are stated at
// exactly this value.
const DefaultSpeedOfSound = 343.0

// SpeedOfSound returns c in m/s.
//
// With no temperature it returns exactly [DefaultSpeedOfSound]. With one it
// returns 331.3·√(1 + T/273.15), which at 20 C gives 343.21 — deliberately not
// snapped to 343, so a caller who supplies a temperature gets the temperature's
// answer and a caller who does not gets the reproducible golden value.
func (r Room) SpeedOfSound() float64 {
	if r.TemperatureC == nil {
		return DefaultSpeedOfSound
	}
	return 331.3 * math.Sqrt(1+*r.TemperatureC/273.15)
}

// Validate reports whether the room is physically constructible.
func (r Room) Validate() error {
	for _, d := range []struct {
		axis string
		v    float64
	}{{"Lx", r.Lx}, {"Ly", r.Ly}, {"Lz", r.Lz}} {
		if math.IsNaN(d.v) || math.IsInf(d.v, 0) {
			return &DimensionError{Axis: d.axis, Value: d.v, Reason: "not a finite number"}
		}
		if d.v <= 0 {
			return &DimensionError{Axis: d.axis, Value: d.v, Reason: "must be greater than zero"}
		}
	}
	if r.TemperatureC != nil {
		t := *r.TemperatureC
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return &DimensionError{Axis: "temperatureC", Value: t, Reason: "not a finite number"}
		}
		// Below absolute zero the speed-of-sound formula takes a square root of
		// a negative number and yields NaN, which would poison every mode.
		if t <= -273.15 {
			return &DimensionError{Axis: "temperatureC", Value: t, Reason: "must be above absolute zero"}
		}
	}
	return nil
}

// Surface is one addressable surface with its net area.
type Surface struct {
	ID     SurfaceID `json:"surface"`
	AreaM2 float64   `json:"areaM2"`
}

// Geometry is a validated room with its apertures resolved into net surface
// areas. Build it with [New]; the zero value is not meaningful.
type Geometry struct {
	room       Room
	apertures  []Aperture
	placements []Placement
	surfaces   []Surface
	byID       map[SurfaceID]float64
}

// New validates the room and its apertures and resolves the net surfaces.
//
// Apertures are subtracted from the specific wall named by OnWall, and the
// per-wall sum is what is checked against that wall's gross area — a room can
// hold more aperture area than any single wall could, as long as no individual
// wall is over-subscribed. Each aperture must also fit its wall's width and the
// room's height; area alone would admit openings no wall could contain.
//
// Finally each aperture is resolved to a [Placement] and checked *there*: an
// opening that fits the wall can still be pushed off its edge by its own
// offset, and two openings on one wall can be positioned to intersect. The
// second case is refused for an arithmetic reason, not an aesthetic one — see
// [ApertureOverlapError].
func New(room Room, apertures []Aperture) (Geometry, error) {
	if err := room.Validate(); err != nil {
		return Geometry{}, err
	}

	cutPerWall := map[SurfaceID]float64{}
	areaPerKind := map[SurfaceID]float64{}

	for i, ap := range apertures {
		if _, ok := ap.Kind.Surface(); !ok {
			return Geometry{}, &ApertureError{
				Index:  i,
				Reason: fmt.Sprintf("kind %q is not one of DOOR or WINDOW", ap.Kind),
			}
		}
		if !ap.OnWall.IsWall() {
			return Geometry{}, &ApertureError{
				Index:  i,
				Reason: fmt.Sprintf("onWall %q is not one of WALL_A, WALL_B, WALL_C, WALL_D", ap.OnWall),
			}
		}
		for _, d := range []struct {
			name string
			v    float64
		}{{"widthM", ap.WidthM}, {"heightM", ap.HeightM}} {
			if math.IsNaN(d.v) || math.IsInf(d.v, 0) || d.v <= 0 {
				return Geometry{}, &ApertureError{
					Index:  i,
					Reason: fmt.Sprintf("%s must be a positive finite number, got %v", d.name, d.v),
				}
			}
		}
		// Position, unlike size, may legitimately be zero: a door on the floor
		// sits at sillM = 0. Negative is still outside the wall, and a non-finite
		// offset would propagate into the placement a client draws from.
		for _, d := range []struct {
			name string
			v    *float64
		}{{"offsetM", ap.OffsetM}, {"sillM", ap.SillM}} {
			if d.v == nil {
				continue
			}
			if math.IsNaN(*d.v) || math.IsInf(*d.v, 0) || *d.v < 0 {
				return Geometry{}, &ApertureError{
					Index:  i,
					Reason: fmt.Sprintf("%s must be a non-negative finite number, got %v", d.name, *d.v),
				}
			}
		}
		cutPerWall[ap.OnWall] += ap.Area()
		surf, _ := ap.Kind.Surface()
		areaPerKind[surf] += ap.Area()
	}

	for _, wall := range []SurfaceID{WallA, WallB, WallC, WallD} {
		cut := cutPerWall[wall]
		if cut == 0 {
			continue
		}
		gross, err := room.WallGrossArea(wall)
		if err != nil {
			return Geometry{}, err
		}
		if cut > gross {
			return Geometry{}, &ApertureOverflowError{
				Wall: wall, ApertureAreaM2: cut, WallAreaM2: gross,
			}
		}
	}

	// Area is necessary but not sufficient: a 5.0 m x 0.5 m window is 2.5 m2,
	// comfortably inside a 2.7 m wide wall's 7.101 m2, and still cannot be cut
	// into a wall it is nearly twice as wide as. Each aperture must therefore
	// also fit the wall's two dimensions.
	//
	// This runs after the per-wall totals so that an aperture oversized in every
	// sense keeps reporting as the overflow it has always reported as; what is
	// left for this loop is exactly the case the area check cannot see.
	for i, ap := range apertures {
		width, err := room.wallWidth(ap.OnWall)
		if err != nil {
			return Geometry{}, err
		}
		for _, d := range []struct {
			name  string
			v     float64
			limit float64
		}{{"widthM", ap.WidthM, width}, {"heightM", ap.HeightM, room.Lz}} {
			if d.v > d.limit {
				return Geometry{}, &ApertureFitError{
					Index: i, Wall: ap.OnWall, Dimension: d.name, ValueM: d.v, LimitM: d.limit,
				}
			}
		}
	}

	// Position is checked last, once every aperture is known to fit its wall by
	// size. The limit reported is the largest offset that still fits rather than
	// the wall's own extent, so the error names the number the caller has to come
	// under and [ApertureFitError] needs no new shape.
	//
	// Unlike the size limits above, these are a subtraction, and a caller who
	// computes "flush with the far edge" as wallWidth − widthM will land a few
	// ulps either side of it. [fitEpsilonM] absorbs that; anything larger is a
	// real overhang.
	placements := make([]Placement, 0, len(apertures))
	for i, ap := range apertures {
		width, err := room.wallWidth(ap.OnWall)
		if err != nil {
			return Geometry{}, err
		}
		p := room.place(ap, width)
		for _, d := range []struct {
			name  string
			v     float64
			limit float64
		}{
			{"offsetM", p.OffsetM, width - p.WidthM},
			{"sillM", p.SillM, room.Lz - p.HeightM},
		} {
			if d.v > d.limit+fitEpsilonM {
				return Geometry{}, &ApertureFitError{
					Index: i, Wall: ap.OnWall, Dimension: d.name, ValueM: d.v, LimitM: d.limit,
				}
			}
		}
		placements = append(placements, p)
	}

	for i := range placements {
		for j := i + 1; j < len(placements); j++ {
			if placements[i].Overlaps(placements[j]) {
				return Geometry{}, &ApertureOverlapError{
					IndexA: i, IndexB: j, Wall: placements[i].OnWall,
				}
			}
		}
	}

	g := Geometry{
		room:       room,
		apertures:  append([]Aperture(nil), apertures...),
		placements: placements,
		byID:       map[SurfaceID]float64{},
	}

	add := func(id SurfaceID, area float64) {
		g.surfaces = append(g.surfaces, Surface{ID: id, AreaM2: area})
		g.byID[id] = area
	}

	add(Floor, room.FloorArea())
	add(Ceiling, room.CeilingArea())
	for _, wall := range []SurfaceID{WallA, WallB, WallC, WallD} {
		gross, _ := room.WallGrossArea(wall)
		add(wall, gross-cutPerWall[wall])
	}
	// Aperture surfaces exist only if the room actually has one.
	for _, id := range []SurfaceID{Door, Window} {
		if a := areaPerKind[id]; a > 0 {
			add(id, a)
		}
	}

	return g, nil
}

// Room returns the underlying room.
func (g Geometry) Room() Room { return g.room }

// Volume returns the room volume in m3.
func (g Geometry) Volume() float64 { return g.room.Volume() }

// SpeedOfSound returns c in m/s for this room.
func (g Geometry) SpeedOfSound() float64 { return g.room.SpeedOfSound() }

// Apertures returns a copy of the room's apertures, exactly as supplied — an
// omitted position is still omitted. Use [Geometry.Placements] for the resolved
// rectangles.
func (g Geometry) Apertures() []Aperture {
	return append([]Aperture(nil), g.apertures...)
}

// Placements returns each aperture resolved to an explicit rectangle on its
// wall, in the order the apertures were supplied. The slice is a copy.
func (g Geometry) Placements() []Placement {
	return append([]Placement(nil), g.placements...)
}

// Surfaces returns every surface with its net area, in canonical order.
// The slice is a copy: a caller cannot corrupt the geometry through it.
func (g Geometry) Surfaces() []Surface {
	return append([]Surface(nil), g.surfaces...)
}

// SurfaceArea returns the net area of one surface, and whether it exists.
func (g Geometry) SurfaceArea(id SurfaceID) (float64, bool) {
	a, ok := g.byID[id]
	return a, ok
}

// TotalArea returns the total enclosing area S_total in m2.
func (g Geometry) TotalArea() float64 {
	sum := 0.0
	for _, s := range g.surfaces {
		sum += s.AreaM2
	}
	return sum
}

// NetWallArea returns the combined area of the four walls after apertures.
func (g Geometry) NetWallArea() float64 {
	sum := 0.0
	for _, wall := range []SurfaceID{WallA, WallB, WallC, WallD} {
		sum += g.byID[wall]
	}
	return sum
}
