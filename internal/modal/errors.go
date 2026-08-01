package modal

import "fmt"

// OptionError reports an analysis option that cannot be honoured.
type OptionError struct {
	Field  string
	Value  float64
	Reason string
}

func (e *OptionError) Error() string {
	return fmt.Sprintf("modal option %s = %v: %s", e.Field, e.Value, e.Reason)
}

// LimitError reports an enumeration too large to answer.
//
// It is an error rather than a truncated list on purpose. A mode census cut off
// at the limit is a wrong analysis presented as a complete one — the counts, the
// third-octave distribution and the Bonello verdict would all be computed over
// an arbitrary subset, and nothing in the response would say so. Refusing costs
// the caller one retry; truncating costs them a plausible wrong answer.
type LimitError struct {
	// What names what was being enumerated, e.g. "modes".
	What string
	// Count is how many had been produced when the limit was passed, so the
	// caller can see how far over the request was rather than only that it was.
	Count int
	Limit int
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("this room produces %d %s at the requested ceiling, over the limit of %d: lower fMaxHz so the analysis covers a narrower band",
		e.Count, e.What, e.Limit)
}
