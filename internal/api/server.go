package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/engine"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/stats"
)

// MaxBodyBytes bounds a request body. The largest legitimate request is a
// comparison of a few dozen scenarios, which is a few kilobytes; a megabyte is
// generous and still refuses a body designed to exhaust memory.
const MaxBodyBytes = 1 << 20

// MaxFMaxHz is the highest enumeration ceiling a request may ask for. 20 kHz is
// the top of human hearing, so a modal analysis above it is not a meaningful
// acoustic question, and rejecting it here costs one float comparison.
//
// It is the cheapest of the guards and not the load-bearing one. The mode count
// depends on the room's volume as much as on the ceiling, so a large enough room
// under this limit still enumerates too much; [modal.MaxModes] is what actually
// bounds the work.
const MaxFMaxHz = 20000.0

// MaxScenarios is the most scenarios one comparison may hold. It is far beyond
// any table a person reads, so rejecting a longer list here costs one integer
// comparison.
//
// [MaxBodyBytes] does not bound this by itself. A scenario can be `{}`, so a
// body under that limit holds hundreds of thousands of them, and each one costs
// a computation and a response row of per-band figures and a breakdown.
const MaxScenarios = 1000

// Server routes HTTP requests to a [engine.CalcEngine].
type Server struct {
	engine engine.CalcEngine
	mux    *http.ServeMux
}

// route pairs a method-qualified pattern with the handler that serves it.
type route struct {
	pattern string
	handler func(*Server) http.HandlerFunc
}

// routeTable is the single list of routes. NewServer registers from it and
// [Routes] reports it, so the two cannot diverge. Method-qualified patterns give
// a 405 rather than a 404 for the wrong verb.
var routeTable = []route{
	{"POST /api/analyze", func(s *Server) http.HandlerFunc { return s.handleAnalyze }},
	{"POST /api/compare", func(s *Server) http.HandlerFunc { return s.handleCompare }},
	{"GET /api/materials", func(s *Server) http.HandlerFunc { return s.handleMaterials }},
	{"GET /api/mode-field", func(s *Server) http.HandlerFunc { return s.handleModeField }},
	{"GET /healthz", func(s *Server) http.HandlerFunc { return s.handleHealth }},
}

// Routes returns the method-qualified pattern of every route the server
// registers, such as "POST /api/analyze".
func Routes() []string {
	out := make([]string, 0, len(routeTable))
	for _, r := range routeTable {
		out = append(out, r.pattern)
	}
	return out
}

// NewServer wires the routes onto calc.
func NewServer(calc engine.CalcEngine) *Server {
	s := &Server{engine: calc, mux: http.NewServeMux()}
	for _, r := range routeTable {
		s.mux.HandleFunc(r.pattern, r.handler(s))
	}
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// Handler returns the server as an http.Handler.
func (s *Server) Handler() http.Handler { return s }

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req AnalysisRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := validateFMax(req.FMaxHz); err != nil {
		writeError(w, err)
		return
	}

	plan := stats.Plan{BaseMaterialID: req.BaseMaterialID}
	for _, a := range req.Assignments {
		plan.Assignments = append(plan.Assignments, a.toPlan())
	}

	res, err := s.engine.Analyze(r.Context(), engine.AnalysisRequest{
		Room:      req.Room,
		Apertures: req.Apertures,
		Plan:      plan,
		FMaxHz:    req.FMaxHz,
	})
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, AnalysisResponse{
		VolumeM3:        res.VolumeM3,
		TotalAreaM2:     res.TotalAreaM2,
		RT60:            RT60Pair{Sabine: res.RT60.Sabine, Eyring: res.RT60.Eyring},
		RTMid:           MidPair{Sabine: res.RTMid.Sabine, Eyring: res.RTMid.Eyring},
		SchroederHz:     res.SchroederHz,
		Modes:           res.Modes,
		ModeCounts:      res.ModeCounts,
		Overlaps:        res.Overlaps,
		Proportion:      res.Proportion,
		ModeDamping:     res.ModeDamping,
		Surfaces:        res.Surfaces,
		Breakdown:       res.Breakdown,
		Placements:      res.Placements,
		CatalogVersion:  res.CatalogVersion,
		SpeedOfSoundMps: res.SpeedOfSoundMps,
		FMaxHz:          res.FMaxHz,
	})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	var req CompareRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.Scenarios) == 0 {
		writeError(w, badRequest(CodeNoScenarios,
			"at least one scenario is required; comparing nothing has no meaning", nil))
		return
	}
	if n := len(req.Scenarios); n > MaxScenarios {
		writeError(w, badRequest(CodeTooManyScenarios,
			fmt.Sprintf("a comparison may hold at most %d scenarios, got %d", MaxScenarios, n),
			map[string]any{"count": n, "limit": MaxScenarios}))
		return
	}

	scenarios := make([]compare.Scenario, 0, len(req.Scenarios))
	for _, s := range req.Scenarios {
		scenarios = append(scenarios, s.toScenario())
	}

	res, err := s.engine.Compare(r.Context(), engine.CompareRequest{
		Room:      req.Room,
		Apertures: req.Apertures,
		Scenarios: scenarios,
	})
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, CompareResponse{
		VolumeM3:       res.Table.VolumeM3,
		TotalAreaM2:    res.Table.TotalAreaM2,
		CatalogVersion: res.Table.CatalogVersion,
		Rows:           res.Table.Rows,
	})
}

