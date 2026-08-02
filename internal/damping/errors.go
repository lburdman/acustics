package damping

import "fmt"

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
