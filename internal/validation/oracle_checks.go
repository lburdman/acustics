package validation

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/oracle"
	"github.com/mburdman/acustics/internal/reference"
)

// checkB6 — PRD B6: the external oracle.
//
// Only modal frequencies are compared, and they are compared exactly. The
// reverberation time is not compared at all: a statistical RT60 and an
// image-source RT60 are different models of a different idealisation, so a
// tolerance across that gap would measure nothing (ADR 0006).
//
// If the worker cannot run, that is reported as "not run" rather than skipped
// silently. A validation step that disappears when it fails to execute is worse
// than one that was never written.
func checkB6(r *golden.Report) {
	client := oracle.Client{}

	if err := client.Available(); err != nil {
		r.Reference("B6", "External modal oracle", "available", "NOT RUN",
			"the Python validation worker could not be started: "+err.Error()+
				". B6 is deferrable (PRD §4); the modal frequencies remain covered by the "+
				"closed-form B4 goldens.")
		return
	}

	room := reference.Room()
	ext, err := client.ValidateModal(context.Background(), room.Lx, room.Ly, room.Lz, 300, room.SpeedOfSound())
	if err != nil {
		var we *oracle.WorkerError
		detail := err.Error()
		if errors.As(err, &we) {
			detail = we.Code + ": " + we.Message
		}
		r.Reference("B6", "External modal oracle", "a modal census", "NOT RUN",
			"the worker returned an error: "+detail)
		return
	}

	ours, err := modal.Analyze(room, modal.Options{FMaxHz: 300})
	if err != nil {
		r.Bool("B6", "core modal analysis computes", true, false)
		return
	}

	// Which oracle actually ran decides how much this comparison is worth, so
	// it is stated rather than assumed.
	oracleNote := "an independent numpy implementation written from the eigenvalue " +
		"equation — a second implementation in a second language, but not a third-party tool"
	if ext.Oracle == "pyroomacoustics" {
		oracleNote = "pyroomacoustics, a third-party acoustics library"
	}
	r.Reference("B6", "Oracle used", "pyroomacoustics or independent", ext.Oracle, oracleNote)

	// These ARE exact comparisons: the eigenfrequencies of a rigid-walled
	// rectangular room have one closed-form answer, so both sides must agree.
	r.Int("B6", "Total modes agree with the external oracle", ours.Counts.Total, ext.TotalModes)
	r.Int("B6", "Axial modes agree with the external oracle", ours.Counts.Axial, ext.Counts.Axial)
	r.Int("B6", "Tangential modes agree with the external oracle", ours.Counts.Tangential, ext.Counts.Tangential)
	r.Int("B6", "Oblique modes agree with the external oracle", ours.Counts.Oblique, ext.Counts.Oblique)

	if len(ext.Modes) != len(ours.Modes) {
		return
	}

	worstHz, worstAt := 0.0, -1
	indicesAgree := true
	typesAgree := true
	for i := range ours.Modes {
		a, b := ours.Modes[i], ext.Modes[i]
		if a.NX != b.NX || a.NY != b.NY || a.NZ != b.NZ {
			indicesAgree = false
		}
		if string(a.Type) != b.Type {
			typesAgree = false
		}
		if d := math.Abs(a.FreqHz - b.FreqHz); d > worstHz {
			worstHz, worstAt = d, i
		}
	}

	r.Bool("B6", "Mode indices agree, mode for mode", true, indicesAgree)
	r.Bool("B6", "Mode classification agrees, mode for mode", true, typesAgree)

	note := fmt.Sprintf("largest disagreement across all %d modes", len(ours.Modes))
	if worstAt >= 0 {
		m := ours.Modes[worstAt]
		note = fmt.Sprintf("largest disagreement across all %d modes, at (%d,%d,%d) = %.4f Hz",
			len(ours.Modes), m.NX, m.NY, m.NZ, m.FreqHz)
	}
	// 1e-6 Hz is far below any physical significance and far above float noise:
	// both sides evaluate the same closed form in IEEE 754 double precision.
	r.NumNote("B6", "Worst modal frequency disagreement", 0.0, worstHz, golden.Abs(1e-6), "Hz", note)

	// The RT60 comparison the PRD explicitly warns against is NOT made here.
	r.Reference("B6", "Statistical RT60 vs image-source RT60", "not compared", "not compared",
		"deliberately omitted: pyroomacoustics derives RT60 from a simulated impulse response "+
			"and Sabine/Eyring from a diffuse-field assumption. They disagree by design, most "+
			"visibly with unevenly distributed absorption — exactly the treated case. A tolerance "+
			"across that gap would measure nothing (ADR 0006).")
}
