# 0017 — Where an opening sits, and how fast a mode stops ringing

## Status

Accepted. Two additive features for the 3D frontend. One new wire code,
`APERTURE_OVERLAP`, and two new response objects, `placements` and
`modeDamping`. No existing computed value moves; `make validate` reports the
same 78/78/0 before and after.

## Context

The 3D view needs two things the core did not expose, and they fail in opposite
directions if they are added carelessly.

An `Aperture` carried a kind, a width, a height and a wall, and nothing about
*where* on that wall it sat. A renderer could therefore draw the right amount of
door in the wrong place, or — worse — invent a placement rule of its own, at
which point the geometry the user sees and the geometry the core computed would
be two different rooms that agree only by coincidence.

The second gap is the interesting one. The frontend's whole purpose is to make
treatment *visible*, and the obvious way to do that is to make the modes look
different once absorption is added. But the modal analysis returns exactly the
same 92 modes at exactly the same frequencies whether the room is bare concrete
or fully treated, because `Enumerate` reads nothing but `Lx`, `Ly`, `Lz` and
`c`. Faced with that, an implementer has two choices: conclude the feature is
broken, or find the quantity that genuinely does change. Nothing in the API
pointed at the second option.

## Decision

### 1. Aperture position exists, and it is inert

`Aperture` gains two optional fields:

- `offsetM` — distance along the wall from the wall's origin edge to the
  aperture's near edge. The origin edge is the low end of the axis that wall
  spans: `x = 0` for walls A and C, `y = 0` for walls B and D. Stating the
  convention in room coordinates means it needs no notion of which side the
  viewer is standing on, and a renderer can convert once.
- `sillM` — height of the aperture's bottom edge above the floor.

Both are `*float64`, not `float64`. Zero is a *position* — a door on the floor,
a window flush with the origin edge — so "unset" and "zero" have to stay
distinguishable. `Room.TemperatureC` and `stats.Assignment.AreaM2` are pointers
for the same reason.

**Default placement.** Omitted means:

| | `offsetM` | `sillM` |
|---|---|---|
| `DOOR` | centred, `(wallWidth − widthM)/2` | `0` — a door people walk through starts at the floor |
| `WINDOW` | centred, `(wallWidth − widthM)/2` | centred, `(Lz − heightM)/2` |

The rule lives in `geom`, once. `Geometry.Placements()` returns every aperture
resolved to an explicit rectangle, and `/api/analyze` echoes it as `placements`,
so a client draws what the core resolved instead of re-deriving the table above
and drifting from it.

**Position is presentation geometry and provably affects nothing.** The proof is
structural, not incidental: `Aperture.Area()` is `WidthM * HeightM`, and area is
the *only* thing the acoustic core ever reads off an aperture. It feeds
`cutPerWall` and `areaPerKind` in `geom.New`; those feed the net surface areas;
those feed `stats.Compute`. `offsetM` and `sillM` appear in none of that chain.
`modal` never sees an aperture at all.

That argument is asserted rather than trusted.
`TestPositioningTheAperturesChangesNothingButThePlacements` runs the reference
room twice, once bare and once with every opening moved, blanks the `placements`
echo, and compares the two serialised responses **byte for byte**. It also
asserts that the echo itself *did* move, so the test cannot pass against an
implementation that quietly ignores position.

**Position is validated at its position.** `ApertureFitError` already refused an
opening wider than its wall or taller than the room. It now also refuses one
carried off an edge by its own offset, reusing the same type with `Dimension`
extended to `"offsetM"` and `"sillM"`. The `LimitM` it reports is the largest
offset that still fits — `wallWidth − widthM`, not `wallWidth` — because that is
the number the caller has to come under, and reporting it that way meant the
error type needed no new shape and every existing test kept passing.

These two limits are a subtraction, unlike the size limits, so they carry a
`1e-9` slack. A caller who computes "flush with the far edge" as
`wallWidth − widthM` in float64 lands a few ulps either side of it, and
rejecting that is a bug report waiting to happen. A nanometre is below any
dimension a room is described in, so it can absorb nothing but noise. This is
the same argument `internal/stats` already makes for its tolerance on assigned
areas.

