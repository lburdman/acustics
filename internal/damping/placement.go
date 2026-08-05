package damping

import (
	"math"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/octave"
)

// AdmittanceFromAlpha is the 1/8 in Re(beta) = alpha/8, the specific normalised
// wall admittance a random-incidence absorption coefficient implies while it is
// small.
//
// Derivation, because the factor is the whole argument and the literature quotes
// two different ones. A locally reacting surface of specific normalised
// admittance beta = 1/zeta reflects a plane wave arriving at angle theta with
//
//	R(theta) = (cos(theta) - beta) / (cos(theta) + beta)
//
// so, writing xi = Re(beta),
//
//	alpha(theta) = 1 - |R|^2 = 4*xi*cos(theta) / (cos^2(theta) + 2*xi*cos(theta) + |beta|^2)
//
// which for xi << cos(theta) is 4*xi/cos(theta). At NORMAL incidence that is
// alpha = 4*xi, i.e. beta = alpha/4. But the coefficients in an absorption
// catalog — the ones internal/material carries and Sabine's formula consumes —
// are RANDOM incidence, and Paris' law integrates the above over a hemisphere:
//
//	alpha_random = integral of alpha(theta)*sin(2*theta) dtheta, 0..pi/2
//	             = 8*xi * integral of sin(theta) dtheta, 0..pi/2  =  8*xi
//
// so beta = alpha/8 for the alpha this project actually stores. Kuttruff, Room
// Acoustics section 2.5, gives the same alpha_uniform ~= 8*Re(beta) for
// |beta| << 1.
//
// The factor of two between the two readings is not cosmetic and is not a matter
// of taste: with alpha/4 every oblique mode of a uniformly treated room comes out
// damped exactly twice as fast as Sabine, and with alpha/8 it comes out damped
// exactly as fast as Sabine. See [Distribution.Delta] and ADR 0021.
const AdmittanceFromAlpha = 1.0 / 8.0

// Patch is absorption of one coefficient over part of one surface.
//
// Position is optional and that is the whole compatibility story: a patch
// without one is spread uniformly over its surface, which is exactly what the
// statistical layer has always assumed, so a plan that positions nothing gets
// today's answer. A patch with one sits where it says it sits, and the mode-shape
// average is taken over that rectangle instead of over the whole face.
//
// AreaM2 remains authoritative for how much absorption there is even when
// Position is set. The two are not required to agree: the statistical layer
// rounds areas and hands the last patch of a fully covered surface the exact
// remainder (ADR 0009), so a rectangle's width times its height can differ from
// the area in the last digits. Reading the amount from AreaM2 and only the
// *shape* from Position keeps one number in charge of one thing.
type Patch struct {
	// Surface must be one of the six faces of the box. An opening has no face of
	// its own; see [geom.Room.Frame].
	Surface geom.SurfaceID

	// AreaM2 is how much of that surface this patch covers.
	AreaM2 float64

	// Alpha is the surface's random-incidence absorption coefficient in the band
	// being evaluated.
	Alpha float64

	// Position is the rectangle the patch occupies, in the surface's own
	// coordinates. Nil means "spread over the whole surface".
	Position *geom.Rect
}

// placed is a Patch resolved against its surface: the rectangle to integrate
// over, the two room axes that rectangle's coordinates run along, and a single
// scalar carrying both the absorption coefficient and the dilution of the
// patch's area over that rectangle.
type placed struct {
	u, v   geom.Axis
	rect   geom.Rect
	weight float64
}

// Distribution is a room's absorption resolved to rectangles, ready to be
// integrated against any mode shape.
//
// Build it once per octave band and evaluate it for every mode: the integrals
// below are closed form, so a mode costs a handful of sines and nothing is
// cached or approximated.
type Distribution struct {
	lengthM         [3]float64
	speedOfSoundMps float64
	patches         []placed
	positioned      bool
}

