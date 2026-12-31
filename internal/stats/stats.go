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
	"fmt"
	"math"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
)

// sabineCoefficient returns the k in RT60 = k·V/A.
//
// Sabine's constant is 24·ln(10)/c ≈ 55.262/c, which at the default c = 343 m/s
// is 0.161114. The conventional textbook rounding to 0.161 — which the PRD
// fixes — is 0.0707% low in every band; this package uses the exact form.
//
// Deriving it from c rather than hard-coding a number has a second effect worth
// stating: the speed of sound is temperature-dependent, so reverberation time
// now responds to temperature too. With a fixed constant, supplying a
// temperature moved the modal frequencies but left RT60 untouched, which is not
// physical — warmer air both raises the eigenfrequencies and shortens the decay.
// See ADR 0015.
func sabineCoefficient(speedOfSoundMps float64) float64 {
	return 24 * math.Ln10 / speedOfSoundMps
}

// maxMeanAlpha caps ᾱ so Eyring's ln(1−ᾱ) cannot reach ln(0). PRD §B2.
const maxMeanAlpha = 0.99

// positionAreaToleranceM2 is how far an explicit areaM2 may exceed the area of
// the position rectangle it comes with. ADR 0021 lets the two differ in their
// last digits through rounding, and no further: the modal layer weighs a patch
// by areaM2 over the rectangle's area, so a larger excess would raise its α.
const positionAreaToleranceM2 = 5e-4

