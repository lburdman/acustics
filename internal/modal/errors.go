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