// NewDistribution resolves patches against the room.
//
// Every patch is checked here rather than at each mode: a malformed rectangle
// would otherwise surface as a strange number in one mode's damping instead of
// as a refusal of the request that contained it.
func NewDistribution(r geom.Room, patches []Patch) (Distribution, error) {
	if err := r.Validate(); err != nil {
		return Distribution{}, err
	}
	d := Distribution{
		lengthM:         [3]float64{r.Lx, r.Ly, r.Lz},
		speedOfSoundMps: r.SpeedOfSound(),
		patches:         make([]placed, 0, len(patches)),
	}
	for i, p := range patches {
		f, err := r.Frame(p.Surface)
		if err != nil {
			return Distribution{}, &PatchError{
				Index: i, Surface: p.Surface,
				Reason: "is not one of the room's six faces, so a rectangle on it has no meaning",
			}
		}
		if math.IsNaN(p.AreaM2) || math.IsInf(p.AreaM2, 0) || p.AreaM2 < 0 {
			return Distribution{}, &PatchError{
				Index: i, Surface: p.Surface,
				Reason: "areaM2 must be a non-negative finite number",
			}
		}
		if math.IsNaN(p.Alpha) || p.Alpha < 0 || p.Alpha > 1 {
			return Distribution{}, &PatchError{
				Index: i, Surface: p.Surface,
				Reason: "alpha must lie in [0, 1]",
			}
		}
		if p.AreaM2 == 0 {
			// Nothing to integrate. Dropped rather than refused, for the same
			// reason internal/stats drops a zero-area assignment: it is a no-op,
			// not a mistake.
			continue
		}

		rect := geom.Rect{WidthM: f.USpanM, HeightM: f.VSpanM}
		if p.Position != nil {
			rect = *p.Position
			if !f.Contains(rect) {
				return Distribution{}, &PatchError{
					Index: i, Surface: p.Surface,
					Reason: "position must be a rectangle of positive extent lying inside the surface",
				}
			}
			d.positioned = true
		}
		d.patches = append(d.patches, placed{
			u: f.U, v: f.V, rect: rect,
			weight: p.Alpha * p.AreaM2 / rect.AreaM2(),
		})
	}
	return d, nil
}

// Positioned reports whether any patch carried a position.
//
// This is the switch the engine reads. A distribution that positions nothing
// describes exactly the room the statistical layer already described, so there
// is nothing the modal integral can tell a caller that the band figure does not
// — and running it anyway would move every existing number for no new
// information. See ADR 0021.
func (d Distribution) Positioned() bool { return d.positioned }

// Delta returns the mode's damping constant in s^-1: the rate at which its
// pressure envelope decays, e^(-delta*t).
//
// # The physics
//
// For a rigid-ish, locally reacting boundary the perturbed eigenvalue follows
// from Green's identity. Writing psi_n for the rigid-wall eigenfunction and
// beta for the specific normalised admittance, the boundary condition
// dp/dn = -j*k*beta*p gives, to first order in beta,
//
//	k^2 - k_n^2 = j*k * (surface integral of beta*psi_n^2) / (volume integral of psi_n^2)
//
// and hence, with omega = c*k, an imaginary part of omega equal to
//
//	delta_n = (c/2) * (surface integral of Re(beta)*|psi_n|^2 dS)
//	                / (volume  integral of |psi_n|^2 dV)
//
// Substituting Re(beta) = alpha/8 ([AdmittanceFromAlpha]) gives the form this
// method evaluates,
//
//	delta_n = (c/16) * (integral over S of alpha(r)*|psi_n(r)|^2 dS)
//	                 / (integral over V of |psi_n(r)|^2 dV)
//
// which says the only thing worth saying about placement: absorbed power is the
// overlap of absorption with the mode's own pressure distribution. The same
// panel at a pressure antinode does far more than at a node, and a corner is an
// antinode of every mode at once.
//
// # Why it is exact arithmetic and not quadrature
//
// psi_n is cos(nx*pi*x/Lx)*cos(ny*pi*y/Ly)*cos(nz*pi*z/Lz), so both integrals
// separate into one-dimensional integrals of cos^2 over an interval, and those
// are elementary — see [meanSquareOver]. Every wall of the box is a pressure
// antinode of every mode, cos(n*pi) being +/-1, so the factor contributed by the
// axis a surface faces along is exactly 1 and drops out. Nothing here is
// sampled, so nothing here has a grid to be wrong about.
//
// # What it reduces to
//
// With alpha uniform over every surface, every oblique mode comes out at
// c*alpha*S/(8*V), which is exactly the Sabine decay constant 3*ln(10)/RT60 for
// that alpha. Axial and tangential modes come out lower, because they graze
// four or two of the six surfaces. Since the modal density is dominated by
// oblique modes wherever the statistical model applies at all, the aggregate is
// Sabine. That is asserted in the tests, not hoped for.
func (d Distribution) Delta(nx, ny, nz int) (float64, error) {
	if nx < 0 || ny < 0 || nz < 0 {
		return 0, &InputError{
			Field: "modeIndex", Value: float64(min(nx, ny, nz)),
			Reason: "mode indices must be non-negative",
		}
	}
	if nx == 0 && ny == 0 && nz == 0 {
		return 0, &InputError{
			Field: "modeIndex", Value: 0,
			Reason: "(0,0,0) is the static pressure case, not a mode",
		}
	}
	n := [3]int{nx, ny, nz}

	// The volume normaliser. Each factor is L for a zero index and L/2
	// otherwise, so this is V times 2^-(number of non-zero indices).
	vol := 1.0
	for a := 0; a < 3; a++ {
		vol *= coverage(n[a], d.lengthM[a], 0, d.lengthM[a])
	}
	if vol <= 0 {
		return 0, &InputError{
			Field: "volume", Value: vol,
			Reason: "the mode's mean square pressure over the room is not positive",
		}
	}

	surf := 0.0
	for _, p := range d.patches {
		u := coverage(n[p.u], d.lengthM[p.u], p.rect.OffsetM, p.rect.OffsetM+p.rect.WidthM)
		v := coverage(n[p.v], d.lengthM[p.v], p.rect.SillM, p.rect.SillM+p.rect.HeightM)
		surf += p.weight * u * v
	}

	delta := d.speedOfSoundMps * AdmittanceFromAlpha * surf / (2 * vol)
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 {
		return 0, &InputError{
			Field: "delta", Value: delta,
			Reason: "no positive finite damping: the room has no absorption this mode can see",
		}
	}
	return delta, nil
}

