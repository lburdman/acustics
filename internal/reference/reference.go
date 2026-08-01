// Package reference holds the PRD's canonical fixtures: the §8 reference room
// and the treatment scenarios the golden checks are stated against.
//
// It is ordinary (non-test) code on purpose. Both the test suite and
// cmd/validate assert against these fixtures, and if each kept its own copy the
// two could drift — at which point a green test suite and a green validation
// report would no longer be describing the same room.
package reference

import "github.com/mburdman/acustics/internal/geom"

// Room is the PRD §8 room: 3.0 x 2.7 x 2.63 m.
//
// The near-equality of Ly (2.7) and Lz (2.63) is the point of this fixture: it
// puts the Y and Z axial modes 2.7% apart, which must be detected as a modal
// overlap in B4.
func Room() geom.Room {
	return geom.Room{Lx: 3.0, Ly: 2.7, Lz: 2.63}
}

// Apertures are the room's wooden door (wall A) and single-glazed window
// (wall B).
func Apertures() []geom.Aperture {
	return []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2.0, OnWall: geom.WallA},
		{Kind: geom.WindowKind, WidthM: 1.82, HeightM: 1.2, OnWall: geom.WallB},
	}
}

// Geometry returns the resolved reference geometry.
//
// It panics on error because the fixture is a compile-time constant of the
// project: if the reference room stops being constructible, every golden in the
// repository is meaningless and failing loudly at startup is the correct
// outcome. No request path reaches this function.
func Geometry() geom.Geometry {
	g, err := geom.New(Room(), Apertures())
	if err != nil {
		panic("reference: the PRD reference room is not constructible: " + err.Error())
	}
	return g
}