### 2. Overlapping apertures are rejected

Once openings have positions, two of them on one wall can be made to intersect.
This is refused, with a typed `*geom.ApertureOverlapError` mapping to
`APERTURE_OVERLAP` / 400.

**The reason is arithmetic, not aesthetic**, and it is worth spelling out
because the fault it prevents is invisible in the one number people check.
This package's governing invariant is that an aperture *relocates* area: the
wall loses exactly the opening's area and the `DOOR` or `WINDOW` surface gains
it. Two overlapping openings subtract their shared region from the wall twice
and add it to the opening surface twice. Take two 1.0 × 1.0 m windows on wall B
sharing 0.5 m²:

| | wall B | window | total |
|---|---|---|---|
| physically | 5.601 m² | 1.500 m² | 7.101 m² |
| as computed | 5.101 m² | 2.000 m² | 7.101 m² |

**`S_total` still balances.** That is exactly what makes the fault hard to
catch: the conservation test this package is built around still passes, every
area is still positive, and nothing looks wrong. Only the split is off — and
0.5 m² has silently moved from painted concrete (α₁₂₅ = 0.01) to single glazing
(α₁₂₅ ≈ 0.35), which moves RT60. A wrong answer that passes the invariant is
worse than one that fails it.

The alternative — accept the overlap and subtract the union — was rejected. It
makes `Aperture.Area()` no longer the area that gets subtracted, which is the
one property everything above depends on, and it would silently reinterpret a
request rather than answer it. Refusing costs the caller one retry and a clear
message naming both indices. Apertures that merely *touch* along an edge are not
an overlap: a door and a sidelight sharing a jamb is a real thing to draw.

Note that two apertures on one wall with no positions given both centre, and so
now collide. That is correct: the defaults are a placement rule, not a licence
to double-count. A caller who wants two windows on one wall has to say where
they are.

### 3. Modal damping, in `internal/damping`

**The sentence this whole feature exists to establish: absorption changes how
fast a mode decays and how wide it is. It does not move the mode's frequency and
it does not change its shape.**

The eigenfrequencies come from `f = (c/2)·√((nx/Lx)² + (ny/Ly)² + (nz/Lz)²)` and
the pressure distribution from `cos·cos·cos`, both of which follow from the
room's dimensions and the rigid-wall boundary condition alone. Carpet does not
appear in either. A visualisation that redraws the standing wave, or slides the
peak along the frequency axis, when treatment is added is showing something that
does not happen — and it will look convincing, which is why this paragraph is
here rather than in a code comment.

What treatment changes is two derived quantities:

**Decay time constant.** `τ = RT60 / (6·ln 10)` seconds. RT60 is the time to
fall 60 dB, which in energy is a factor of 10⁻⁶, so `E(t) = E₀·e^(−t/τ)` with
that τ. Pressure is the square root of energy, so the pressure envelope decays
at half the rate: `e^(−δt)` with `δ = 1/(2τ) = 3·ln(10)/RT60`. Energy falls by
1/e in τ, the pressure envelope in 2τ. Both readings of the same number, and
worth keeping straight when animating one or the other.

**Modal bandwidth.** `Δf = 2.2 / RT60` Hz, the half-power (−3 dB) width. Not an
empirical fit: a resonance decaying as `e^(−δt)` has a half-power width of `δ/π`
hertz, and substituting δ from above gives `3·ln(10)/(π·RT60) = 2.1994/RT60`.
The literature rounds it to 2.2 and so does this package.

The two are therefore one damping stated twice — `Δf = 1/(2π·τ)` holds exactly
at the unrounded constant, and to 0.054% at 2.2. A test asserts that relation
independently of the fixed values, so a change to either constant alone fails.

For the reference room: untreated, RT_mid 2.785 s gives τ ≈ 202 ms and
Δf ≈ 0.79 Hz; optimally treated, 0.448 s gives τ ≈ 32 ms and Δf ≈ 4.9 Hz. Six
times faster and six times broader — the difference the animation exists to
show.