func (s *Server) handleMaterials(w http.ResponseWriter, r *http.Request) {
	res, err := s.engine.Materials(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}

	bands := make([]float64, 0, octave.Count)
	for _, b := range octave.Bands() {
		bands = append(bands, b.Hz())
	}

	out := MaterialsResponse{Version: res.Version, BandsHz: bands}
	for _, m := range res.Materials {
		alpha := make([]float64, octave.Count)
		copy(alpha, m.Alpha[:])
		out.Materials = append(out.Materials, MaterialDTO{
			ID:        m.ID,
			Name:      m.Name,
			Alpha:     alpha,
			Category:  string(m.Category),
			AppliesTo: string(m.AppliesTo),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleModeField(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	room := geom.Room{}
	var err error
	if room.Lx, err = queryFloat(q, "lx", 3.0); err != nil {
		writeError(w, err)
		return
	}
	if room.Ly, err = queryFloat(q, "ly", 2.7); err != nil {
		writeError(w, err)
		return
	}
	if room.Lz, err = queryFloat(q, "lz", 2.63); err != nil {
		writeError(w, err)
		return
	}

	field := modal.FieldRequest{}
	for _, spec := range []struct {
		name string
		dst  *int
	}{{"nx", &field.NX}, {"ny", &field.NY}, {"nz", &field.NZ}} {
		if *spec.dst, err = queryInt(q, spec.name, 0); err != nil {
			writeError(w, err)
			return
		}
	}
	if field.GridW, err = queryInt(q, "gridW", 0); err != nil {
		writeError(w, err)
		return
	}
	if field.GridH, err = queryInt(q, "gridH", 0); err != nil {
		writeError(w, err)
		return
	}
	// "plane" is the PRD's name for the cut height; absent or empty means Lz/2.
	// An explicit 0 is a real height, so the default cannot be a zero value.
	if q.Get("plane") != "" {
		z, err := queryFloat(q, "plane", 0)
		if err != nil {
			writeError(w, err)
			return
		}
		field.PlaneZM = modal.Plane(z)
	}

	if err := validateFieldRequest(room, field); err != nil {
		writeError(w, err)
		return
	}

	res, err := s.engine.ModeField(r.Context(), engine.ModeFieldRequest{Room: room, Field: field})
	if err != nil {
		writeError(w, err)
		return
	}

	f := res.Field
	writeJSON(w, http.StatusOK, ModeFieldResponse{
		NX: f.NX, NY: f.NY, NZ: f.NZ,
		FreqHz: f.FreqHz, Type: f.Type, PlaneZM: f.PlaneZM,
		GridW: f.GridW, GridH: f.GridH,
		Values:   f.Values,
		MinValue: f.MinValue, MaxValue: f.MaxValue,
		OnNodalPlane: f.OnNodalPlane,
	})
}

// --- edge validation -------------------------------------------------------
//
// The core rejects these too, but doing it here lets each case carry its own
// code and status, which the PRD's error table requires and a generic mapping
// of core errors could not produce.

func validateFMax(fMaxHz float64) error {
	if fMaxHz == 0 {
		return nil // omitted: the core default applies
	}
	if math.IsNaN(fMaxHz) || math.IsInf(fMaxHz, 0) || fMaxHz <= 0 {
		return badRequest(CodeInvalidFMax,
			fmt.Sprintf("fMaxHz must be a positive finite frequency, got %v", fMaxHz),
			map[string]any{"fMaxHz": fMaxHz})
	}
	if fMaxHz > MaxFMaxHz {
		return badRequest(CodeInvalidFMax,
			fmt.Sprintf("fMaxHz must not exceed %v Hz, the top of human hearing, got %v", MaxFMaxHz, fMaxHz),
			map[string]any{"fMaxHz": fMaxHz, "limitHz": MaxFMaxHz})
	}
	return nil
}

func validateFieldRequest(room geom.Room, f modal.FieldRequest) error {
	if err := room.Validate(); err != nil {
		return err
	}
	if f.NX < 0 || f.NY < 0 || f.NZ < 0 {
		return badRequest(CodeInvalidMode,
			fmt.Sprintf("mode indices must be non-negative, got (%d,%d,%d)", f.NX, f.NY, f.NZ),
			map[string]any{"nx": f.NX, "ny": f.NY, "nz": f.NZ})
	}
	if f.NX == 0 && f.NY == 0 && f.NZ == 0 {
		return badRequest(CodeInvalidMode,
			"(0,0,0) is not a mode: at least one of nx, ny, nz must be non-zero", nil)
	}
	if f.PlaneZM != nil {
		z := *f.PlaneZM
		if math.IsNaN(z) || z < 0 || z > room.Lz {
			return badRequest(CodeInvalidPlane,
				fmt.Sprintf("plane must lie within the room's height [0, %v], got %v", room.Lz, z),
				map[string]any{"plane": z, "lz": room.Lz})
		}
	}
	for _, g := range []struct {
		name string
		v    int
	}{{"gridW", f.GridW}, {"gridH", f.GridH}} {
		if g.v == 0 {
			continue
		}
		if g.v < modal.MinGridSize || g.v > modal.MaxGridSize {
			return badRequest(CodeInvalidGrid,
				fmt.Sprintf("%s must be between %d and %d, got %d",
					g.name, modal.MinGridSize, modal.MaxGridSize, g.v),
				map[string]any{g.name: g.v})
		}
	}
	return nil
}

// --- decoding --------------------------------------------------------------

// decodeBody reads a bounded JSON body, rejecting unknown fields.
//
// Unknown fields are an error rather than an oddity: silently ignoring a
// misspelled "assignements" would return a confidently wrong untreated room.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if tooLarge := bodyTooLarge(err); tooLarge != nil {
			return tooLarge
		}
		return badRequest(CodeMalformedJSON, "request body is not valid JSON for this endpoint: "+err.Error(), nil)
	}
	// A second value in the stream means the client sent something other than
	// one JSON document. Looking for it reads the rest of the body, so this is
	// also where the limit can be crossed after a valid first value.
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		if tooLarge := bodyTooLarge(err); tooLarge != nil {
			return tooLarge
		}
		return badRequest(CodeMalformedJSON, "request body must contain exactly one JSON object", nil)
	}
	return nil
}

