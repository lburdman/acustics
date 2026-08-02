package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/stats"
)

// Error codes returned in ErrorBody.Code. They are part of the wire contract:
// a client switches on these, never on the message text.
const (
	CodeMalformedJSON     = "MALFORMED_JSON"
	CodeInvalidDimension  = "INVALID_DIMENSION"
	CodeInvalidAperture   = "INVALID_APERTURE"
	CodeApertureExceeds   = "APERTURE_EXCEEDS_WALL"
	CodeApertureOverlap   = "APERTURE_OVERLAP"
	CodeUnknownMaterial   = "UNKNOWN_MATERIAL"
	CodeUnknownSurface    = "UNKNOWN_SURFACE"
	CodeSurfaceOverflow   = "SURFACE_OVERFLOW"
	CodeInvalidAssignment = "INVALID_ASSIGNMENT"
	CodeNoAbsorption      = "NO_ABSORPTION"
	CodeInvalidFMax       = "INVALID_FMAX"
	CodeAnalysisTooLarge  = "ANALYSIS_TOO_LARGE"
	CodeInvalidMode       = "INVALID_MODE"
	CodeInvalidPlane      = "INVALID_PLANE"
	CodeInvalidGrid       = "INVALID_GRID"
	CodeInvalidQuery      = "INVALID_QUERY"
	CodeNoScenarios       = "NO_SCENARIOS"
	CodeInternal          = "INTERNAL"
	CodeCancelled         = "CANCELLED"
)

// apiError is an error carrying the status and code it should surface as.
type apiError struct {
	Status int
	Code   string
	Msg    string
	Detail map[string]any
}

func (e *apiError) Error() string { return e.Msg }

func badRequest(code, msg string, detail map[string]any) *apiError {
	return &apiError{Status: http.StatusBadRequest, Code: code, Msg: msg, Detail: detail}
}

