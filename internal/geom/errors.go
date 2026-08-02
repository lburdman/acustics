package geom

import "fmt"

// The calculation path never panics (PRD 2.2). Every rejection below is a typed
// error so the API layer can map it to a status code by type rather than by
// matching on message text.

// DimensionError reports a room dimension that cannot describe a real room.
type DimensionError struct {
	Axis   string
	Value  float64
	Reason string
}

func (e *DimensionError) Error() string {
	return fmt.Sprintf("room dimension %s = %v: %s", e.Axis, e.Value, e.Reason)
}

// ApertureError reports a malformed aperture.
type ApertureError struct {
	Index  int
	Reason string
}

func (e *ApertureError) Error() string {
	return fmt.Sprintf("aperture %d: %s", e.Index, e.Reason)
}

// ApertureOverflowError reports apertures whose combined area exceeds the gross
// area of the wall they were placed on.
type ApertureOverflowError struct {
	Wall           SurfaceID
	ApertureAreaM2 float64
	WallAreaM2     float64
}

func (e *ApertureOverflowError) Error() string {
	return fmt.Sprintf("apertures on %s total %.4f m2, which exceeds the wall's %.4f m2",
		e.Wall, e.ApertureAreaM2, e.WallAreaM2)
}

// ApertureFitError reports an aperture that fits its wall by area but not by
// shape — too wide for the wall, too tall for the room, or pushed off an edge
// by its own position.
type ApertureFitError struct {
	Index int
	Wall  SurfaceID

	// Dimension names the field that did not fit: "widthM" or "heightM" for a
	// size that exceeds the wall, "offsetM" or "sillM" for a position that
	// carries an otherwise legal size past an edge.
	Dimension string

	ValueM float64

	// LimitM is the largest value Dimension could have taken. For a size that is
	// the wall's own extent; for a position it is that extent minus the
	// aperture's size, which is the number the caller has to come under.
	LimitM float64
}

func (e *ApertureFitError) Error() string {
	return fmt.Sprintf("aperture %d on %s: %s = %.4f m exceeds the %.4f m available",
		e.Index, e.Wall, e.Dimension, e.ValueM, e.LimitM)
}

// ApertureOverlapError reports two apertures on one wall whose rectangles
// intersect.
//
// This is refused rather than tolerated because the package's governing
// invariant is arithmetic, not aesthetic. An aperture *relocates* area out of
// its wall: the wall loses exactly the aperture's area and the DOOR or WINDOW
// surface gains it. Two overlapping openings subtract their shared region from
// the wall twice and add it to the aperture surfaces twice, so the wall ends up
// smaller than the hole actually cut in it and the opening surface larger than
// the glass actually installed. Total enclosing area still balances, which is
// what makes the fault invisible: only the split between wall and opening is
// wrong, and it moves RT60 by attributing absorption to the wrong alpha curve.
//
// Apertures that merely touch along an edge are not an overlap.
type ApertureOverlapError struct {
	IndexA int
	IndexB int
	Wall   SurfaceID
}

func (e *ApertureOverlapError) Error() string {
	return fmt.Sprintf("apertures %d and %d overlap on %s: two openings cannot occupy the same part of a wall",
		e.IndexA, e.IndexB, e.Wall)
}

// SurfaceError reports an operation applied to the wrong kind of surface.
type SurfaceError struct {
	ID     SurfaceID
	Reason string
}

func (e *SurfaceError) Error() string {
	return fmt.Sprintf("surface %q: %s", e.ID, e.Reason)
}
