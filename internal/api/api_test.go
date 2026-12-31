package api_test

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/api"
	"github.com/mburdman/acustics/internal/engine"
)

func server(t *testing.T) http.Handler {
	t.Helper()
	return api.NewServer(engine.NewLocal())
}

func post(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server(t).ServeHTTP(rec, req)
	return rec
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	server(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding response: %v\nbody: %s", err, rec.Body.String())
	}
	return out
}

// referenceBody is the PRD §8 room as an /api/analyze request.
const referenceBody = `{
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "apertures": [
    {"kind": "DOOR",   "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A"},
    {"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B"}
  ],
  "assignments": []
}`

// --- POST /api/analyze -----------------------------------------------------

// PRD B7 golden: analyze must return the same numbers as B2 and B4,
// end to end.
func TestGoldenB7AnalyzeReproducesTheCoreNumbers(t *testing.T) {
	rec := post(t, "/api/analyze", referenceBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
	}
	got := decode[api.AnalysisResponse](t, rec)

	if math.Abs(got.VolumeM3-21.303) > 1e-6 {
		t.Errorf("volumeM3 = %v, want 21.303", got.VolumeM3)
	}
	if math.Abs(got.TotalAreaM2-46.182) > 1e-6 {
		t.Errorf("totalAreaM2 = %v, want 46.182", got.TotalAreaM2)
	}
	if math.Abs(got.RTMid.Eyring-2.785486) > 1e-5 {
		t.Errorf("rtMid.eyring = %v, want 2.785486 (B2 golden)", got.RTMid.Eyring)
	}
	if math.Abs(got.RT60.Eyring[0]-2.476025) > 1e-5 {
		t.Errorf("rt60.eyring[125] = %v, want 2.476025 (B2 golden)", got.RT60.Eyring[0])
	}
	if got.ModeCounts.Total != 92 || got.ModeCounts.Axial != 13 ||
		got.ModeCounts.Tangential != 42 || got.ModeCounts.Oblique != 37 {
		t.Errorf("mode census = %+v, want 92 = 13/42/37 (B4 golden)", got.ModeCounts)
	}
	if len(got.Modes) != 92 {
		t.Errorf("got %d modes, want 92", len(got.Modes))
	}
	if math.Abs(got.Modes[0].FreqHz-57.1667) > 0.1 {
		t.Errorf("first mode at %v Hz, want 57.17 (B4 golden)", got.Modes[0].FreqHz)
	}
	if got.SchroederHz < 700 || got.SchroederHz > 740 {
		t.Errorf("schroederHz = %v, want ~722 (B4 golden)", got.SchroederHz)
	}
	if got.CatalogVersion != "v2" {
		t.Errorf("catalogVersion = %q, want %q", got.CatalogVersion, "v2")
	}
}

// The Y/Z overlap is the PRD's gating modal check; it must survive to the wire.
func TestAnalyzeReportsTheYZOverlap(t *testing.T) {
	got := decode[api.AnalysisResponse](t, post(t, "/api/analyze", referenceBody))
	found := false
	for _, o := range got.Overlaps {
		if math.Abs(o.A.FreqHz-63.5185) < 0.01 && math.Abs(o.B.FreqHz-65.2091) < 0.01 {
			found = true
			if math.Abs(o.DeltaPct-2.6616) > 0.01 {
				t.Errorf("deltaPct = %v, want 2.6616", o.DeltaPct)
			}
		}
	}
	if !found {
		t.Fatal("the Y/Z axial overlap did not survive serialisation")
	}
}

