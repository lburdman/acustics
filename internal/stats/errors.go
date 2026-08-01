package stats

import (
	"fmt"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/octave"
)

// UnknownMaterialError reports a material id that is not in the catalog.
type UnknownMaterialError struct {
	ID      string
	Surface geom.SurfaceID // empty when the id came from the request's base material
}

func (e *UnknownMaterialError) Error() string {
	if e.Surface == "" {
		return fmt.Sprintf("unknown material %q", e.ID)
	}
	return fmt.Sprintf("unknown material %q assigned to surface %s", e.ID, e.Surface)
}

// UnknownSurfaceError reports an assignment to a surface this room does not
// have — most often a DOOR or WINDOW in a room with no such aperture.
type UnknownSurfaceError struct {
	Surface geom.SurfaceID
	Index   int
}

func (e *UnknownSurfaceError) Error() string {
	return fmt.Sprintf("assignment %d targets surface %q, which this room does not have", e.Index, e.Surface)
}

// SurfaceOverflowError reports assignments covering more area than the surface
// has.
type SurfaceOverflowError struct {
	Surface     geom.SurfaceID
	AssignedM2  float64
	AvailableM2 float64
}

func (e *SurfaceOverflowError) Error() string {
	return fmt.Sprintf("surface %s has %.4f m² assigned but only %.4f m² available",
		e.Surface, e.AssignedM2, e.AvailableM2)
}

// AssignmentError reports a malformed assignment.
type AssignmentError struct {
	Index   int
	Surface geom.SurfaceID
	Reason  string
}

func (e *AssignmentError) Error() string {
	return fmt.Sprintf("assignment %d on surface %s: %s", e.Index, e.Surface, e.Reason)
}

// NoAbsorptionError reports a room that absorbs nothing in some band.
//
// Its reverberation time is infinite. Returning +Inf instead would propagate
// silently into the Schröder frequency and out through the API as a JSON null,
// so it is rejected at the source.
type NoAbsorptionError struct {
	Band octave.Band
}

func (e *NoAbsorptionError) Error() string {
	return fmt.Sprintf("the room absorbs nothing at %s Hz: reverberation time is unbounded", e.Band)
}
