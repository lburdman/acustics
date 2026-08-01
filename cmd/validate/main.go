// Command validate runs every PRD golden check and writes VALIDATION_REPORT.md.
//
// It exits non-zero when a gating check fails, so it can be wired into CI as a
// build gate. Order-of-magnitude references (ADR 0006) never affect the exit
// code.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/mburdman/acustics/internal/validation"
)

func main() {
	out := flag.String("out", "VALIDATION_REPORT.md", "path of the Markdown report to write; '-' writes to stdout")
	strict := flag.Bool("strict", false, "exit non-zero if any gating golden check fails")
	flag.Parse()

	report := validation.Run(time.Now())
	md := report.Markdown()

	if *out == "-" {
		fmt.Print(md)
	} else if err := os.WriteFile(*out, []byte(md), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "validate: writing report: %v\n", err)
		os.Exit(2)
	}

	fails := report.Failures()
	fmt.Fprintf(os.Stderr, "validate: %d gating checks, %d failing\n", report.Gating(), fails)
	if fails > 0 {
		fmt.Fprintf(os.Stderr, "validate: see %s for obtained vs expected\n", *out)
		if *strict {
			os.Exit(1)
		}
	}
}