func TestAnalyzeAppliesAssignments(t *testing.T) {
	body := `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [
	    {"kind": "DOOR",   "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A"},
	    {"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B"}
	  ],
	  "assignments": [
	    {"surface": "FLOOR",   "materialId": "carpet_thin"},
	    {"surface": "CEILING", "materialId": "mineralwool_panel_50", "areaM2": 2.5},
	    {"surface": "WALL_C",  "materialId": "mineralwool_panel_50", "areaM2": 1.83},
	    {"surface": "WINDOW",  "materialId": "curtain_medium"}
	  ]
	}`
	got := decode[api.AnalysisResponse](t, post(t, "/api/analyze", body))
	if math.Abs(got.RTMid.Eyring-0.448027) > 1e-4 {
		t.Fatalf("rtMid.eyring = %v, want 0.448027 (the B2 optimal scenario)", got.RTMid.Eyring)
	}
}

func TestAnalyzeAcceptsFMaxOverride(t *testing.T) {
	body := `{"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}, "fMaxHz": 120}`
	got := decode[api.AnalysisResponse](t, post(t, "/api/analyze", body))
	for _, m := range got.Modes {
		if m.FreqHz > 120 {
			t.Fatalf("mode at %v Hz exceeds the requested fMaxHz of 120", m.FreqHz)
		}
	}
}

// --- PRD B7 error cases ----------------------------------------------------

func assertError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Errorf("status %d, want %d; body: %s", rec.Code, wantStatus, rec.Body.String())
	}
	got := decode[api.ErrorBody](t, rec)
	if got.Code != wantCode {
		t.Errorf("error code %q, want %q", got.Code, wantCode)
	}
	if got.Message == "" {
		t.Error("error body has no message")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", ct)
	}
}

// PRD B7: dimension <= 0 -> 400.
func TestAnalyzeRejectsNonPositiveDimension(t *testing.T) {
	assertError(t, post(t, "/api/analyze",
		`{"room": {"lx": 0, "ly": 2.7, "lz": 2.63}}`),
		http.StatusBadRequest, "INVALID_DIMENSION")
}

// PRD B7: aperture exceeding its wall area -> 400.
func TestAnalyzeRejectsOversizedAperture(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [{"kind": "WINDOW", "widthM": 4, "heightM": 2, "onWall": "WALL_B"}]
	}`), http.StatusBadRequest, "APERTURE_EXCEEDS_WALL")
}

// PRD B7: nonexistent materialId -> 422.
func TestAnalyzeRejectsUnknownMaterial(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "assignments": [{"surface": "FLOOR", "materialId": "unobtainium"}]
	}`), http.StatusUnprocessableEntity, "UNKNOWN_MATERIAL")
}

// PRD B7: fMaxHz <= 0 -> 400.
func TestAnalyzeRejectsNonPositiveFMax(t *testing.T) {
	assertError(t, post(t, "/api/analyze",
		`{"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}, "fMaxHz": -5}`),
		http.StatusBadRequest, "INVALID_FMAX")
}

// An unbounded fMaxHz is a memory-exhaustion vector: the handler keeps
// enumerating and allocating long after the client has gone. The edge check is
// the cheap first layer — 20 kHz is the top of human hearing, so nothing above
// it is a meaningful acoustic request.
func TestAnalyzeRejectsAnFMaxAboveTheAudibleRange(t *testing.T) {
	assertError(t, post(t, "/api/analyze",
		`{"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}, "fMaxHz": 20001}`),
		http.StatusBadRequest, "INVALID_FMAX")

	// Exactly at the ceiling the edge check passes it through, and the request
	// then fails on the mode limit instead — never on INVALID_FMAX, and never
	// with an enumeration that runs to completion.
	got := decode[api.ErrorBody](t, post(t, "/api/analyze",
		`{"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}, "fMaxHz": 20000}`))
	if got.Code == "INVALID_FMAX" {
		t.Errorf("fMaxHz = 20000 was rejected at the edge; the ceiling is inclusive")
	}
}

// The ceiling alone does not bound the work — mode count grows with the room's
// volume too — so a request under it that still enumerates too much must come
// back as a 422, not as a 500 and not as an exhausted process.
func TestAnalyzeRejectsAnEnumerationOverTheModeLimit(t *testing.T) {
	assertError(t, post(t, "/api/analyze",
		`{"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}, "fMaxHz": 2000}`),
		http.StatusUnprocessableEntity, "ANALYSIS_TOO_LARGE")
}

