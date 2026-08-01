package validation

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/oracle"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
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

	// Which oracle actually ran decides how much this comparison is worth, so it
	// is stated rather than assumed. For the modal census it is always the
	// independent implementation: pyroomacoustics has no eigenmode API, and
	// labelling this "pyroomacoustics" merely because the library is installed
	// would be a false provenance claim (ADR 0013).
	r.Reference("B6", "Oracle for the modal census", "independent", ext.Oracle,
		"pyroomacoustics exposes image_source_model, measure_rt60 and rt60_theory — nothing "+
			"modal. The eigenmode cross-check is therefore against the worker's own numpy "+
			"implementation, written from the eigenvalue equation: a second implementation "+
			"in a second language, but not a third-party tool.")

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

	checkStatisticalOracle(r, client)

	// The RT60 comparison the PRD explicitly warns against is NOT made here.
	r.Reference("B6", "Statistical RT60 vs image-source RT60", "not compared", "not compared",
		"deliberately omitted: pyroomacoustics derives RT60 from a simulated impulse response "+
			"and Sabine/Eyring from a diffuse-field assumption. They disagree by design, most "+
			"visibly with unevenly distributed absorption — exactly the treated case. A tolerance "+
			"across that gap would measure nothing (ADR 0006). The exact cross-check above uses "+
			"pyroomacoustics' rt60_theory instead, which evaluates the same statistical model.")
}

// expectedSabineBiasPct is the uniform offset between pyroomacoustics and this
// core, arising solely from Sabine's constant: pyroomacoustics uses
// 24·ln(10)/c = 0.161114 while the PRD fixes the rounded 0.161.
//
// It is asserted as a prediction, not absorbed into a tolerance. A real
// disagreement would not be identical in every band of both formulas.
const expectedSabineBiasPct = 0.0707

// checkStatisticalOracle cross-checks Sabine and Eyring against
// pyroomacoustics. This is an EXACT comparison — both sides evaluate the same
// statistical model — and it closes the gap ADR 0006 named when it observed
// that the statistical core had no external oracle at all. See ADR 0013.
func checkStatisticalOracle(r *golden.Report, client oracle.Client) {
	res, err := stats.Compute(reference.Geometry(), reference.Untreated(), material.Catalog())
	if err != nil {
		r.Bool("B6", "statistical core computes", true, false)
		return
	}
	room := reference.Room()
	alpha := make([]float64, len(res.MeanAlpha))
	copy(alpha, res.MeanAlpha[:])

	ext, err := client.ValidateStatistical(context.Background(),
		room.Lx, room.Ly, room.Lz, room.SpeedOfSound(), alpha)
	if err != nil {
		var we *oracle.WorkerError
		reason := err.Error()
		if errors.As(err, &we) {
			reason = we.Code + ": " + we.Message
		}
		r.Reference("B6", "Sabine/Eyring vs pyroomacoustics", "an exact cross-check", "NOT RUN",
			"install pyroomacoustics to enable this check — "+reason)
		return
	}

	r.Reference("B6", "Oracle for the statistical cross-check", "pyroomacoustics", ext.Oracle,
		"pyroomacoustics' rt60_theory implements Sabine and Eyring — the same statistical "+
			"model as internal/stats — so this is a genuine 1:1 third-party check, not an "+
			"order-of-magnitude reference.")

	// Every band, both formulas, must sit at the predicted bias and nowhere else.
	worst := 0.0
	for i, b := range octave.Bands() {
		if i >= len(ext.Sabine) || i >= len(ext.Eyring) {
			break
		}
		for _, cmp := range []struct {
			ours, theirs float64
		}{
			{res.Sabine[b], ext.Sabine[i]},
			{res.Eyring[b], ext.Eyring[i]},
		} {
			dev := (cmp.theirs - cmp.ours) / cmp.ours * 100
			if d := math.Abs(dev - expectedSabineBiasPct); d > worst {
				worst = d
			}
		}
	}

	r.NumNote("B6", "Sabine/Eyring agree with pyroomacoustics, all 12 band-method pairs",
		0.0, worst, golden.Abs(0.002), "% residual",
		fmt.Sprintf("residual after removing the predicted %+.4f%% Sabine-constant bias "+
			"(pyroomacoustics uses 24·ln(10)/c = %.6f, the PRD fixes 0.161). What is left is "+
			"float noise: pyroomacoustics holds the room volume as float32 and derives wall "+
			"areas from polygon vertices, which floors the agreement at ~1e-6 relative. A real "+
			"disagreement would not be uniform across every band of both formulas.",
			expectedSabineBiasPct, ext.SabineConstant))

	r.NumNote("B6", "Worker's predicted Sabine-constant bias",
		expectedSabineBiasPct, ext.ExpectedBiasPct, golden.Abs(0.002), "%",
		"the worker derives the offset independently and the two agree")

	r.Bool("B6", "Statistical cross-check is labelled exact, not order-of-magnitude",
		true, ext.Comparability == "exact")
}
