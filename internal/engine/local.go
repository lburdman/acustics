package engine

import (
	"bytes"
	"context"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/stats"
)

// Local computes everything in process, using the closed-form core.
//
// It holds no state, so the zero value works and it is trivially safe for
// concurrent use. Construct it with [NewLocal]: `Local{}` is ambiguous to the
// parser inside an if or for statement header.
type Local struct{}

// NewLocal returns the in-process engine.
func NewLocal() Local { return Local{} }

// Analyze runs both regimes for one room and plan.
//
// The two are computed separately and never blended (ADR 0002). The single
// coupling between them is directional and physical: the Schröder frequency
// depends on the statistical RT_mid, so the statistical result is computed
// first and handed to the modal analysis. Nothing flows back the other way.
func (Local) Analyze(ctx context.Context, req AnalysisRequest) (AnalysisResponse, error) {
	if err := ctx.Err(); err != nil {
		return AnalysisResponse{}, err
	}

	g, err := geom.New(req.Room, req.Apertures)
	if err != nil {
		return AnalysisResponse{}, err
	}
	cat, err := catalogFor(req.CatalogRaw)
	if err != nil {
		return AnalysisResponse{}, err
	}

	st, err := stats.Compute(g, req.Plan, cat)
	if err != nil {
		return AnalysisResponse{}, err
	}

	md, err := modal.Analyze(req.Room, modal.Options{
		FMaxHz: req.FMaxHz,
		RTMid:  st.EyringMid,
	})
	if err != nil {
		return AnalysisResponse{}, err
	}

	modeDamping, err := perModeDamping(g, st, cat, md.Modes)
	if err != nil {
		return AnalysisResponse{}, err
	}

	return AnalysisResponse{
		VolumeM3:    st.VolumeM3,
		TotalAreaM2: st.TotalAreaM2,
		RT60: RT60Pair{
			Sabine: st.Sabine,
			Eyring: st.Eyring,
		},
		RTMid: MidPair{
			Sabine: st.SabineMid,
			Eyring: st.EyringMid,
		},
		SchroederHz:     md.SchroederHz,
		Modes:           md.Modes,
		ModeCounts:      md.Counts,
		Overlaps:        md.Overlaps,
		Proportion:      md.Proportion,
		ModeDamping:     modeDamping,
		Surfaces:        g.Surfaces(),
		Breakdown:       st.Breakdown,
		Placements:      g.Placements(),
		CatalogVersion:  st.CatalogVersion,
		SpeedOfSoundMps: md.SpeedOfSoundMps,
		FMaxHz:          md.FMaxHz,
	}, nil
}

// Compare evaluates several plans against one room.
func (Local) Compare(ctx context.Context, req CompareRequest) (CompareResponse, error) {
	if err := ctx.Err(); err != nil {
		return CompareResponse{}, err
	}
	g, err := geom.New(req.Room, req.Apertures)
	if err != nil {
		return CompareResponse{}, err
	}
	cat, err := catalogFor(req.CatalogRaw)
	if err != nil {
		return CompareResponse{}, err
	}
	table, err := compare.Compare(g, req.Scenarios, cat)
	if err != nil {
		return CompareResponse{}, err
	}
	return CompareResponse{Table: table}, nil
}

// ModeField samples one mode's standing-wave pressure distribution.
func (Local) ModeField(ctx context.Context, req ModeFieldRequest) (ModeFieldResponse, error) {
	if err := ctx.Err(); err != nil {
		return ModeFieldResponse{}, err
	}
	// The apertures do not affect the pressure field — it depends only on the
	// room's dimensions — but they are still validated so that an impossible
	// room is rejected consistently across every endpoint.
	if _, err := geom.New(req.Room, req.Apertures); err != nil {
		return ModeFieldResponse{}, err
	}
	f, err := modal.PressureField(req.Room, req.Field)
	if err != nil {
		return ModeFieldResponse{}, err
	}
	return ModeFieldResponse{Field: f}, nil
}

// Materials returns the absorption catalog.
func (Local) Materials(ctx context.Context) (MaterialsResponse, error) {
	if err := ctx.Err(); err != nil {
		return MaterialsResponse{}, err
	}
	cat := material.Catalog()
	out := MaterialsResponse{Version: cat.Version()}
	for _, m := range cat.All() {
		out.Materials = append(out.Materials, MaterialEntry{
			ID:        m.ID,
			Name:      m.Name,
			Alpha:     m.Alpha,
			Category:  m.Category,
			AppliesTo: m.AppliesTo,
		})
	}
	return out, nil
}