// Assignment places a material on some or all of one surface.
type Assignment struct {
	Surface    geom.SurfaceID `json:"surface"`
	MaterialID string         `json:"materialId"`

	// AreaM2 is the treated area. Nil means the entire surface, or — when
	// Position is set — the positioned rectangle's own area. See ADR 0009 for
	// why nil is "all of it" rather than "whatever is left".
	AreaM2 *float64 `json:"areaM2,omitempty"`

	// Position is where on the surface the patch sits, as a rectangle in that
	// surface's own coordinates. It is OPTIONAL, and omitting it means exactly
	// what it has always meant: the treatment is spread over the surface.
	//
	// It takes no part in the statistical result — Sabine and Eyring see area
	// times alpha and nothing else, which is what makes adding this field
	// strictly additive at the seam and leaves every existing figure unmoved.
	// What it feeds is the modal damping, where a panel at a pressure antinode
	// absorbs far more than the same panel at a node (ADR 0021).
	//
	// It may only be given for the six structural surfaces. An opening is not a
	// face of the room and DOOR aggregates every door the room has, so a
	// rectangle "on the DOOR surface" names nothing; an opening is already
	// positioned by its own aperture.
	Position *geom.Rect `json:"position,omitempty"`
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

	// Position echoes the assignment's rectangle when it carried one, so the
	// breakdown stays a complete description of what was resolved. It is nil for
	// an untreated remainder, which by definition is whatever the positioned
	// patches left over and has no rectangle of its own.
	Position *geom.Rect `json:"position,omitempty"`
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

	// SpeedOfSoundMps and SabineCoefficient are reported so a stored result
	// carries everything needed to re-derive it: k = 24·ln(10)/c depends on the
	// room's temperature, so the two travel together (ADR 0015).
	SpeedOfSoundMps   float64 `json:"speedOfSoundMps"`
	SabineCoefficient float64 `json:"sabineCoefficient"`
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
//
// A successful Result holds only finite numbers greater than zero for the volume,
// the areas and the reverberation times; otherwise the error is a
// [NotComputableError].
func Compute(g geom.Geometry, plan Plan, cat *material.Set) (Result, error) {
	// Checked before the plan is resolved: on an overflowed or underflowed room
	// resolve drops or distorts surfaces, and whatever it then reports would
	// blame the plan for a fault in the dimensions.
	if err := computable("volume", g.Volume()); err != nil {
		return Result{}, err
	}
	if err := computable("total area", g.TotalArea()); err != nil {
		return Result{}, err
	}

	breakdown, err := resolve(g, plan, cat)
	if err != nil {
		return Result{}, err
	}

	k := sabineCoefficient(g.SpeedOfSound())

	res := Result{
		VolumeM3:          g.Volume(),
		TotalAreaM2:       g.TotalArea(),
		Breakdown:         breakdown,
		CatalogVersion:    cat.Version(),
		SpeedOfSoundMps:   g.SpeedOfSound(),
		SabineCoefficient: k,
	}

	// Whether any patch absorbs in each band, read from α itself: the sum cannot
	// say, because a positive area times a positive α can round to zero.
	var absorbs [len(res.AbsorptionArea)]bool
	for _, patch := range breakdown {
		m, ok := cat.Get(patch.MaterialID)
		if !ok {
			return Result{}, &UnknownMaterialError{ID: patch.MaterialID, Surface: patch.Surface}
		}
		for _, b := range octave.Bands() {
			res.AbsorptionArea[b] += patch.AreaM2 * m.Alpha[b]
			absorbs[b] = absorbs[b] || m.Alpha[b] > 0
		}
	}

	for _, b := range octave.Bands() {
		a := res.AbsorptionArea[b]
		// Zero absorption is a property of the materials only if there are
		// patches to carry them and none of those absorbs. resolve discards
		// surfaces within its area tolerance, so a minute enough room is left
		// with no patch at all.
		if len(breakdown) > 0 && !absorbs[b] {
			return Result{}, &NoAbsorptionError{Band: b}
		}
		if err := computable("absorption area at "+b.String()+" Hz", a); err != nil {
			return Result{}, err
		}

		// Sabine: RT60 = k·V/A.
		res.Sabine[b] = k * res.VolumeM3 / a
		if err := computable("Sabine RT60 at "+b.String()+" Hz", res.Sabine[b]); err != nil {
			return Result{}, err
		}

		// Eyring-Norris: RT60 = k·V / (−S·ln(1−ᾱ)).
		abar := math.Min(a/res.TotalAreaM2, maxMeanAlpha)
		res.MeanAlpha[b] = abar
		res.Eyring[b] = k * res.VolumeM3 / (-res.TotalAreaM2 * math.Log(1-abar))
		if err := computable("Eyring RT60 at "+b.String()+" Hz", res.Eyring[b]); err != nil {
			return Result{}, err
		}
	}

	// The mids are sums, so they can overflow although every band is finite.
	res.SabineMid = res.Sabine.Mid()
	if err := computable("mid-band Sabine RT60", res.SabineMid); err != nil {
		return Result{}, err
	}
	res.EyringMid = res.Eyring.Mid()
	if err := computable("mid-band Eyring RT60", res.EyringMid); err != nil {
		return Result{}, err
	}
	return res, nil
}

// computable returns a [NotComputableError] unless v is a finite number greater
// than zero.
func computable(quantity string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return &NotComputableError{Quantity: quantity, Value: v}
	}
	return nil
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
		// The surface exists but has nothing to treat, so every path below would
		// resolve this assignment to zero area and drop it. See
		// ZeroAreaSurfaceError for why that is refused rather than absorbed.
		if surfaceArea <= 0 {
			return nil, &ZeroAreaSurfaceError{Surface: a.Surface, Index: i}
		}

		if err := validatePosition(g.Room(), a, i); err != nil {
			return nil, err
		}

		// nil AreaM2 means the whole surface — or, when the assignment says
		// where it sits, the area of the rectangle it named. A caller who has
		// drawn a rectangle has already stated the area twice over, and making
		// them repeat it is how the two drift apart.
		area := surfaceArea
		switch {
		case a.AreaM2 != nil:
			area = *a.AreaM2
			if math.IsNaN(area) || math.IsInf(area, 0) || area < 0 {
				return nil, &AssignmentError{
					Index:   i,
					Surface: a.Surface,
					Reason:  "areaM2 must be a non-negative finite number",
				}
			}
			// Less than the rectangle is a legitimate statement; more cannot
			// fit inside it.
			if a.Position != nil && area > a.Position.AreaM2()+positionAreaToleranceM2 {
				return nil, &AssignmentError{
					Index:   i,
					Surface: a.Surface,
					Reason: fmt.Sprintf("areaM2 is %.4f m² but its position rectangle holds only %.4f m²",
						area, a.Position.AreaM2()),
				}
			}
		case a.Position != nil:
			area = a.Position.AreaM2()
		}
		if area == 0 {
			continue // a zero-area assignment is a no-op, not an error
		}
		assigned[a.Surface] = append(assigned[a.Surface], SurfaceCoverage{
			Surface: a.Surface, MaterialID: a.MaterialID, AreaM2: area,
			Position: a.Position,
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

// validatePosition checks an assignment's optional rectangle against the surface
// it names.
//
// It is checked here, at the edge of the calculation, rather than where the
// rectangle is eventually integrated: a position that hangs off its wall is a
// client mistake and deserves the 400 that every other malformed assignment
// gets, not a strange number in one mode's damping.
func validatePosition(r geom.Room, a Assignment, index int) error {
	if a.Position == nil {
		return nil
	}
	f, err := r.Frame(a.Surface)
	if err != nil {
		return &AssignmentError{
			Index:   index,
			Surface: a.Surface,
			Reason:  "position may only be given for a floor, a ceiling or a wall: an opening is positioned by its own aperture",
		}
	}
	if !a.Position.Valid() {
		return &AssignmentError{
			Index:   index,
			Surface: a.Surface,
			Reason:  "position must have finite non-negative offsets and a strictly positive width and height",
		}
	}
	if !f.Contains(*a.Position) {
		return &AssignmentError{
			Index:   index,
			Surface: a.Surface,
			Reason: fmt.Sprintf("position runs to %.4f x %.4f m on a surface that is %.4f x %.4f m",
				a.Position.OffsetM+a.Position.WidthM, a.Position.SillM+a.Position.HeightM,
				f.USpanM, f.VSpanM),
		}
	}
	return nil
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
