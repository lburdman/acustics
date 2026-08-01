// Package stats implements the statistical regime: reverberation time per
// octave band by Sabine and by Eyring-Norris.
//
// Both formulas assume a diffuse field, so their results are meaningful above
// the Schröder frequency and increasingly notional below it (ADR 0002). The
// package computes them; deciding where to trust them is the caller's job, and
// `schroederHz` is reported alongside so the caller can.
//
// Air absorption (the 4mV term) is deliberately omitted — a declared physical
// assumption of the PRD, marginal for a room this size. If it is ever added it
// belongs as a separate additive term, never folded into the surface α values.
package stats

import (
	"math"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
)

// sabineCoefficient is the 0.161 in RT60 = 0.161·V/A, the SI form of Sabine's
// constant (55.3/c with c ≈ 343 m/s).
const sabineCoefficient = 0.161

// maxMeanAlpha caps ᾱ so Eyring's ln(1−ᾱ) cannot reach ln(0). PRD §B2.
const maxMeanAlpha = 0.99

// Assignment places a material on some or all of one surface.
type Assignment struct {
	Surface    geom.SurfaceID `json:"surface"`
	MaterialID string         `json:"materialId"`

	// AreaM2 is the treated area. Nil means the entire surface. See ADR 0009
	// for why nil is "all of it" rather than "whatever is left".
	AreaM2 *float64 `json:"areaM2,omitempty"`
}

// Area is a convenience constructor for the optional assignment area.
func Area(a float64) *float64 { return &a }

// Plan is a complete treatment of a room.
type Plan struct {
	Assignments []Assignment `json:"assignments"`

	// BaseMaterialID overrides the default material of the structural surfaces
	// (floor, ceiling, walls). Openings keep their kind defaults — see ADR 0009.
	// Empty means use the default table.
	BaseMaterialID string `json:"baseMaterialId,omitempty"`
}

// SurfaceCoverage is one resolved patch: a material on an area of a surface.
type SurfaceCoverage struct {
	Surface    geom.SurfaceID `json:"surface"`
	MaterialID string         `json:"materialId"`
	AreaM2     float64        `json:"areaM2"`
}

// Result is the statistical answer for one room and plan.
type Result struct {
	VolumeM3    float64 `json:"volumeM3"`
	TotalAreaM2 float64 `json:"totalAreaM2"`

	// AbsorptionArea is A(f) = Σ Sᵢ·αᵢ(f), in sabins (m²).
	AbsorptionArea octave.Values `json:"absorptionAreaM2"`
	// MeanAlpha is ᾱ(f) = A(f)/S_total, after clamping.
	MeanAlpha octave.Values `json:"meanAlpha"`

	Sabine octave.Values `json:"sabine"`
	Eyring octave.Values `json:"eyring"`

	SabineMid float64 `json:"sabineMid"`
	EyringMid float64 `json:"eyringMid"`

	// Breakdown is every resolved patch, in surface order. Its areas always sum
	// to TotalAreaM2.
	Breakdown []SurfaceCoverage `json:"breakdown"`

	// CatalogVersion identifies the α values these numbers came from. Without
	// it a stored result cannot be reproduced (ADR 0004).
	CatalogVersion string `json:"catalogVersion"`
}

// defaultMaterial is the PRD §B2 table: what an untreated surface is made of.
var defaultMaterial = map[geom.SurfaceID]string{
	geom.Floor:   "concrete_painted",
	geom.Ceiling: "concrete_painted",
	geom.WallA:   "concrete_painted",
	geom.WallB:   "concrete_painted",
	geom.WallC:   "concrete_painted",
	geom.WallD:   "concrete_painted",
	geom.Door:    "door_wood",
	geom.Window:  "glass_single",
}

// DefaultMaterialFor returns the default material id of a surface.
func DefaultMaterialFor(id geom.SurfaceID) (string, bool) {
	m, ok := defaultMaterial[id]
	return m, ok
}

