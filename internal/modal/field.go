package modal

import (
	"fmt"
	"math"

	"github.com/mburdman/acustics/internal/geom"
)

// Grid defaults and limits for [PressureField].
const (
	DefaultGridSize = 64
	// MinGridSize is 2 because a grid needs at least two samples per axis to
	// have any spatial extent at all.
	MinGridSize = 2
	// MaxGridSize bounds a single request's allocation. At the limit one field
	// is 1024x1024 float64 = 8 MB, which is already generous for a heatmap.
	MaxGridSize = 1024
)

// FieldRequest selects a mode, a horizontal cut plane and a grid resolution.
type FieldRequest struct {
	NX int `json:"nx"`
	NY int `json:"ny"`
	NZ int `json:"nz"`

	// PlaneZM is the height of the horizontal cut. Nil means Lz/2.
	PlaneZM *float64 `json:"planeZM,omitempty"`

	// GridW and GridH are the sample counts along x and y. 0 means
	// DefaultGridSize.
	GridW int `json:"gridW,omitempty"`
	GridH int `json:"gridH,omitempty"`
}

// Plane is a convenience constructor for the optional cut height.
func Plane(z float64) *float64 { return &z }

// Field is the sampled standing-wave pressure distribution of one mode.
type Field struct {
	NX int `json:"nx"`
	NY int `json:"ny"`
	NZ int `json:"nz"`

	FreqHz  float64 `json:"freqHz"`
	Type    Type    `json:"type"`
	PlaneZM float64 `json:"planeZM"`

	GridW int `json:"gridW"`
	GridH int `json:"gridH"`

	// Values is indexed [y][x]. Row 0 is y = 0 and column 0 is x = 0; the last
	// row and column sit exactly on the far walls.
	Values [][]float64 `json:"values"`

	MinValue float64 `json:"minValue"`
	MaxValue float64 `json:"maxValue"`

	// OnNodalPlane reports that the chosen cut lands on a node of the z axis,
	// so the whole field is ~0. This is correct physics, not an error, and the
	// flag exists so a client can say so instead of rendering a blank square
	// that looks like a bug. See ADR 0012.
	OnNodalPlane bool `json:"onNodalPlane"`
}

// nodalEpsilon is the magnitude below which a whole field counts as nodal.
// The z factor is a cosine of an exactly-representable multiple of pi/2, so a
// true node lands within a few ulps of zero and this threshold is nowhere near
// any physically meaningful amplitude.
const nodalEpsilon = 1e-12

// PressureField samples the standing-wave pressure distribution of one mode
// over a horizontal plane:
//
//	p(x,y) = cos(nx·π·x/Lx) · cos(ny·π·y/Ly) · cos(nz·π·z/Lz)
//
// Rigid walls impose a Neumann boundary condition — zero particle velocity and
// therefore a pressure antinode at every wall — which is why this is a product
// of cosines rather than sines. Using sin would place nodes at the walls and
// invert the entire picture.
//
// The result is a product of three cosines, so it already lies in [−1, 1] and
// is returned unscaled. It is deliberately NOT stretched to fill the range; see
// ADR 0012 and [Field.OnNodalPlane].
//
// Every number in a returned Field is finite. A request whose result would not
// be is rejected with a [*FieldError].
func PressureField(r geom.Room, req FieldRequest) (Field, error) {
	if err := r.Validate(); err != nil {
		return Field{}, err
	}
	if req.NX < 0 || req.NY < 0 || req.NZ < 0 {
		return Field{}, &FieldError{
			Reason: fmt.Sprintf("mode indices must be non-negative, got (%d,%d,%d)", req.NX, req.NY, req.NZ),
		}
	}
	if req.NX == 0 && req.NY == 0 && req.NZ == 0 {
		return Field{}, &FieldError{Reason: "(0,0,0) is not a mode"}
	}

	gridW, err := resolveGrid(req.GridW, "gridW")
	if err != nil {
		return Field{}, err
	}
	gridH, err := resolveGrid(req.GridH, "gridH")
	if err != nil {
		return Field{}, err
	}

	z := r.Lz / 2
	if req.PlaneZM != nil {
		z = *req.PlaneZM
		if math.IsNaN(z) || math.IsInf(z, 0) || z < 0 || z > r.Lz {
			return Field{}, &FieldError{
				Reason: fmt.Sprintf("plane z = %v is outside the room's height [0, %v]", z, r.Lz),
			}
		}
	}

	// The z dependence is constant over a horizontal cut, so it is evaluated
	// once and multiplied in.
	zFactor := math.Cos(float64(req.NZ) * math.Pi * z / r.Lz)

	c := r.SpeedOfSound()
	modeType, _ := Classify(req.NX, req.NY, req.NZ)
	f := Field{
		NX: req.NX, NY: req.NY, NZ: req.NZ,
		FreqHz: (c / 2) * math.Sqrt(
			sq(float64(req.NX)/r.Lx)+sq(float64(req.NY)/r.Ly)+sq(float64(req.NZ)/r.Lz)),
		Type:     modeType,
		PlaneZM:  z,
		GridW:    gridW,
		GridH:    gridH,
		Values:   make([][]float64, gridH),
		MinValue: math.Inf(1),
		MaxValue: math.Inf(-1),
	}

	for yi := 0; yi < gridH; yi++ {
		y := float64(yi) * r.Ly / float64(gridH-1)
		yFactor := math.Cos(float64(req.NY) * math.Pi * y / r.Ly)
		row := make([]float64, gridW)
		for xi := 0; xi < gridW; xi++ {
			x := float64(xi) * r.Lx / float64(gridW-1)
			p := math.Cos(float64(req.NX)*math.Pi*x/r.Lx) * yFactor * zFactor
			row[xi] = p
			f.MinValue = math.Min(f.MinValue, p)
			f.MaxValue = math.Max(f.MaxValue, p)
		}
		f.Values[yi] = row
	}

	// Positive, finite dimensions can still be extreme enough to overflow: the
	// frequency to +Inf, or a sample coordinate or phase to +Inf and its cosine
	// to NaN. A NaN sample carries through math.Min and math.Max, so the two
	// extremes stand for every entry of Values.
	if !finite(f.FreqHz) || !finite(f.MinValue) || !finite(f.MaxValue) {
		return Field{}, &FieldError{
			Reason: fmt.Sprintf("result is not finite for room %v x %v x %v and mode (%d,%d,%d): "+
				"the dimensions or mode indices are too extreme to compute",
				r.Lx, r.Ly, r.Lz, req.NX, req.NY, req.NZ),
		}
	}

	f.OnNodalPlane = math.Abs(f.MinValue) < nodalEpsilon && math.Abs(f.MaxValue) < nodalEpsilon
	return f, nil
}

// finite reports whether v is neither NaN nor an infinity.
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func resolveGrid(n int, field string) (int, error) {
	if n == 0 {
		return DefaultGridSize, nil
	}
	if n < MinGridSize || n > MaxGridSize {
		return 0, &FieldError{
			Reason: fmt.Sprintf("%s = %d, must be between %d and %d", field, n, MinGridSize, MaxGridSize),
		}
	}
	return n, nil
}

// FieldError reports a pressure-field request that cannot be honoured.
type FieldError struct {
	Reason string
}

func (e *FieldError) Error() string { return "mode field: " + e.Reason }