// perModeDamping is the only place the two regimes meet a second time.
//
// Eyring is the vector used, not Sabine, for the same reason the Schröder
// frequency uses the Eyring mid: the two are never blended (ADR 0006), so one
// has to be named, and this response already speaks of the boundary in Eyring's
// terms.
//
// Which of the two routes a mode takes is decided by the request and by nothing
// else. A plan that says where nothing sits gets the band figure it has always
// got, bit for bit; a plan that positions even one patch gets every mode's
// damping from the overlap of the absorption with that mode's own pressure
// distribution. There is no blend and no threshold: the caller opts in by
// supplying the information the second route needs. See ADR 0021.
func perModeDamping(g geom.Geometry, st stats.Result, cat *material.Set, modes []modal.Mode) ([]damping.Mode, error) {
	positioned := false
	for _, p := range st.Breakdown {
		if p.Position != nil {
			positioned = true
			break
		}
	}

	out := make([]damping.Mode, 0, len(modes))
	if !positioned {
		for _, m := range modes {
			d, err := damping.For(m.FreqHz, st.Eyring)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		return out, nil
	}

	// One distribution per band, because alpha is per band and the geometry is
	// not. Building six is cheaper than rebuilding one per mode and keeps the
	// per-mode call a handful of sines.
	var byBand [octave.Count]damping.Distribution
	for _, b := range octave.Bands() {
		patches, err := absorbingPatches(g, st.Breakdown, cat, b)
		if err != nil {
			return nil, err
		}
		d, err := damping.NewDistribution(g.Room(), patches)
		if err != nil {
			return nil, err
		}
		byBand[b] = d
	}

	for _, m := range modes {
		b, _ := damping.BandFor(m.FreqHz)
		d, err := byBand[b].ForMode(m.NX, m.NY, m.NZ, m.FreqHz, st.Eyring)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// absorbingPatches turns the resolved statistical breakdown into rectangles on
// the six faces of the box, for one octave band.
//
// The one thing it has to do that stats did not is deal with openings. A DOOR or
// WINDOW surface is not a face of the room — its area was relocated out of a
// wall, and one DOOR surface can aggregate doors on several walls — so an
// opening's absorption is handed back to the wall or walls that host it, split
// in proportion to aperture area, and spread over that wall exactly as an
// unpositioned patch is.
//
// That keeps two properties. The six faces stay exactly tiled in the
// mode-weighted sense: every patch on a wall, including the fractions handed
// back from its openings, sums to the wall's GROSS area, so uniform absorption
// integrates to the whole face and the Sabine recovery holds for a room with
// openings as well as one without. And an aperture's position stays inert
// (ADR 0017): nothing below reads a placement's offset or sill, only which wall
// it is on and how large it is. The price is that an open door does not yet
// earn corner credit for being in a corner; a caller who wants that positions a
// patch there instead.
func absorbingPatches(g geom.Geometry, breakdown []stats.SurfaceCoverage, cat *material.Set, b octave.Band) ([]damping.Patch, error) {
	// Aperture area per opening surface, per host wall.
	hosts := map[geom.SurfaceID]map[geom.SurfaceID]float64{}
	totals := map[geom.SurfaceID]float64{}
	for _, p := range g.Placements() {
		surf, ok := p.Kind.Surface()
		if !ok {
			continue
		}
		if hosts[surf] == nil {
			hosts[surf] = map[geom.SurfaceID]float64{}
		}
		area := p.WidthM * p.HeightM
		hosts[surf][p.OnWall] += area
		totals[surf] += area
	}

	var out []damping.Patch
	for _, p := range breakdown {
		m, ok := cat.Get(p.MaterialID)
		if !ok {
			return nil, &stats.UnknownMaterialError{ID: p.MaterialID, Surface: p.Surface}
		}
		alpha := m.Alpha[b]

		share, isOpening := hosts[p.Surface]
		if !isOpening {
			out = append(out, damping.Patch{
				Surface: p.Surface, AreaM2: p.AreaM2, Alpha: alpha, Position: p.Position,
			})
			continue
		}
		total := totals[p.Surface]
		if total <= 0 {
			continue
		}
		// Canonical wall order, so the patch list is deterministic: a map's
		// iteration order is not, and this list feeds a float sum.
		for _, wall := range []geom.SurfaceID{geom.WallA, geom.WallB, geom.WallC, geom.WallD} {
			a, ok := share[wall]
			if !ok || a <= 0 {
				continue
			}
			out = append(out, damping.Patch{
				Surface: wall, AreaM2: p.AreaM2 * a / total, Alpha: alpha,
			})
		}
	}
	return out, nil
}

// catalogFor returns the pinned catalog, or the pinned catalog with an override
// applied. The override never touches the seed (ADR 0004).
func catalogFor(raw []byte) (*material.Set, error) {
	if len(raw) == 0 {
		return material.Catalog(), nil
	}
	return material.LoadJSON(bytes.NewReader(raw))
}
