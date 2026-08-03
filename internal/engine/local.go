package engine

import (
	"bytes"
	"context"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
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

	// The only place the two regimes meet a second time. Eyring is the vector
	// used, not Sabine, for the same reason the Schröder frequency above uses
	// the Eyring mid: the two are never blended (ADR 0006), so one has to be
	// named, and this response already speaks of the boundary in Eyring's terms.
	modeDamping := make([]damping.Mode, 0, len(md.Modes))
	for _, m := range md.Modes {
		d, err := damping.For(m.FreqHz, st.Eyring)
		if err != nil {
			return AnalysisResponse{}, err
		}
		modeDamping = append(modeDamping, d)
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

// catalogFor returns the pinned catalog, or the pinned catalog with an override
// applied. The override never touches the seed (ADR 0004).
func catalogFor(raw []byte) (*material.Set, error) {
	if len(raw) == 0 {
		return material.Catalog(), nil
	}
	return material.LoadJSON(bytes.NewReader(raw))
}
