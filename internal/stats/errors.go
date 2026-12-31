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

// ZeroAreaSurfaceError reports an assignment to a surface with no area left —
// a wall entirely consumed by its apertures.
//
// The geometry stays permissive about that wall: a facade modelled as glazing
// from edge to edge is a reasonable thing to express, and it contributes exactly
// nothing to the absorption sum either way. What cannot stay silent is the
// assignment. Nothing times any α is nothing, so accepting it would return 200
// with a breakdown that never mentions the material the caller asked for, and no
// hint that their input was dropped.
type ZeroAreaSurfaceError struct {
	Surface geom.SurfaceID
	Index   int
}

func (e *ZeroAreaSurfaceError) Error() string {
	return fmt.Sprintf("assignment %d targets surface %s, which its apertures leave with no area: the treatment would have no effect",
		e.Index, e.Surface)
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

// NotComputableError reports a room for which some quantity of the statistical
// result is not a finite number greater than zero.
//
// Every dimension can be individually finite and positive, as geometry requires,
// while a product or quotient of them is not representable: the volume and areas
// overflow to +Inf or underflow to 0, and the reverberation times follow them to
// NaN, +Inf or 0. None of those is an answer, and the non-finite ones cannot even
// be serialised. No size limit is implied: only what actually fails to compute is
// refused.
type NotComputableError struct {
	// Quantity names the first figure that failed, such as "volume" or
	// "Sabine RT60 at 125 Hz".
	Quantity string
	// Value is what it evaluated to. It may be NaN or infinite, so it must not
	// be placed anywhere it would be encoded as a JSON number.
	Value float64
}

func (e *NotComputableError) Error() string {
	return fmt.Sprintf("the room cannot be computed: %s evaluates to %v, not a finite number greater than zero",
		e.Quantity, e.Value)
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
