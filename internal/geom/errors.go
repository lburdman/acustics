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
// shape — too wide for the wall, or too tall for the room.
type ApertureFitError struct {
	Index     int
	Wall      SurfaceID
	Dimension string // "widthM" or "heightM"
	ValueM    float64
	LimitM    float64
}

func (e *ApertureFitError) Error() string {
	return fmt.Sprintf("aperture %d on %s: %s = %.4f m exceeds the %.4f m available",
		e.Index, e.Wall, e.Dimension, e.ValueM, e.LimitM)
}

// SurfaceError reports an operation applied to the wrong kind of surface.
type SurfaceError struct {
	ID     SurfaceID
	Reason string
}

func (e *SurfaceError) Error() string {
	return fmt.Sprintf("surface %q: %s", e.ID, e.Reason)
}
