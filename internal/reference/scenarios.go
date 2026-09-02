package reference

import (
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/stats"
)

// The treatment scenarios the PRD's golden checks are stated against. Each is
// expressed exactly as §B2 and §B3 describe it, so a reader can check the
// wording against the code without arithmetic.

// Untreated is the bare room: every surface on its default material.
func Untreated() stats.Plan { return stats.Plan{} }

// CarpetAndPanels is the PRD §B3 intermediate scenario: thin carpet on the
// floor plus 4.33 m² of 50 mm mineral wool — six 0.72 m² panels, 2.5 m² of them
// on the ceiling and 1.83 m² on a wall. The window is still bare glass.
func CarpetAndPanels() stats.Plan {
	return stats.Plan{
		Assignments: []stats.Assignment{
			{Surface: geom.Floor, MaterialID: "carpet_thin"},
			{Surface: geom.Ceiling, MaterialID: "mineralwool_panel_50", AreaM2: stats.Area(2.5)},
			{Surface: geom.WallC, MaterialID: "mineralwool_panel_50", AreaM2: stats.Area(1.83)},
		},
	}
}

// Optimal is the PRD §B2 optimal configuration: [CarpetAndPanels] with a medium
// curtain over the window.
//
// The PRD states RT_mid ≈ 0.448 s ±8% for this configuration; the computed
// value is 0.448027 s. That expectation was corrected from an originally stated
// ≈0.40 s, which this treatment cannot reach — the defect was in the document,
// not in this scenario or in the arithmetic. See ADR 0010.
func Optimal() stats.Plan {
	p := CarpetAndPanels()
	p.Assignments = append(p.Assignments,
		stats.Assignment{Surface: geom.Window, MaterialID: "curtain_medium"})
	return p
}
