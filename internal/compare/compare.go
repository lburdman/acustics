// Package compare evaluates several treatment scenarios against one room and
// tabulates the result.
//
// It is deliberately a thin layer over [stats.Compute]. The comparator's job is
// to tabulate, not to calculate: if it grew its own arithmetic the table and the
// single-scenario endpoint could disagree about the same room, which is exactly
// the kind of divergence nobody notices until the numbers are already in a
// report. The tests assert row-for-row equality with the standalone computation.
package compare

import (
	"fmt"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/stats"
)

// Scenario is one named treatment of the shared room.
type Scenario struct {
	Name string     `json:"name"`
	Plan stats.Plan `json:"plan"`
}

// Row is one scenario's reverberation times.
type Row struct {
	Scenario string `json:"scenario"`

	Sabine octave.Values `json:"sabine"`
	Eyring octave.Values `json:"eyring"`

	SabineMid float64 `json:"sabineMid"`
	EyringMid float64 `json:"eyringMid"`

	// Breakdown is how the scenario tiled the room, so a reader can see what
	// produced the row without re-deriving it.
	Breakdown []stats.SurfaceCoverage `json:"breakdown,omitempty"`
}

// Table is the comparison of every scenario over one room.
type Table struct {
	// The geometry is shared by every row, so it is stated once rather than
	// repeated — and it is computed once, which is the point of comparing in a
	// batch rather than scenario by scenario.
	VolumeM3    float64 `json:"volumeM3"`
	TotalAreaM2 float64 `json:"totalAreaM2"`

	CatalogVersion string `json:"catalogVersion"`
	Rows           []Row  `json:"rows"`
}

// Compare evaluates every scenario against g and returns the table. Rows come
// back in request order, so a caller can zip them against its own list.
func Compare(g geom.Geometry, scenarios []Scenario, cat *material.Set) (Table, error) {
	table := Table{
		VolumeM3:       g.Volume(),
		TotalAreaM2:    g.TotalArea(),
		CatalogVersion: cat.Version(),
		Rows:           make([]Row, 0, len(scenarios)),
	}

	for i, sc := range scenarios {
		res, err := stats.Compute(g, sc.Plan, cat)
		if err != nil {
			return Table{}, &ScenarioError{Index: i, Name: sc.Name, Err: err}
		}
		name := sc.Name
		if name == "" {
			name = fmt.Sprintf("scenario %d", i+1)
		}
		table.Rows = append(table.Rows, Row{
			Scenario:  name,
			Sabine:    res.Sabine,
			Eyring:    res.Eyring,
			SabineMid: res.SabineMid,
			EyringMid: res.EyringMid,
			Breakdown: res.Breakdown,
		})
	}
	return table, nil
}

// ScenarioError reports which scenario failed, and why.
//
// In a table of ten configurations the underlying message alone — "unknown
// material" — does not tell the caller which row to fix, so the name and index
// travel with it. The cause stays unwrappable via errors.As.
type ScenarioError struct {
	Index int
	Name  string
	Err   error
}

func (e *ScenarioError) Error() string {
	name := e.Name
	if name == "" {
		name = fmt.Sprintf("scenario %d", e.Index+1)
	}
	return fmt.Sprintf("scenario %d (%q): %v", e.Index, name, e.Err)
}

func (e *ScenarioError) Unwrap() error { return e.Err }
