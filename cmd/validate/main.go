// Command validate runs every PRD golden check and writes VALIDATION_REPORT.md.
//
// With -strict it exits non-zero when a gating check fails, so it can be wired
// into CI as a build gate. Order-of-magnitude references (ADR 0006) never
// affect the exit code.
//
// Exit codes: 0 on success (or on failures without -strict), 1 when -strict is
// set and a gating check fails, 2 when the flags are invalid or the report
// cannot be written.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/validation"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now))
}

// run executes the validate command with the production check runner.
func run(args []string, stdout, stderr io.Writer, now func() time.Time) int {
	return runWith(args, stdout, stderr, now, validation.Run)
}

// runWith is run with an injectable check runner, so tests can exercise the
// failure paths without depending on the real golden checks.
func runWith(args []string, stdout, stderr io.Writer, now func() time.Time, runner func(time.Time) golden.Report) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "VALIDATION_REPORT.md", "path of the Markdown report to write; '-' writes to stdout")
	strict := fs.Bool("strict", false, "exit non-zero if any gating golden check fails")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	report := runner(now())
	md := report.Markdown()

	var werr error
	if *out == "-" {
		_, werr = io.WriteString(stdout, md)
	} else {
		werr = os.WriteFile(*out, []byte(md), 0o644)
	}
	if werr != nil {
		fmt.Fprintf(stderr, "validate: writing report: %v\n", werr)
		return 2
	}

	fails := report.Failures()
	fmt.Fprintf(stderr, "validate: %d gating checks, %d failing\n", report.Gating(), fails)
	if fails > 0 {
		fmt.Fprintf(stderr, "validate: see %s for obtained vs expected\n", *out)
		if *strict {
			return 1
		}
	}
	return 0
}
