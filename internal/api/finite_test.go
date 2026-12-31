package api_test

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/api"
	"github.com/mburdman/acustics/internal/engine"
)

// Dimensions that geom accepts, because each is finite and positive, but whose
// volume, areas or reverberation times are not representable in float64. They
// used to answer 200 with an empty body, a misleading INVALID_FMAX or a 500.
func TestRoomsThatCannotBeComputedAreRejected(t *testing.T) {
	rooms := []struct{ name, room string }{
		{"overflow", `{"lx": 1e200, "ly": 1e200, "lz": 1}`},
		{"volume underflows to zero", `{"lx": 3, "ly": 1e-200, "lz": 1e-200}`},
	}
	for _, r := range rooms {
		for _, c := range []struct{ path, body string }{
			{"/api/analyze", `{"room": ` + r.room + `}`},
			{"/api/compare", `{"room": ` + r.room + `, "scenarios": [{"name": "bare"}]}`},
		} {
			t.Run(r.name+" "+c.path, func(t *testing.T) {
				assertError(t, post(t, c.path, c.body),
					http.StatusBadRequest, "INVALID_DIMENSION")
			})
		}
	}
}

// The compare path wraps the cause in a ScenarioError, which must neither change
// the code nor lose the row.
func TestCompareNamesTheScenarioOfARoomThatCannotBeComputed(t *testing.T) {
	rec := post(t, "/api/compare",
		`{"room": {"lx": 1e200, "ly": 1e200, "lz": 1}, "scenarios": [{"name": "bare"}]}`)
	got := decode[api.ErrorBody](t, rec)
	if got.Detail["scenario"] != "bare" || got.Detail["scenarioIndex"] != float64(0) {
		t.Errorf("detail = %v, want the failing scenario's name and index", got.Detail)
	}
	if got.Detail["quantity"] != "volume" {
		t.Errorf("detail = %v, want quantity %q", got.Detail, "volume")
	}
}

// Errors other than the one above can also carry a non-finite number, which
// JSON cannot represent. The number is left out and the rest of the body stands.
func TestErrorsCarryingANonFiniteNumberStillEncode(t *testing.T) {
	cases := []struct {
		name    string
		rec     func(t *testing.T) *httptest.ResponseRecorder
		status  int
		code    string
		omitted string
		kept    string
	}{
		{
			name: "assigned areas sum to infinity",
			rec: func(t *testing.T) *httptest.ResponseRecorder {
				return post(t, "/api/analyze", `{"room": {"lx": 3, "ly": 2.7, "lz": 2.63},
				  "assignments": [
				    {"surface": "FLOOR", "materialId": "carpet_thin", "areaM2": 1e308},
				    {"surface": "FLOOR", "materialId": "foam_50", "areaM2": 1e308}
				  ]}`)
			},
			status: http.StatusUnprocessableEntity, code: "SURFACE_OVERFLOW",
			omitted: "assignedM2", kept: "availableM2",
		},
		{
			name: "aperture area overflows",
			rec: func(t *testing.T) *httptest.ResponseRecorder {
				return post(t, "/api/analyze", `{"room": {"lx": 3, "ly": 2.7, "lz": 2.63},
				  "apertures": [{"kind": "WINDOW", "widthM": 1e200, "heightM": 1e200, "onWall": "WALL_B"}]}`)
			},
			status: http.StatusBadRequest, code: "APERTURE_EXCEEDS_WALL",
			omitted: "apertureAreaM2", kept: "wallAreaM2",
		},
		{
			name: "infinite dimension in a query",
			rec: func(t *testing.T) *httptest.ResponseRecorder {
				return get(t, "/api/mode-field?lx=Inf&nx=1")
			},
			status: http.StatusBadRequest, code: "INVALID_DIMENSION",
			omitted: "value", kept: "axis",
		},
		{
			name: "NaN plane in a query",
			rec: func(t *testing.T) *httptest.ResponseRecorder {
				return get(t, "/api/mode-field?nx=1&plane=NaN")
			},
			status: http.StatusBadRequest, code: "INVALID_PLANE",
			omitted: "plane", kept: "lz",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := c.rec(t)
			assertError(t, rec, c.status, c.code)
			got := decode[api.ErrorBody](t, rec)
			if v, ok := got.Detail[c.omitted]; ok {
				t.Errorf("detail[%q] = %v, want it omitted", c.omitted, v)
			}
			if _, ok := got.Detail[c.kept]; !ok {
				t.Errorf("detail = %v, want %q kept", got.Detail, c.kept)
			}
		})
	}
}

// unencodableEngine answers a comparison with a number JSON cannot represent.
type unencodableEngine struct{ engine.Local }

func (unencodableEngine) Compare(context.Context, engine.CompareRequest) (engine.CompareResponse, error) {
	var res engine.CompareResponse
	res.Table.VolumeM3 = math.NaN()
	return res, nil
}

// A response that cannot be encoded must not go out as a success with an empty
// body: the status is only sent once the body is known to exist.
func TestAnUnencodableResponseIsAnInternalError(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/compare", strings.NewReader(
		`{"room": {"lx": 3, "ly": 3, "lz": 3}, "scenarios": [{"name": "bare"}]}`))
	rec := httptest.NewRecorder()
	api.NewServer(unencodableEngine{}).ServeHTTP(rec, req)

	assertError(t, rec, http.StatusInternalServerError, "INTERNAL")
}