// ForMode returns the damping of one mode, with tau and the bandwidth derived
// from where the absorption actually sits rather than from the band's
// reverberation time.
//
// rt60 is still required, and still selects the band: it is what [Mode.Band],
// [Mode.BandHz], [Mode.BandRT60S] and [Mode.OutOfBandRange] report, so an entry
// stays self-describing and a client can show the statistical figure the modal
// one departs from. The band value is not used to derive tau on this path.
func (d Distribution) ForMode(nx, ny, nz int, freqHz float64, rt60 octave.Values) (Mode, error) {
	m, err := For(freqHz, rt60)
	if err != nil {
		return Mode{}, err
	}
	delta, err := d.Delta(nx, ny, nz)
	if err != nil {
		return Mode{}, err
	}
	rt := ReverberationTime(delta)
	m.Source = Placed
	m.RT60S = rt
	m.DeltaPerS = delta
	m.TauS = Tau(rt)
	m.BandwidthHz = Bandwidth(rt)
	return m, nil
}

// coverage returns the integral of cos^2(n*pi*u/L) du from a to b: the
// mode-shape weighting of a strip of one axis.
//
// For n = 0 the eigenfunction is flat and the integral is the interval's own
// length. For n >= 1,
//
//	integral = (b-a)/2 + (L/(4*n*pi)) * [ sin(2*n*pi*b/L) - sin(2*n*pi*a/L) ]
//
// which over a whole axis, a = 0 and b = L, collapses to L/2 — the familiar
// mean square of a cosine. Both are exact; there is no quadrature anywhere in
// this package.
//
// The result is clamped at zero. It is non-negative analytically, being the
// integral of a square, but a narrow strip straddling a node computes as the
// difference of two nearly equal terms and can land a few ulps below it.
func coverage(n int, lengthM, a, b float64) float64 {
	if n == 0 {
		return math.Max(0, b-a)
	}
	k := float64(n) * math.Pi / lengthM
	return math.Max(0, (b-a)/2+(math.Sin(2*k*b)-math.Sin(2*k*a))/(4*k))
}

// MeanSquare returns the average of cos^2(n*pi*u/L) over [fromM, toM] — the
// mode-shape intensity a strip of that extent sees, on a scale where 1 is a
// perfect antinode and 0 a perfect node.
//
// It is [coverage] divided by the interval's length, and it is exported because
// that ratio is the quantity worth reading on its own: it is what makes a corner
// patch and a mid-wall patch of the same area comparable, and it is the factor
// by which moving a panel changes what that panel does. Over a whole axis it is
// 1 for n = 0 and 1/2 otherwise.
func MeanSquare(n int, lengthM, fromM, toM float64) float64 {
	if toM <= fromM {
		return 0
	}
	return coverage(n, lengthM, fromM, toM) / (toM - fromM)
}
