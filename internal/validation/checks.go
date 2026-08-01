package validation

import "github.com/mburdman/acustics/internal/golden"

// Each check function below is populated by the batch that owns it. They are
// declared here from the start so the report's shape — and the fact that a
// batch's checks are missing — is visible rather than implicit.

func checkB1(r *golden.Report) {}
func checkB2(r *golden.Report) {}
func checkB3(r *golden.Report) {}
func checkB4(r *golden.Report) {}
func checkB5(r *golden.Report) {}
func checkB7(r *golden.Report) {}
