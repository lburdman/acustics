package geom

import (
	"fmt"
	"math"
)

// Axis names one of the room's three axes. The values index the (Lx, Ly, Lz)
// triple and the (nx, ny, nz) mode indices in that order, so a caller can use an
// Axis directly as an array subscript rather than switching on it.
type Axis int

const (
	AxisX Axis = iota
	AxisY
	AxisZ
)

// String returns the axis letter.
func (a Axis) String() string {
	switch a {
	case AxisX:
		return "x"
	case AxisY:
		return "y"
	case AxisZ:
		return "z"
	}
	return fmt.Sprintf("axis(%d)", int(a))
}

// Frame is how one surface sits in the room: which axis it faces, and which two
// axes its own (u, v) coordinates run along, with their spans.
//
// The convention is fixed here, once, and it is the same one [Aperture] already
// used for OffsetM and SillM:
//
//	FLOOR            z = 0    u = x, spanning Lx    v = y, spanning Ly
//	CEILING          z = Lz   u = x, spanning Lx    v = y, spanning Ly
//	WALL_A           y = 0    u = x, spanning Lx    v = z, spanning Lz
//	WALL_C           y = Ly   u = x, spanning Lx    v = z, spanning Lz
//	WALL_B           x = 0    u = y, spanning Ly    v = z, spanning Lz
//	WALL_D           x = Lx   u = y, spanning Ly    v = z, spanning Lz
//
// Walls A and C span Lx and face each other across Ly; walls B and D span Ly.
// That is the sentence [SurfaceID] already states; this type only fixes which of
// the pair is at the low end of its axis, which had never been written down
// because nothing needed it. Assigning it matters now that a rectangle on a
// surface has to be turned into a rectangle in the room.
//
// AtFarEnd says which of the two parallel faces this is. It takes no part in any
// integral over a rigid-walled mode — every wall of a rigid box is a pressure
// antinode, so cos(n·pi·q/L) is +/-1 at both ends and its square is 1 at either —
// but it is what a renderer needs and what makes the frame a complete
// description rather than half of one.
type Frame struct {
	// Normal is the axis this surface faces along.
	Normal Axis
	// AtFarEnd reports whether the surface sits at the high end of Normal.
	AtFarEnd bool

	// U and V are the axes the surface's own two coordinates run along, and
	// USpanM and VSpanM are their extents.
	U, V           Axis
	USpanM, VSpanM float64
}

// AreaM2 returns the surface's gross area — the whole face of the box, before
// any aperture is cut out of it.
func (f Frame) AreaM2() float64 { return f.USpanM * f.VSpanM }

// frameAxes fixes the axis assignment of the six structural surfaces. Doors and
// windows are deliberately absent: an opening is not a face of the box, it is a
// rectangle relocated out of one, and a room may hold several on different
// walls. See [Room.Frame].
var frameAxes = map[SurfaceID]struct {
	normal   Axis
	atFarEnd bool
	u, v     Axis
}{
	Floor:   {AxisZ, false, AxisX, AxisY},
	Ceiling: {AxisZ, true, AxisX, AxisY},
	WallA:   {AxisY, false, AxisX, AxisZ},
	WallC:   {AxisY, true, AxisX, AxisZ},
	WallB:   {AxisX, false, AxisY, AxisZ},
	WallD:   {AxisX, true, AxisY, AxisZ},
}

// Frame returns how one of the six structural surfaces sits in this room.
//
// It is defined for FLOOR, CEILING and the four walls only. DOOR and WINDOW have
// no frame of their own on purpose: they are not faces of the box. A door's area
// is relocated out of the wall that holds it, and two doors on two different
// walls share one DOOR surface, so "the door surface's rectangle" is not a thing
// that exists. Absorption on an opening is attributed to its host wall by the
// caller that knows the placements.
func (r Room) Frame(id SurfaceID) (Frame, error) {
	a, ok := frameAxes[id]
	if !ok {
		return Frame{}, &SurfaceError{ID: id, Reason: "is not a face of the room"}
	}
	span := [3]float64{r.Lx, r.Ly, r.Lz}
	return Frame{
		Normal: a.normal, AtFarEnd: a.atFarEnd,
		U: a.u, V: a.v,
		USpanM: span[a.u], VSpanM: span[a.v],
	}, nil
}

// Rect is an axis-aligned rectangle on one surface, stated in that surface's own
// two coordinates.
//
// The field names are [Aperture]'s, and deliberately so: on a wall this is the
// same rectangle an opening is described by, measured the same way, so one
// convention serves both and a client that can already place a door can place a
// panel. OffsetM runs along the surface's u axis from its origin edge and SillM
// along v. On a floor or a ceiling there is no sill to speak of — v is y — and
// the name is kept anyway rather than minting a second vocabulary for the same
// two numbers.
//
// Unlike an aperture, a Rect is not a hole. It changes no area and relocates
// nothing; it says where an area that was already counted actually sits.
type Rect struct {
	OffsetM float64 `json:"offsetM"`
	SillM   float64 `json:"sillM"`
	WidthM  float64 `json:"widthM"`
	HeightM float64 `json:"heightM"`
}

// AreaM2 returns the rectangle's area.
func (r Rect) AreaM2() float64 { return r.WidthM * r.HeightM }

// Valid reports whether the rectangle is a usable placement: every field finite,
// the origin non-negative, and both extents strictly positive.
//
// Zero extent is refused rather than tolerated. A rectangle of no width is not a
// position, it is the absence of one, and the quantity it would be used for —
// the mode-shape average over the rectangle — is 0/0 there. A caller who means
// "no treatment" says so with an area of zero, which is already a no-op.
func (r Rect) Valid() bool {
	for _, v := range [4]float64{r.OffsetM, r.SillM, r.WidthM, r.HeightM} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return r.OffsetM >= 0 && r.SillM >= 0 && r.WidthM > 0 && r.HeightM > 0
}

// Contains reports whether rect fits inside the surface f describes.
//
// The far-edge limits carry [fitEpsilonM] of slack, for the reason [New] gives
// for aperture offsets: a caller who computes "flush with the far edge" as
// span - width in float64 lands a few ulps either side of it, and a nanometre is
// below any dimension a room is described in.
func (f Frame) Contains(r Rect) bool {
	if !r.Valid() {
		return false
	}
	return r.OffsetM+r.WidthM <= f.USpanM+fitEpsilonM &&
		r.SillM+r.HeightM <= f.VSpanM+fitEpsilonM
}
