package api_test

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/api"
	"github.com/mburdman/acustics/internal/damping"
)

// A positioned assignment on the wire, in the shape a client can actually send:
// the same four numbers that already position an aperture, under `position`.
const positionedBody = `{
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "assignments": [
    {"surface": "WALL_A", "materialId": "foam_100",
     "position": {"offsetM": %OFFSET%, "sillM": 0, "widthM": 0.4, "heightM": 1.5}}
  ]
}`

func bodyAtOffset(offsetM string) string {
	return strings.ReplaceAll(positionedBody, "%OFFSET%", offsetM)
}

// The contract the client adopts: `position` is optional, and supplying it moves
// the per-mode damping without moving anything statistical.
func TestAnalyzeAcceptsAPositionAndTakesThePlacedRoute(t *testing.T) {
	rec := post(t, "/api/analyze", bodyAtOffset("0"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body: %s", rec.Code, rec.Body.String())
	}
	corner := decode[api.AnalysisResponse](t, rec)
	middle := decode[api.AnalysisResponse](t, post(t, "/api/analyze", bodyAtOffset("1.3")))

	if len(corner.ModeDamping) == 0 {
		t.Fatal("no modeDamping in the response")
	}
	for i, d := range corner.ModeDamping {
		if d.Source != damping.Placed {
			t.Fatalf("mode %d took the %q route, want %q", i, d.Source, damping.Placed)
		}
		if d.BandRT60S <= 0 || d.DeltaPerS <= 0 {
			t.Fatalf("mode %d: bandRT60S = %v, deltaPerS = %v", i, d.BandRT60S, d.DeltaPerS)
		}
	}

	// Nothing statistical moved.
	if corner.RTMid != middle.RTMid || corner.RT60 != middle.RT60 {
		t.Errorf("moving the panel moved the reverberation time")
	}
	// The modes did.
	same := 0
	for i := range corner.ModeDamping {
		if corner.ModeDamping[i].TauS == middle.ModeDamping[i].TauS {
			same++
		}
	}
	if same == len(corner.ModeDamping) {
		t.Error("moving the panel changed no mode's decay")
	}
}

// Every new field has to survive the wire under the name a client will read.
func TestThePositionAndDampingFieldsSerialiseUnderTheirWireNames(t *testing.T) {
	rec := post(t, "/api/analyze", bodyAtOffset("0.5"))
	var raw struct {
		ModeDamping []struct {
			RT60S       float64 `json:"rt60S"`
			BandRT60S   float64 `json:"bandRT60S"`
			TauS        float64 `json:"tauS"`
			BandwidthHz float64 `json:"bandwidthHz"`
			DeltaPerS   float64 `json:"deltaPerS"`
			Source      string  `json:"source"`
		} `json:"modeDamping"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if len(raw.ModeDamping) == 0 {
		t.Fatal("no modeDamping entries")
	}
	first := raw.ModeDamping[0]
	if first.Source != "PLACED" {
		t.Errorf("source = %q, want PLACED", first.Source)
	}
	for _, f := range []struct {
		name string
		v    float64
	}{
		{"rt60S", first.RT60S}, {"bandRT60S", first.BandRT60S}, {"tauS", first.TauS},
		{"bandwidthHz", first.BandwidthHz}, {"deltaPerS", first.DeltaPerS},
	} {
		if f.v <= 0 || math.IsNaN(f.v) || math.IsInf(f.v, 0) {
			t.Errorf("%s = %v", f.name, f.v)
		}
	}
	// The three damping figures are one damping stated three ways.
	if math.Abs(first.TauS-1/(2*first.DeltaPerS)) > 1e-12 {
		t.Errorf("tauS = %v but 1/(2*deltaPerS) = %v", first.TauS, 1/(2*first.DeltaPerS))
	}
}

// A rectangle that cannot sit on the surface it names is a client mistake, so it
// takes the existing INVALID_ASSIGNMENT / 422 that every other unsatisfiable
// assignment takes. No new wire code: the request is well formed and names a
// real surface, it just asks for a rectangle that will not fit — which is
// exactly what SurfaceOverflow and the area checks already report this way.
func TestABadPositionIsRejectedAtTheEdge(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"hanging off the far edge of the wall", `{
		  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
		  "assignments": [{"surface": "WALL_A", "materialId": "foam_100",
		    "position": {"offsetM": 2.8, "sillM": 0, "widthM": 0.6, "heightM": 1.0}}]}`},
		{"on a door, which is not a face of the room", `{
		  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
		  "apertures": [{"kind": "DOOR", "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A"}],
		  "assignments": [{"surface": "DOOR", "materialId": "aperture_open",
		    "position": {"offsetM": 0, "sillM": 0, "widthM": 0.6, "heightM": 1.0}}]}`},
		{"of zero width", `{
		  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
		  "assignments": [{"surface": "FLOOR", "materialId": "carpet_heavy",
		    "position": {"offsetM": 0, "sillM": 0, "widthM": 0, "heightM": 1.0}}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := post(t, "/api/analyze", tc.body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status %d, want 422. body: %s", rec.Code, rec.Body.String())
			}
			got := decode[api.ErrorBody](t, rec)
			if got.Code != "INVALID_ASSIGNMENT" {
				t.Errorf("code = %q, want INVALID_ASSIGNMENT", got.Code)
			}
		})
	}
}

// An areaM2 the rectangle cannot hold would weigh the patch far above its
// material's alpha in modeDamping, so both routes refuse it.
func TestAnAreaLargerThanItsPositionIsRejectedOnBothRoutes(t *testing.T) {
	const room = `"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}`
	const assignment = `{"surface": "WALL_A", "materialId": "foam_100", "areaM2": 7,
	  "position": {"offsetM": 0, "sillM": 0, "widthM": 0.01, "heightM": 0.01}}`
	for _, tc := range []struct{ path, body string }{
		{"/api/analyze", `{` + room + `, "assignments": [` + assignment + `]}`},
		{"/api/compare", `{` + room + `, "scenarios": [{"name": "tiny", "assignments": [` + assignment + `]}]}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			assertError(t, post(t, tc.path, tc.body), http.StatusUnprocessableEntity, "INVALID_ASSIGNMENT")
		})
	}
}

// Omitting the field is valid and always was: the PRD reference room supplies
// none, and its response must still take the band route.
func TestOmittingEveryPositionKeepsTheBandRoute(t *testing.T) {
	got := decode[api.AnalysisResponse](t, post(t, "/api/analyze", referenceBody))
	for i, d := range got.ModeDamping {
		if d.Source != damping.Banded {
			t.Fatalf("mode %d took the %q route with no position anywhere in the request", i, d.Source)
		}
		if d.RT60S != d.BandRT60S {
			t.Fatalf("mode %d: rt60S %v is not the band's %v", i, d.RT60S, d.BandRT60S)
		}
	}
}