// bodyTooLarge returns the 413 for a read that ran into MaxBodyBytes, and nil
// for any other error, including a nil one.
func bodyTooLarge(err error) error {
	var maxErr *http.MaxBytesError
	if !errors.As(err, &maxErr) {
		return nil
	}
	return &apiError{
		Status: http.StatusRequestEntityTooLarge, Code: CodeMalformedJSON,
		Msg: fmt.Sprintf("request body exceeds the %d byte limit", MaxBodyBytes),
	}
}

func queryFloat(q map[string][]string, name string, def float64) (float64, error) {
	vs, ok := q[name]
	if !ok || len(vs) == 0 || vs[0] == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(vs[0], 64)
	if err != nil {
		return 0, badRequest(CodeInvalidQuery,
			fmt.Sprintf("query parameter %s must be a number, got %q", name, vs[0]),
			map[string]any{"parameter": name})
	}
	return v, nil
}

func queryInt(q map[string][]string, name string, def int) (int, error) {
	vs, ok := q[name]
	if !ok || len(vs) == 0 || vs[0] == "" {
		return def, nil
	}
	v, err := strconv.Atoi(vs[0])
	if err != nil {
		return 0, badRequest(CodeInvalidQuery,
			fmt.Sprintf("query parameter %s must be an integer, got %q", name, vs[0]),
			map[string]any{"parameter": name})
	}
	return v, nil
}