// A wall entirely consumed by its window is legal geometry, but treating what is
// left of it is not a silent no-op.
func TestAnalyzeRejectsAnAssignmentToAZeroAreaSurface(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [{"kind": "WINDOW", "widthM": 2.7, "heightM": 2.63, "onWall": "WALL_B"}],
	  "assignments": [{"surface": "WALL_B", "materialId": "foam_50"}]
	}`), http.StatusUnprocessableEntity, "INVALID_ASSIGNMENT")
}

// An aperture that fits its wall by area but not by shape is the same client
// mistake as one that overruns it outright, so it keeps that code and status.
func TestAnalyzeRejectsAnApertureWiderThanItsWall(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [{"kind": "WINDOW", "widthM": 5.0, "heightM": 0.5, "onWall": "WALL_B"}]
	}`), http.StatusBadRequest, "APERTURE_EXCEEDS_WALL")
}

func TestAnalyzeRejectsMalformedJSON(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{"room": `),
		http.StatusBadRequest, "MALFORMED_JSON")
}

func TestAnalyzeRejectsUnknownFields(t *testing.T) {
	assertError(t, post(t, "/api/analyze",
		`{"room": {"lx": 3, "ly": 3, "lz": 3}, "roomm": {}}`),
		http.StatusBadRequest, "MALFORMED_JSON")
}

func TestAnalyzeRejectsAssignmentsExceedingASurface(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "assignments": [
	    {"surface": "FLOOR", "materialId": "carpet_thin", "areaM2": 6},
	    {"surface": "FLOOR", "materialId": "foam_50", "areaM2": 3}
	  ]
	}`), http.StatusUnprocessableEntity, "SURFACE_OVERFLOW")
}

func TestAnalyzeRejectsAnApertureWithNoKind(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [{"widthM": 0.6, "heightM": 2, "onWall": "WALL_A"}]
	}`), http.StatusBadRequest, "INVALID_APERTURE")
}

// --- Aperture position on the wire -----------------------------------------

// The position fields are optional, so the existing body — which names neither
// — must still be accepted, and the response must say where the defaults put
// each opening. Without the echo a client cannot draw the room it just sent.
func TestAnalyzeResolvesOmittedAperturePositions(t *testing.T) {
	got := decode[api.AnalysisResponse](t, post(t, "/api/analyze", referenceBody))
	if len(got.Placements) != 2 {
		t.Fatalf("got %d placements, want 2", len(got.Placements))
	}
	door, window := got.Placements[0], got.Placements[1]
	if door.OnWall != "WALL_A" || door.SillM != 0 || math.Abs(door.OffsetM-1.19) > 1e-9 {
		t.Errorf("door placement = %+v, want it centred on wall A at sillM 0", door)
	}
	if window.OnWall != "WALL_B" ||
		math.Abs(window.OffsetM-0.44) > 1e-9 || math.Abs(window.SillM-0.715) > 1e-9 {
		t.Errorf("window placement = %+v, want it centred on wall B in both axes", window)
	}
}

// The same request with explicit positions must be accepted verbatim — the
// unknown-field rejection in decodeBody means a field this layer does not know
// about is a 400, so this is what proves the DTO carries them.
func TestAnalyzeAcceptsAndEchoesExplicitAperturePositions(t *testing.T) {
	body := `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [
	    {"kind": "DOOR",   "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A", "offsetM": 0.2, "sillM": 0.0},
	    {"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B", "offsetM": 0.1, "sillM": 1.0}
	  ]
	}`
	rec := post(t, "/api/analyze", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
	}
	got := decode[api.AnalysisResponse](t, rec)

	want := []struct{ offset, sill float64 }{{0.2, 0.0}, {0.1, 1.0}}
	for i, w := range want {
		p := got.Placements[i]
		if math.Abs(p.OffsetM-w.offset) > 1e-9 || math.Abs(p.SillM-w.sill) > 1e-9 {
			t.Errorf("placement %d = %+v, want offsetM %v and sillM %v", i, p, w.offset, w.sill)
		}
	}
	// And the acoustics are untouched: same B2 golden as the unpositioned body.
	if math.Abs(got.RTMid.Eyring-2.785486) > 1e-5 {
		t.Errorf("rtMid.eyring = %v, want the B2 golden's 2.785486", got.RTMid.Eyring)
	}
}

// Positions must survive /api/compare too, even though its response is a table
// of reverberation times with nowhere to echo them.
func TestCompareAcceptsAperturePositions(t *testing.T) {
	body := `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [
	    {"kind": "DOOR", "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A", "offsetM": 2.0, "sillM": 0.0}
	  ],
	  "scenarios": [{"name": "untreated"}]
	}`
	rec := post(t, "/api/compare", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
	}
}

// An aperture whose own offset carries it off the end of its wall.
func TestAnalyzeRejectsAnAperturePositionedOffItsWall(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [{"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B", "offsetM": 1.5}]
	}`), http.StatusBadRequest, "APERTURE_EXCEEDS_WALL")
}