**Band selection.** A mode uses the RT60 of the octave band containing its
frequency. Octave edges run `f_c/√2` to `f_c·√2`, lower inclusive and upper
exclusive so the six bands partition rather than disagree at their boundaries.
The 125 Hz band therefore covers 88.4–176.8 Hz and the grid as a whole
88.4–5656.9 Hz.

**The sub-125 Hz case is marked, not hidden.** The reference room's first axial
mode is 57.17 Hz. For a room this size that is not an edge case — it is most of
the modal regime, all of it below the lowest band the catalog covers. Those
modes are clamped to the 125 Hz band and flagged `outOfBandRange: true`, with
`rt60S` reporting the borrowed figure explicitly so an entry is self-describing.
ADR [0002](0002-two-regime-architecture.md) already records that statistical
RT60 at 125 Hz is outside the model's domain for a room this size; this flag
carries the same caveat one level further, to the modes that borrow it. The
alternative — extrapolating a 57 Hz RT60 from a 125 Hz figure — would invent
precision the model does not have, and the alternative to *that* — omitting the
figure — would leave the frontend with nothing to animate for the modes that
matter most. Clamping and saying so is the honest third option. Frequencies
above 5656.9 Hz are clamped to the 4 kHz band and carry the same flag; `band`
says which end.

**Where it lives.** A new package, `internal/damping`. It cannot live in
`internal/modal`, which knows only geometry and must stay that way — it has no
business importing `material` or `stats`. It does not belong in `internal/stats`
either, which knows nothing about modes. `damping` imports only `internal/octave`
and takes a frequency and an RT60 vector, so it is testable with no room at all;
`internal/engine` is where the two halves already meet and is what assembles the
per-mode list. Neither regime learns about the other.

`Eyring` is the vector used, not Sabine. The two are never blended (ADR
[0006](0006-validation-strategy.md)), so one has to be named, and the response
already states its regime boundary in Eyring's terms.

`damping.For` returns a typed `*InputError` rather than a zero value for a
non-positive or non-finite RT60. Both formulas divide by RT60, and `Inf`/`NaN`
cannot be serialised — `encoding/json` refuses them — so the alternative to an
error is a truncated response body rather than a wrong number. Every path there
is an internal inconsistency, not a client mistake, so it is deliberately left
unmapped in `api.classify` and surfaces as the 500 it is.

## Consequences

- Two optional request fields. Omitting them is valid and always was: the PRD
  reference room supplies neither and its goldens are unmoved.
- Two additive response objects on `/api/analyze`: `placements` (omitted when
  the room has no apertures) and `modeDamping` (parallel to `modes`, entry *i*
  describes mode *i*, with `freqHz` echoed so the pairing can be checked rather
  than assumed). `/api/compare` accepts the position fields but has nowhere to
  echo them — its response is a table of reverberation times by design.
- One new wire code, `APERTURE_OVERLAP` / 400. Like `ANALYSIS_TOO_LARGE` before
  it (ADR [0016](0016-bounded-inputs-at-the-modal-boundary.md)), PRD §B7's error
  table does not list it, because that table enumerates the cases B7 was
  specified against and this condition could not arise before apertures had
  positions.
- A new package with no dependencies outside `internal/octave`.
- `ApertureFitError.Dimension` now takes four values instead of two. A client
  switching on it exhaustively will need the two new cases; one switching on the
  error *code* is unaffected, which is why the code is unchanged.
- `modeDamping` is one object per mode. At the default 300 Hz ceiling that is 92
  entries, a few kilobytes. At a ceiling near `modal.MaxModes` it is ten
  thousand — bounded by the same limit, but a caller pushing that ceiling should
  expect the response to grow with it.
- The damping figures inherit every caveat of the RT60 they came from. They are
  a restatement of the statistical result, not a second opinion on it: if Eyring
  is wrong for this room at 125 Hz, τ and Δf are wrong there by exactly the same
  factor.