// classify maps a core error onto a status and code.
//
// The split between 400 and 422 follows the PRD's own error table: a request
// that is structurally wrong — a non-positive dimension, an aperture that
// cannot fit its wall, a malformed body — is a 400. A request that is
// well-formed but references something that does not exist or does not fit the
// domain — an unknown material, assignments over-covering a surface — is a 422.
func classify(err error) *apiError {
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &apiError{
			Status: http.StatusRequestTimeout, Code: CodeCancelled,
			Msg: "the request was cancelled before the computation finished",
		}
	}

	// A failing scenario keeps its own identity while its cause decides the
	// status, so a client learns both which row failed and why.
	var se *compare.ScenarioError
	if errors.As(err, &se) {
		inner := classify(se.Err)
		inner.Msg = "scenario " + quote(se.Name) + ": " + inner.Msg
		if inner.Detail == nil {
			inner.Detail = map[string]any{}
		}
		inner.Detail["scenario"] = se.Name
		inner.Detail["scenarioIndex"] = se.Index
		return inner
	}

	var de *geom.DimensionError
	if errors.As(err, &de) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeInvalidDimension, Msg: de.Error(),
			Detail: map[string]any{"axis": de.Axis, "value": de.Value},
		}
	}

	var oe *geom.ApertureOverflowError
	if errors.As(err, &oe) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeApertureExceeds, Msg: oe.Error(),
			Detail: map[string]any{
				"wall": string(oe.Wall), "apertureAreaM2": oe.ApertureAreaM2, "wallAreaM2": oe.WallAreaM2,
			},
		}
	}

	// The same client-visible condition as the overflow above — an aperture that
	// cannot fit its wall — so it keeps that code and status; the detail says
	// which dimension it was.
	var afe *geom.ApertureFitError
	if errors.As(err, &afe) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeApertureExceeds, Msg: afe.Error(),
			Detail: map[string]any{
				"index": afe.Index, "wall": string(afe.Wall),
				"dimension": afe.Dimension, "valueM": afe.ValueM, "limitM": afe.LimitM,
			},
		}
	}

	// Two openings placed on top of each other: structurally impossible, so the
	// 400 family, but a distinct code because the fix is to move one of them
	// rather than to shrink either.
	var aoe *geom.ApertureOverlapError
	if errors.As(err, &aoe) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeApertureOverlap, Msg: aoe.Error(),
			Detail: map[string]any{
				"indexA": aoe.IndexA, "indexB": aoe.IndexB, "wall": string(aoe.Wall),
			},
		}
	}

	var ae *geom.ApertureError
	if errors.As(err, &ae) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeInvalidAperture, Msg: ae.Error(),
			Detail: map[string]any{"index": ae.Index},
		}
	}

	var sfe *geom.SurfaceError
	if errors.As(err, &sfe) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeUnknownSurface, Msg: sfe.Error(),
			Detail: map[string]any{"surface": string(sfe.ID)},
		}
	}

	var ume *stats.UnknownMaterialError
	if errors.As(err, &ume) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeUnknownMaterial, Msg: ume.Error(),
			Detail: map[string]any{"materialId": ume.ID},
		}
	}

	var use *stats.UnknownSurfaceError
	if errors.As(err, &use) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeUnknownSurface, Msg: use.Error(),
			Detail: map[string]any{"surface": string(use.Surface)},
		}
	}

	var soe *stats.SurfaceOverflowError
	if errors.As(err, &soe) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeSurfaceOverflow, Msg: soe.Error(),
			Detail: map[string]any{
				"surface": string(soe.Surface), "assignedM2": soe.AssignedM2, "availableM2": soe.AvailableM2,
			},
		}
	}

	var asn *stats.AssignmentError
	if errors.As(err, &asn) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeInvalidAssignment, Msg: asn.Error(),
			Detail: map[string]any{"index": asn.Index, "surface": string(asn.Surface)},
		}
	}

	// A well-formed assignment naming a real surface that has nothing left to
	// treat: the 422 shape, like the rest of the assignment failures above.
	var zse *stats.ZeroAreaSurfaceError
	if errors.As(err, &zse) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeInvalidAssignment, Msg: zse.Error(),
			Detail: map[string]any{"index": zse.Index, "surface": string(zse.Surface)},
		}
	}

	var nae *stats.NoAbsorptionError
	if errors.As(err, &nae) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeNoAbsorption, Msg: nae.Error(),
		}
	}

	var moe *modal.OptionError
	if errors.As(err, &moe) {
		return &apiError{
			Status: http.StatusBadRequest, Code: CodeInvalidFMax, Msg: moe.Error(),
			Detail: map[string]any{"field": moe.Field, "value": moe.Value},
		}
	}

	// A room and a ceiling that together enumerate too much are both individually
	// legal, so this is the 422 case rather than the 400 one: nothing about the
	// request is malformed, it simply asks for more than can be answered.
	var mle *modal.LimitError
	if errors.As(err, &mle) {
		return &apiError{
			Status: http.StatusUnprocessableEntity, Code: CodeAnalysisTooLarge, Msg: mle.Error(),
			Detail: map[string]any{"enumerated": mle.What, "count": mle.Count, "limit": mle.Limit},
		}
	}

	var fe *modal.FieldError
	if errors.As(err, &fe) {
		return &apiError{Status: http.StatusBadRequest, Code: CodeInvalidMode, Msg: fe.Error()}
	}

	var ce *apiError
	if errors.As(err, &ce) {
		return ce
	}

	// Anything unclassified is a bug in this mapping, not a client error.
	return &apiError{
		Status: http.StatusInternalServerError, Code: CodeInternal,
		Msg: "internal error",
	}
}

// writeJSON serialises v with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status line is already sent, so this can only be logged.
		slog.Error("writing response body", "error", err)
	}
}

// writeError maps err and writes the ErrorBody.
func writeError(w http.ResponseWriter, err error) {
	e := classify(err)
	if e.Status >= 500 {
		slog.Error("unclassified error reached the API boundary", "error", err)
	}
	writeJSON(w, e.Status, ErrorBody{Code: e.Code, Message: e.Msg, Detail: e.Detail})
}

func quote(s string) string { return "\"" + s + "\"" }