// Two openings on top of each other get their own code: the fix is to move one,
// not to shrink either.
func TestAnalyzeRejectsOverlappingApertures(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [
	    {"kind": "WINDOW", "widthM": 1.0, "heightM": 1.0, "onWall": "WALL_B", "offsetM": 0.5, "sillM": 0.5},
	    {"kind": "WINDOW", "widthM": 1.0, "heightM": 1.0, "onWall": "WALL_B", "offsetM": 1.0, "sillM": 0.9}
	  ]
	}`), http.StatusBadRequest, "APERTURE_OVERLAP")
}

// Openings that share an edge are not overlapping, even where the shared edge is
// a float64 sum: the first window ends at 0.1+0.2 and the second starts at 0.3.
func TestAnalyzeAcceptsTouchingApertures(t *testing.T) {
	rec := post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [
	    {"kind": "WINDOW", "widthM": 0.2, "heightM": 1.0, "onWall": "WALL_B", "offsetM": 0.1, "sillM": 0.5},
	    {"kind": "WINDOW", "widthM": 0.2, "heightM": 1.0, "onWall": "WALL_B", "offsetM": 0.3, "sillM": 0.5}
	  ]
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200. body: %s", rec.Code, rec.Body.String())
	}
}

func TestAnalyzeRejectsANegativeApertureOffset(t *testing.T) {
	assertError(t, post(t, "/api/analyze", `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [{"kind": "DOOR", "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A", "offsetM": -0.1}]
	}`), http.StatusBadRequest, "INVALID_APERTURE")
}

// --- Modal damping on the wire ----------------------------------------------

// The feature the 3D view responds to. Every field has to survive serialisation
// or the client is left re-deriving physics it should be handed.
func TestAnalyzeReportsPerModeDamping(t *testing.T) {
	got := decode[api.AnalysisResponse](t, post(t, "/api/analyze", referenceBody))

	if len(got.ModeDamping) != len(got.Modes) {
		t.Fatalf("got %d damping entries for %d modes", len(got.ModeDamping), len(got.Modes))
	}
	first := got.ModeDamping[0]
	if math.Abs(first.FreqHz-57.1667) > 0.1 {
		t.Fatalf("damping[0] is at %v Hz, want the B4 golden's 57.17", first.FreqHz)
	}
	if !first.OutOfBandRange {
		t.Error("the 57.17 Hz mode is below the catalog's lowest band and must be marked")
	}
	if first.BandHz != 125 {
		t.Errorf("bandHz = %v, want 125", first.BandHz)
	}
	if math.Abs(first.RT60S-got.RT60.Eyring[0]) > 1e-12 {
		t.Errorf("rt60S = %v, want the response's own rt60.eyring[125] = %v",
			first.RT60S, got.RT60.Eyring[0])
	}
	if math.Abs(first.TauS-0.179228) > 1e-5 {
		t.Errorf("tauS = %v, want 0.179228", first.TauS)
	}
	if math.Abs(first.BandwidthHz-0.888520) > 1e-5 {
		t.Errorf("bandwidthHz = %v, want 0.888520 (2.2/2.476025)", first.BandwidthHz)
	}
}

func TestWrongMethodIsRejected(t *testing.T) {
	rec := get(t, "/api/analyze")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, want 405", rec.Code)
	}
}

func TestUnknownRouteIs404(t *testing.T) {
	if rec := get(t, "/api/nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
}

// A body large enough to exhaust memory must be refused before it is read.
func TestOversizedBodyIsRejected(t *testing.T) {
	huge := `{"room": {"lx": 3, "ly": 3, "lz": 3}, "assignments": [` +
		strings.Repeat(`{"surface":"FLOOR","materialId":"carpet_thin"},`, 200000)
	rec := post(t, "/api/analyze", huge+`]}`)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 400 or 413 for an oversized body", rec.Code)
	}
}

// The limit can also be crossed after a complete, valid object, which the
// decoder only discovers when it looks for trailing data. That is still a body
// over MaxBodyBytes, so it is a 413 and not a complaint about the JSON.
func TestBodyOverTheLimitAfterAValidObjectIs413(t *testing.T) {
	padding := strings.Repeat(" ", api.MaxBodyBytes)
	endpoints := []struct{ path, body string }{
		{"/api/analyze", `{"room": {"lx": 3, "ly": 3, "lz": 3}}`},
		{"/api/compare", `{"room": {"lx": 3, "ly": 3, "lz": 3}, "scenarios": [{"name": "untreated"}]}`},
	}
	for _, e := range endpoints {
		for _, c := range []struct{ name, tail string }{
			{"trailing whitespace", padding},
			{"oversized second value", `"` + padding + `"`},
		} {
			t.Run(e.path+" "+c.name, func(t *testing.T) {
				assertError(t, post(t, e.path, e.body+c.tail),
					http.StatusRequestEntityTooLarge, "MALFORMED_JSON")
			})
		}
	}
}

// Padding up to exactly MaxBodyBytes is within the limit.
func TestBodyExactlyAtTheLimitIsAccepted(t *testing.T) {
	body := `{"room": {"lx": 3, "ly": 3, "lz": 3}}`
	body += strings.Repeat(" ", api.MaxBodyBytes-len(body))
	if rec := post(t, "/api/analyze", body); rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
}

// Trailing data that fits within the limit is a malformed body, not a large one.
func TestTrailingDataWithinTheLimitIsRejected(t *testing.T) {
	endpoints := []struct{ path, body string }{
		{"/api/analyze", `{"room": {"lx": 3, "ly": 3, "lz": 3}}`},
		{"/api/compare", `{"room": {"lx": 3, "ly": 3, "lz": 3}, "scenarios": [{"name": "untreated"}]}`},
	}
	for _, e := range endpoints {
		for _, c := range []struct{ name, tail string }{
			{"second value", ` {}`},
			{"garbage", ` nonsense`},
		} {
			t.Run(e.path+" "+c.name, func(t *testing.T) {
				assertError(t, post(t, e.path, e.body+c.tail),
					http.StatusBadRequest, "MALFORMED_JSON")
			})
		}
	}
}

// --- GET /api/materials ----------------------------------------------------

func TestMaterialsReturnsTheCatalog(t *testing.T) {
	rec := get(t, "/api/materials")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	got := decode[api.MaterialsResponse](t, rec)
	if got.Version != "v2" {
		t.Errorf("version = %q, want v2", got.Version)
	}
	if len(got.Materials) != 47 {
		t.Fatalf("got %d materials, want 47", len(got.Materials))
	}
	for _, m := range got.Materials {
		if len(m.Alpha) != 6 {
			t.Errorf("material %q has %d alpha values, want 6", m.ID, len(m.Alpha))
		}
	}
	// Spot-check one row against the PRD §7 table.
	for _, m := range got.Materials {
		if m.ID == "curtain_medium" {
			want := []float64{0.07, 0.31, 0.49, 0.75, 0.70, 0.60}
			for i := range want {
				if math.Abs(m.Alpha[i]-want[i]) > 1e-9 {
					t.Errorf("curtain_medium alpha[%d] = %v, want %v", i, m.Alpha[i], want[i])
				}
			}
		}
	}
}

// The taxonomy has to reach the client, or the filters it exists for cannot be
// built (ADR 0019). Asserted on the decoded response rather than on the catalog
// so that a DTO that quietly dropped either field is caught here.
func TestMaterialsResponseCarriesTheTaxonomy(t *testing.T) {
	rec := get(t, "/api/materials")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	got := decode[api.MaterialsResponse](t, rec)

	categories := map[string]bool{
		"structural": true, "door": true, "window": true, "aperture": true,
		"phonoabsorbent": true, "furnishing": true,
	}
	appliesTo := map[string]bool{"wall": true, "floor": true, "ceiling": true, "all": true}

	seen := map[string]bool{}
	for _, m := range got.Materials {
		if !categories[m.Category] {
			t.Errorf("material %q has category %q, which is not an admissible value", m.ID, m.Category)
		}
		if !appliesTo[m.AppliesTo] {
			t.Errorf("material %q has appliesTo %q, which is not an admissible value", m.ID, m.AppliesTo)
		}
		seen[m.Category] = true
	}
	// Every category must be reachable, or a filter tab comes back empty.
	for c := range categories {
		if !seen[c] {
			t.Errorf("no material in the response carries category %q", c)
		}
	}

	// Spot-check the two ends of the taxonomy on the wire.
	for _, want := range []struct{ id, category, appliesTo string }{
		{"door_wood", "door", "wall"},
		{"carpet_thin", "furnishing", "floor"},
		{"ceiling_tile_mineral", "phonoabsorbent", "ceiling"},
		{"foam_50", "phonoabsorbent", "all"},
	} {
		found := false
		for _, m := range got.Materials {
			if m.ID != want.id {
				continue
			}
			found = true
			if m.Category != want.category || m.AppliesTo != want.appliesTo {
				t.Errorf("material %q is %s/%s on the wire, want %s/%s",
					want.id, m.Category, m.AppliesTo, want.category, want.appliesTo)
			}
		}
		if !found {
			t.Errorf("material %q missing from the response", want.id)
		}
	}
}

// The JSON keys are the client's contract, so they are asserted on the raw body
// rather than through the DTO, which would agree with itself whatever it emits.
func TestMaterialsResponseUsesTheAgreedJSONKeys(t *testing.T) {
	rec := get(t, "/api/materials")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, key := range []string{`"category":`, `"appliesTo":`} {
		if !strings.Contains(body, key) {
			t.Errorf("the materials response does not carry the %s key", key)
		}
	}
}

// --- POST /api/compare -----------------------------------------------------

func TestCompareReturnsATable(t *testing.T) {
	body := `{
	  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
	  "apertures": [
	    {"kind": "DOOR",   "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A"},
	    {"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B"}
	  ],
	  "scenarios": [
	    {"name": "no treatment", "assignments": []},
	    {"name": "carpet", "assignments": [{"surface": "FLOOR", "materialId": "carpet_thin"}]}
	  ]
	}`
	rec := post(t, "/api/compare", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
	}
	got := decode[api.CompareResponse](t, rec)
	if len(got.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(got.Rows))
	}
	if got.Rows[0].Scenario != "no treatment" {
		t.Errorf("row 0 is %q, want %q", got.Rows[0].Scenario, "no treatment")
	}
	if math.Abs(got.Rows[0].EyringMid-2.785486) > 1e-5 {
		t.Errorf("untreated rtMid = %v, want 2.785486", got.Rows[0].EyringMid)
	}
	if got.Rows[1].EyringMid >= got.Rows[0].EyringMid {
		t.Error("adding carpet did not shorten the decay")
	}
}

func TestCompareRequiresAtLeastOneScenario(t *testing.T) {
	assertError(t, post(t, "/api/compare",
		`{"room": {"lx": 3, "ly": 3, "lz": 3}, "scenarios": []}`),
		http.StatusBadRequest, "NO_SCENARIOS")
}

// compareBodyOf is a comparison of n empty scenarios, the smallest each can be.
func compareBodyOf(n int) string {
	return `{"room": {"lx": 3, "ly": 3, "lz": 3}, "scenarios": [` +
		strings.TrimSuffix(strings.Repeat("{},", n), ",") + `]}`
}

// uncallableEngine fails the test if a comparison reaches the engine.
type uncallableEngine struct {
	engine.CalcEngine
	t *testing.T
}

func (e uncallableEngine) Compare(context.Context, engine.CompareRequest) (engine.CompareResponse, error) {
	e.t.Error("the engine was called for a request that should be refused at the edge")
	return engine.CompareResponse{}, nil
}

func TestCompareRefusesTooManyScenariosBeforeCallingTheEngine(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/compare",
		strings.NewReader(compareBodyOf(1001)))
	rec := httptest.NewRecorder()
	api.NewServer(uncallableEngine{t: t}).ServeHTTP(rec, req)

	assertError(t, rec, http.StatusBadRequest, "TOO_MANY_SCENARIOS")
	got := decode[api.ErrorBody](t, rec)
	if got.Detail["count"] != float64(1001) || got.Detail["limit"] != float64(1000) {
		t.Errorf("detail = %v, want count 1001 and limit 1000", got.Detail)
	}
}

func TestCompareAcceptsExactlyMaxScenarios(t *testing.T) {
	rec := post(t, "/api/compare", compareBodyOf(1000))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %.300s", rec.Code, rec.Body.String())
	}
	if rows := len(decode[api.CompareResponse](t, rec).Rows); rows != 1000 {
		t.Errorf("got %d rows, want 1000", rows)
	}
}

func TestCompareReportsTheFailingScenario(t *testing.T) {
	rec := post(t, "/api/compare", `{
	  "room": {"lx": 3, "ly": 3, "lz": 3},
	  "scenarios": [{"name": "bad", "assignments": [{"surface": "FLOOR", "materialId": "nope"}]}]
	}`)
	assertError(t, rec, http.StatusUnprocessableEntity, "UNKNOWN_MATERIAL")
	if !strings.Contains(rec.Body.String(), "bad") {
		t.Errorf("the error should name the failing scenario; got %s", rec.Body.String())
	}
}

// --- GET /api/mode-field ---------------------------------------------------

func TestModeFieldReturnsAGrid(t *testing.T) {
	rec := get(t, "/api/mode-field?lx=3.0&ly=2.7&lz=2.63&nx=1&ny=0&nz=0&plane=0&gridW=16&gridH=16")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
	}
	got := decode[api.ModeFieldResponse](t, rec)
	if got.GridW != 16 || got.GridH != 16 {
		t.Fatalf("grid is %dx%d, want 16x16", got.GridW, got.GridH)
	}
	if len(got.Values) != 16 || len(got.Values[0]) != 16 {
		t.Fatalf("values are %dx%d", len(got.Values), len(got.Values[0]))
	}
	if math.Abs(math.Abs(got.Values[0][0])-1) > 1e-12 {
		t.Errorf("wall sample = %v, want |p| = 1 (Neumann antinode)", got.Values[0][0])
	}
	if math.Abs(got.FreqHz-57.1667) > 0.01 {
		t.Errorf("freqHz = %v, want 57.17", got.FreqHz)
	}
}

func TestModeFieldDefaultsToTheReferenceRoomHalfHeightAnd64Grid(t *testing.T) {
	got := decode[api.ModeFieldResponse](t, get(t, "/api/mode-field?lx=3.0&ly=2.7&lz=2.63&nx=1"))
	if got.GridW != 64 || got.GridH != 64 {
		t.Errorf("grid is %dx%d, want the 64x64 default", got.GridW, got.GridH)
	}
	if math.Abs(got.PlaneZM-2.63/2) > 1e-12 {
		t.Errorf("planeZM = %v, want Lz/2", got.PlaneZM)
	}
}

// An empty parameter takes its default, so `plane=` must cut at Lz/2 exactly as
// an absent plane does, while an explicit 0 is still the floor.
func TestModeFieldPlaneEmptyIsTheDefaultAndZeroIsTheFloor(t *testing.T) {
	for _, c := range []struct {
		name, query string
		want        float64
	}{
		{"empty value", "plane=", 2.63 / 2},
		{"no equals sign", "plane", 2.63 / 2},
		{"explicit zero", "plane=0", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := get(t, "/api/mode-field?lx=3.0&ly=2.7&lz=2.63&nx=1&"+c.query)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
			}
			got := decode[api.ModeFieldResponse](t, rec)
			if math.Abs(got.PlaneZM-c.want) > 1e-12 {
				t.Errorf("planeZM = %v, want %v", got.PlaneZM, c.want)
			}
		})
	}
}

// The default plane is a node for odd nz. The API must say so rather than
// return a blank grid that reads as a bug (ADR 0012).
func TestModeFieldFlagsANodalPlane(t *testing.T) {
	got := decode[api.ModeFieldResponse](t, get(t, "/api/mode-field?lx=3.0&ly=2.7&lz=2.63&nz=1"))
	if !got.OnNodalPlane {
		t.Fatal("mode (0,0,1) at the default z = Lz/2 must be flagged as lying on a nodal plane")
	}
	if math.Abs(got.MaxValue) > 1e-12 {
		t.Errorf("maxValue = %v, want ~0", got.MaxValue)
	}
}

func TestModeFieldRejectsBadQueries(t *testing.T) {
	cases := []struct {
		name, query, code string
		status            int
	}{
		{"trivial mode", "lx=3&ly=3&lz=3", "INVALID_MODE", http.StatusBadRequest},
		{"negative index", "lx=3&ly=3&lz=3&nx=-1", "INVALID_MODE", http.StatusBadRequest},
		{"bad dimension", "lx=0&ly=3&lz=3&nx=1", "INVALID_DIMENSION", http.StatusBadRequest},
		{"plane outside room", "lx=3&ly=3&lz=3&nx=1&plane=9", "INVALID_PLANE", http.StatusBadRequest},
		{"grid too large", "lx=3&ly=3&lz=3&nx=1&gridW=100000", "INVALID_GRID", http.StatusBadRequest},
		{"grid too small", "lx=3&ly=3&lz=3&nx=1&gridW=1", "INVALID_GRID", http.StatusBadRequest},
		{"non-numeric", "lx=abc&ly=3&lz=3&nx=1", "INVALID_QUERY", http.StatusBadRequest},
		{"non-numeric plane", "lx=3&ly=3&lz=3&nx=1&plane=abc", "INVALID_QUERY", http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertError(t, get(t, "/api/mode-field?"+c.query), c.status, c.code)
		})
	}
}

// Valid dimensions extreme enough to overflow float64 used to answer 200 with an
// empty body, because the response could not be encoded after the status line
// had been sent.
func TestModeFieldRejectsAResultThatIsNotFinite(t *testing.T) {
	for _, c := range []struct{ name, query string }{
		{"infinite frequency", "lx=1e-300&nx=1"},
		{"NaN samples", "lx=1e308&nx=1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			assertError(t, get(t, "/api/mode-field?"+c.query), http.StatusBadRequest, "INVALID_MODE")
		})
	}
}

// --- health ----------------------------------------------------------------

func TestHealthz(t *testing.T) {
	if rec := get(t, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
}
