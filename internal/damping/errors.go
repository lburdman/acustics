package damping

import (
	"fmt"

	"github.com/mburdman/acustics/internal/geom"
)

// InputError reports an input from which no damping can be derived.
//
// Every path here is an internal inconsistency rather than a client mistake:
// internal/stats already refuses a room with no absorption, and internal/modal
// only ever emits positive finite frequencies. It is a typed error rather than
// a panic because the calculation path never panics (PRD §2.2), and it is an
// error rather than a zero value because the alternative is an Inf or a NaN in
// a JSON body — which encoding/json refuses to write, turning a wrong number
// into a truncated response.
type InputError struct {
	Field  string
	Value  float64
	Reason string
}

func (e *InputError) Error() string {
	return fmt.Sprintf("damping input %s = %v: %s", e.Field, e.Value, e.Reason)
}

// PatchError reports an absorbing patch that cannot be placed on the room.
//
// It is separate from [InputError] because it names a patch rather than a
// scalar. Like [InputError] it is an internal inconsistency by the time it is
// reachable through the API: internal/stats validates an assignment's rectangle
// against the same surface frame before the calculation starts, and returns its
// own *AssignmentError — the 400 a client sees. Anything that gets past that and
// fails here is a disagreement between two layers, not a client mistake, so it
// is deliberately left unmapped and surfaces as the 500 it is.
type PatchError struct {
	Index   int
	Surface geom.SurfaceID
	Reason  string
}

func (e *PatchError) Error() string {
	return fmt.Sprintf("absorbing patch %d on surface %s: %s", e.Index, e.Surface, e.Reason)
}
