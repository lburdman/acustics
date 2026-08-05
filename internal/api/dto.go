// Package api exposes the core over HTTP.
//
// The layer is deliberately thin and does exactly three things: decode and
// validate at the edge, call [engine.CalcEngine], and map typed core errors to
// status codes. All validation lives here rather than in the core (PRD §2.2),
// and the handlers never import stats, modal or compare directly — only the
// engine seam (ADR 0005), so a future out-of-process worker is a constructor
// swap.
package api

import (
	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/stats"
)

// ErrorBody is the error shape for every 4xx and 5xx response, per PRD §B7.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`

	// Detail carries machine-usable context — which surface overflowed, which
	// material is unknown — so a client can point at the offending field
	// instead of parsing the message.
	Detail map[string]any `json:"detail,omitempty"`
}

// AnalysisRequest is the PRD §5 request shape.
type AnalysisRequest struct {
	Room        geom.Room       `json:"room"`
	Apertures   []geom.Aperture `json:"apertures,omitempty"`
	Assignments []Assignment    `json:"assignments,omitempty"`

	// BaseMaterialID overrides the default material of the structural surfaces.
	// Openings keep their kind defaults — see ADR 0009.
	BaseMaterialID string `json:"baseMaterialId,omitempty"`

	// FMaxHz is the modal enumeration ceiling. Omitted means 300 Hz.
	FMaxHz float64 `json:"fMaxHz,omitempty"`
}

// Assignment is the PRD §5 SurfaceAssignment.
type Assignment struct {
	Surface    geom.SurfaceID `json:"surface"`
	MaterialID string         `json:"materialId"`
	AreaM2     *float64       `json:"areaM2,omitempty"`

	// Position is optional and says where on the surface the patch sits, as a
	// rectangle in that surface's own coordinates — the same four numbers, named
	// the same way, that already position an aperture. Omitting it is valid and
	// means what it always meant: spread the treatment over the surface.
	//
	// It moves no statistical figure. What it moves is the per-mode damping in
	// `modeDamping`, where absorption at a pressure antinode does far more than
	// the same absorption at a node (ADR 0021).
	Position *geom.Rect `json:"position,omitempty"`
}

func (a Assignment) toPlan() stats.Assignment {
	return stats.Assignment{
		Surface: a.Surface, MaterialID: a.MaterialID, AreaM2: a.AreaM2, Position: a.Position,
	}
}

// AnalysisResponse is the PRD §5 response shape.
type AnalysisResponse struct {
	VolumeM3    float64 `json:"volumeM3"`
	TotalAreaM2 float64 `json:"totalAreaM2"`

	RT60  RT60Pair `json:"rt60"`
	RTMid MidPair  `json:"rtMid"`

	// SchroederHz separates the two regimes: read the modal results below it
	// and the statistical results above it. They are never blended (ADR 0002).
	SchroederHz float64 `json:"schroederHz"`

	Modes      []modal.Mode     `json:"modes"`
	ModeCounts modal.Counts     `json:"modeCounts"`
	Overlaps   []modal.Overlap  `json:"overlaps"`
	Proportion modal.Proportion `json:"proportion"`

	// ModeDamping is parallel to Modes: entry i describes mode i. Treating the
	// room changes these figures and nothing else about a mode — not its
	// frequency, not its shape (ADR 0017).
	ModeDamping []damping.Mode `json:"modeDamping"`

	Surfaces  []geom.Surface          `json:"surfaces"`
	Breakdown []stats.SurfaceCoverage `json:"breakdown"`

	// Placements echoes each requested aperture as an explicit rectangle on its
	// wall, with the optional position fields resolved to the values the
	// defaults chose. Absent when the room has no apertures.
	Placements []geom.Placement `json:"placements,omitempty"`

	CatalogVersion  string  `json:"catalogVersion"`
	SpeedOfSoundMps float64 `json:"speedOfSoundMps"`
	FMaxHz          float64 `json:"fMaxHz"`
}

// RT60Pair is the same decay computed both ways.
type RT60Pair struct {
	Sabine octave.Values `json:"sabine"`
	Eyring octave.Values `json:"eyring"`
}

// MidPair is RT_mid by both methods.
type MidPair struct {
	Sabine float64 `json:"sabine"`
	Eyring float64 `json:"eyring"`
}

// CompareRequest asks for several named plans over one room.
type CompareRequest struct {
	Room      geom.Room       `json:"room"`
	Apertures []geom.Aperture `json:"apertures,omitempty"`
	Scenarios []ScenarioDTO   `json:"scenarios"`
}

// ScenarioDTO is one named treatment.
type ScenarioDTO struct {
	Name           string       `json:"name"`
	Assignments    []Assignment `json:"assignments,omitempty"`
	BaseMaterialID string       `json:"baseMaterialId,omitempty"`
}

func (s ScenarioDTO) toScenario() compare.Scenario {
	plan := stats.Plan{BaseMaterialID: s.BaseMaterialID}
	for _, a := range s.Assignments {
		plan.Assignments = append(plan.Assignments, a.toPlan())
	}
	return compare.Scenario{Name: s.Name, Plan: plan}
}

// CompareResponse is the comparison table.
type CompareResponse struct {
	VolumeM3       float64       `json:"volumeM3"`
	TotalAreaM2    float64       `json:"totalAreaM2"`
	CatalogVersion string        `json:"catalogVersion"`
	Rows           []compare.Row `json:"rows"`
}

// ModeFieldResponse is the sampled pressure grid.
type ModeFieldResponse struct {
	NX int `json:"nx"`
	NY int `json:"ny"`
	NZ int `json:"nz"`

	FreqHz  float64    `json:"freqHz"`
	Type    modal.Type `json:"type"`
	PlaneZM float64    `json:"planeZM"`

	GridW int `json:"gridW"`
	GridH int `json:"gridH"`

	// Values is indexed [y][x], unscaled, in [-1, 1].
	Values [][]float64 `json:"values"`

	MinValue float64 `json:"minValue"`
	MaxValue float64 `json:"maxValue"`

	// OnNodalPlane means the requested cut lands on a node of this mode, so the
	// field is legitimately flat zero. Request another plane to see structure.
	// This is correct physics, not an error (ADR 0012).
	OnNodalPlane bool `json:"onNodalPlane"`
}

// MaterialsResponse is the absorption catalog.
type MaterialsResponse struct {
	Version   string        `json:"version"`
	BandsHz   []float64     `json:"bandsHz"`
	Materials []MaterialDTO `json:"materials"`
}

// MaterialDTO is one catalog row. Alpha is a slice rather than an array so that
// a client decoding this type sees its length explicitly.
//
// Category and AppliesTo are the taxonomy a client filters on: what kind of
// object this is, and which surface classes it may be assigned to. Neither
// affects any computed figure (ADR 0019).
type MaterialDTO struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Alpha     []float64 `json:"alpha"`
	Category  string    `json:"category"`
	AppliesTo string    `json:"appliesTo"`
}
