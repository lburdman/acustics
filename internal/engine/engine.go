// Package engine defines the seam between "what to compute" and "who computes
// it" (ADR 0005).
//
// Everything in scope today is closed-form and runs in microseconds in-process.
// Everything deferred — image-source, ray tracing, FDTD — is iterative and
// lives in Python. If the HTTP handlers called stats and modal directly, the
// first heavy computation to arrive would force a rewrite of the handler layer
// at exactly the moment the system could least absorb it.
//
// Two properties make this a real seam rather than decoration:
//
//   - every type crossing it is plain, JSON-serialisable data, so what passes
//     in memory today can pass over a pipe tomorrow with no change to either
//     side;
//   - every method takes a context.Context, even though [Local] never blocks on
//     one. Retrofitting cancellation onto a synchronous interface is a breaking
//     change to every call site; carrying it from the start costs nothing.
//
// The wire contract is documented in py-worker/CONTRACT.md so a worker can be
// built against it independently.
package engine

import (
	"context"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/stats"
)

// CalcEngine computes acoustic results for a fully resolved request.
//
// Implementations must not mutate their arguments and must be safe for
// concurrent use.
type CalcEngine interface {
	Analyze(ctx context.Context, req AnalysisRequest) (AnalysisResponse, error)
	Compare(ctx context.Context, req CompareRequest) (CompareResponse, error)
	ModeField(ctx context.Context, req ModeFieldRequest) (ModeFieldResponse, error)
	Materials(ctx context.Context) (MaterialsResponse, error)
}

// AnalysisRequest is one room, its openings, its treatment and the modal
// ceiling. It is the PRD §5 AnalysisRequest.
type AnalysisRequest struct {
	Room       geom.Room       `json:"room"`
	Apertures  []geom.Aperture `json:"apertures,omitempty"`
	Plan       stats.Plan      `json:"plan"`
	FMaxHz     float64         `json:"fMaxHz,omitempty"`
	CatalogRaw []byte          `json:"-"` // optional external catalog override
}

// RT60Pair carries the same quantity computed both ways. They are never
// averaged: they are two models of the same physics and the difference between
// them is information (ADR 0006).
type RT60Pair struct {
	Sabine octave.Values `json:"sabine"`
	Eyring octave.Values `json:"eyring"`
}

// MidPair is RT_mid by both methods.
type MidPair struct {
	Sabine float64 `json:"sabine"`
	Eyring float64 `json:"eyring"`
}

// AnalysisResponse is the PRD §5 AnalysisResponse.
type AnalysisResponse struct {
	VolumeM3    float64 `json:"volumeM3"`
	TotalAreaM2 float64 `json:"totalAreaM2"`

	RT60  RT60Pair `json:"rt60"`
	RTMid MidPair  `json:"rtMid"`

	// SchroederHz is the boundary between the two regimes. Read the modal
	// results below it and the statistical results above it (ADR 0002).
	SchroederHz float64 `json:"schroederHz"`

	Modes      []modal.Mode     `json:"modes"`
	ModeCounts modal.Counts     `json:"modeCounts"`
	Overlaps   []modal.Overlap  `json:"overlaps"`
	Proportion modal.Proportion `json:"proportion"`

	// ModeDamping is parallel to Modes: entry i describes mode i. It is the one
	// quantity that depends on both regimes, and it is the only thing in this
	// response that treating the room changes about a mode — the frequencies and
	// the mode shapes above are fixed by the room's dimensions (ADR 0017).
	ModeDamping []damping.Mode `json:"modeDamping"`

	Surfaces  []geom.Surface          `json:"surfaces"`
	Breakdown []stats.SurfaceCoverage `json:"breakdown"`

	// Placements resolves each requested aperture to an explicit rectangle on
	// its wall, so a client can draw the openings without re-deriving the
	// default placement rule. It is presentation geometry and feeds nothing
	// above it.
	Placements []geom.Placement `json:"placements,omitempty"`

	CatalogVersion  string  `json:"catalogVersion"`
	SpeedOfSoundMps float64 `json:"speedOfSoundMps"`
	FMaxHz          float64 `json:"fMaxHz"`
}

// CompareRequest evaluates several named plans against one room.
type CompareRequest struct {
	Room       geom.Room          `json:"room"`
	Apertures  []geom.Aperture    `json:"apertures,omitempty"`
	Scenarios  []compare.Scenario `json:"scenarios"`
	CatalogRaw []byte             `json:"-"`
}

// CompareResponse is the comparison table.
type CompareResponse struct {
	Table compare.Table `json:"table"`
}

// ModeFieldRequest selects a mode, a cut plane and a grid.
type ModeFieldRequest struct {
	Room      geom.Room          `json:"room"`
	Apertures []geom.Aperture    `json:"apertures,omitempty"`
	Field     modal.FieldRequest `json:"field"`
}

// ModeFieldResponse is the sampled pressure grid.
type ModeFieldResponse struct {
	Field modal.Field `json:"field"`
}

// MaterialsResponse is the absorption catalog.
type MaterialsResponse struct {
	Version   string          `json:"version"`
	Materials []MaterialEntry `json:"materials"`
}

// MaterialEntry is one catalog row on the wire.
type MaterialEntry struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Alpha     octave.Values      `json:"alpha"`
	Category  material.Category  `json:"category"`
	AppliesTo material.AppliesTo `json:"appliesTo"`
}