// Compute resolves the plan against the geometry and returns RT60 by both
// methods.
//
// The order of operations matters and is fixed: resolve every surface into
// material patches first, verify that those patches exactly tile the room, and
// only then evaluate the formulas. An arithmetic result computed over a
// mis-tiled room looks entirely plausible and is wrong.
func Compute(g geom.Geometry, plan Plan, cat *material.Set) (Result, error) {
	breakdown, err := resolve(g, plan, cat)
	if err != nil {
		return Result{}, err
	}

	res := Result{
		VolumeM3:       g.Volume(),
		TotalAreaM2:    g.TotalArea(),
		Breakdown:      breakdown,
		CatalogVersion: cat.Version(),
	}

	for _, patch := range breakdown {
		m, ok := cat.Get(patch.MaterialID)
		if !ok {
			return Result{}, &UnknownMaterialError{ID: patch.MaterialID, Surface: patch.Surface}
		}
		for _, b := range octave.Bands() {
			res.AbsorptionArea[b] += patch.AreaM2 * m.Alpha[b]
		}
	}

	for _, b := range octave.Bands() {
		a := res.AbsorptionArea[b]
		if a <= 0 {
			return Result{}, &NoAbsorptionError{Band: b}
		}

		// Sabine: RT60 = 0.161·V/A.
		res.Sabine[b] = sabineCoefficient * res.VolumeM3 / a

		// Eyring-Norris: RT60 = 0.161·V / (−S·ln(1−ᾱ)).
		abar := math.Min(a/res.TotalAreaM2, maxMeanAlpha)
		res.MeanAlpha[b] = abar
		res.Eyring[b] = sabineCoefficient * res.VolumeM3 / (-res.TotalAreaM2 * math.Log(1-abar))
	}

	res.SabineMid = res.Sabine.Mid()
	res.EyringMid = res.Eyring.Mid()
	return res, nil
}

// resolve turns a plan into the list of material patches that tile the room.
func resolve(g geom.Geometry, plan Plan, cat *material.Set) ([]SurfaceCoverage, error) {
	if plan.BaseMaterialID != "" {
		if _, ok := cat.Get(plan.BaseMaterialID); !ok {
			return nil, &UnknownMaterialError{ID: plan.BaseMaterialID}
		}
	}

	// Group assignments by surface, validating each as we go.
	assigned := map[geom.SurfaceID][]SurfaceCoverage{}
	for i, a := range plan.Assignments {
		surfaceArea, exists := g.SurfaceArea(a.Surface)
		if !exists {
			return nil, &UnknownSurfaceError{Surface: a.Surface, Index: i}
		}
		if _, ok := cat.Get(a.MaterialID); !ok {
			return nil, &UnknownMaterialError{ID: a.MaterialID, Surface: a.Surface}
		}

		area := surfaceArea // nil AreaM2 means the whole surface
		if a.AreaM2 != nil {
			area = *a.AreaM2
			if math.IsNaN(area) || math.IsInf(area, 0) || area < 0 {
				return nil, &AssignmentError{
					Index:   i,
					Surface: a.Surface,
					Reason:  "areaM2 must be a non-negative finite number",
				}
			}
		}
		if area == 0 {
			continue // a zero-area assignment is a no-op, not an error
		}
		assigned[a.Surface] = append(assigned[a.Surface], SurfaceCoverage{
			Surface: a.Surface, MaterialID: a.MaterialID, AreaM2: area,
		})
	}

	var out []SurfaceCoverage
	for _, s := range g.Surfaces() {
		patches := assigned[s.ID]

		treated := 0.0
		for _, p := range patches {
			treated += p.AreaM2
		}
		// Tolerate float noise from areas the caller derived arithmetically,
		// but reject any real over-subscription.
		if treated > s.AreaM2+1e-9 {
			return nil, &SurfaceOverflowError{
				Surface: s.ID, AssignedM2: treated, AvailableM2: s.AreaM2,
			}
		}
		out = append(out, patches...)

		remainder := s.AreaM2 - treated
		if remainder <= 1e-9 {
			continue
		}
		base, err := baseMaterialFor(s.ID, plan.BaseMaterialID)
		if err != nil {
			return nil, err
		}
		if _, ok := cat.Get(base); !ok {
			return nil, &UnknownMaterialError{ID: base, Surface: s.ID}
		}
		out = append(out, SurfaceCoverage{Surface: s.ID, MaterialID: base, AreaM2: remainder})
	}
	return out, nil
}

// baseMaterialFor returns the material an untreated remainder of this surface
// takes.
//
// A request-level base material replaces the default for the structural
// surfaces only. Letting it also capture the door and the window would turn a
// wooden door into whatever the walls are made of without the caller ever
// naming it — see ADR 0009.
func baseMaterialFor(id geom.SurfaceID, requested string) (string, error) {
	if requested != "" && id != geom.Door && id != geom.Window {
		return requested, nil
	}
	m, ok := defaultMaterial[id]
	if !ok {
		return "", &UnknownSurfaceError{Surface: id}
	}
	return m, nil
}
