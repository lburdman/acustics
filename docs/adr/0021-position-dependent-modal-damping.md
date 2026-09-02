# 0021 — Where the absorption sits decides which modes it damps

## Status

Accepted. Extends the modal damping of
[0017](0017-aperture-position-and-modal-damping.md) with the one input it never
had: position. Keeps that ADR's rule that absorption never moves an
eigenfrequency, and keeps the two-regime split of
[0002](0002-two-regime-architecture.md) — the statistical layer is unchanged and
gains nothing. One optional request field, `assignments[].position`; three
additive fields on each `modeDamping[]` entry. No existing computed value moves;
`go run ./cmd/validate` reports the same 78 gating checks, 0 failing, before and
after, and no golden was regenerated.

## Context

`damping.For(freqHz, rt60)` derives a mode's `τ` and `Δf` from the octave band's
reverberation time and nothing else. Every mode in a band therefore gets the same
damping, and *where* the absorption sits is not in the input, so it cannot be in
the output. A user drags a bass trap from the middle of a wall into a corner and
the response is byte-identical.

That is wrong in a way that matters, and it is wrong in exactly the direction
that makes the tool useless for the decision people actually face. Absorbed power
for mode *n* is the overlap of the absorption with **that mode's own pressure
distribution**: a panel at a pressure antinode does far more work than the same
panel at a node, where the mode has no pressure to give it. A corner is an
antinode of every mode at once, which is the entire reason real bass traps go
there — and the model could not say so.

The statistical layer is not the place to fix it. Sabine and Eyring integrate
area times α over the room and are *defined* by the assumption that it does not
matter where that area is; a diffuse field has no position. Position is a modal
quantity and belongs in the modal half of ADR 0002.

## Decision

### 1. The damping constant, derived

Take the rigid-wall eigenfunctions as the unperturbed basis and treat the wall
admittance as a small perturbation — Morse & Ingard §9.4, Kuttruff ch. 3.

A locally reacting boundary of specific normalised admittance `β` imposes, for
`p ∝ e^{jωt}` and `n` the outward normal,

    ∂p/∂n = −jωρ₀u_n = −j·k·β·p

Let `ψ_n` be the rigid-wall eigenfunction, `∇²ψ_n + k_n²ψ_n = 0` with
`∂ψ_n/∂n = 0`, and `ψ ≈ ψ_n` the perturbed one at wavenumber `k`. Green's
identity over the room gives

    ∫_V (ψ_n∇²ψ − ψ∇²ψ_n) dV = ∮_S (ψ_n ∂ψ/∂n − ψ ∂ψ_n/∂n) dS

The left side is `(k_n² − k²)∫ψψ_n dV`; the second term on the right vanishes by
the rigid-wall condition. To first order,

    k² − k_n² = j·k · (∮_S β|ψ_n|² dS) / (∫_V |ψ_n|² dV)

and with `k² − k_n² ≈ 2k_nΔk` and `ω = ck`, the imaginary part of `ω` — the rate
at which the pressure envelope decays as `e^{−δt}` — is

    δ_n = (c/2) · (∮_S Re(β)·|ψ_n|² dS) / (∫_V |ψ_n|² dV)

This agrees with the brief's form. The constant in front of it does not, and the
difference is a factor of two.

### 2. β = α/8, not α/4, and the aggregate is what decides it

**This is the one place this implementation departs from the brief, and it is
deliberate.**

For a locally reacting surface of specific normalised admittance `β = 1/ζ`, a
plane wave at incidence angle `Θ` reflects with

    R(Θ) = (cos Θ − β)/(cos Θ + β)
    α(Θ) = 1 − |R|² = 4ξ·cos Θ / (cos²Θ + 2ξ·cos Θ + |β|²),   ξ = Re β

which for `ξ ≪ cos Θ` is `4ξ/cos Θ`. At **normal** incidence that is `α = 4ξ`,
i.e. `β = α/4` — the brief's relation, and correct for a normal-incidence
coefficient. But the α values this project stores are **random incidence**: they
are the coefficients absorption catalogs publish, the ones `internal/material`
carries, and the ones Sabine's formula consumes. Paris' law integrates the above
over a hemisphere:

    α_random = ∫₀^{π/2} α(Θ)·sin 2Θ dΘ = 8ξ·∫₀^{π/2} sin Θ dΘ = 8ξ

so `β = α/8` for the α actually in hand. Kuttruff §2.5 gives the same
`α_uniform ≈ 8·Re β` for `|β| ≪ 1`.

The factor of two is not a matter of taste, and the brief itself names the test
that settles it: **in aggregate the statistical result must be recovered**. With
uniform α, every axis of an oblique mode contributes the same `cos²` average of
½ on the surface as in the volume, the geometry cancels, and

    δ_oblique = c·α·S/(8·V)

which is exactly `3·ln(10)/RT60` for Sabine's `RT60 = 24·ln(10)·V/(c·S·α)`.
**Exactly** — measured relative difference below `1e−12` across four rooms and
four α values, including a cube and a room at 25 °C where `c` is not the default.
With `β = α/4` every one of those numbers comes out at precisely twice the
Sabine value, in every band, in every room. The physical cross-check points the
same way: a pure axial ray in the reference room reflects `c/Lx = 114` times a
second against the diffuse field's `c·S/(4V) = 186`, so an axial mode must decay
*more slowly* than the statistical average. Under `β = α/8` it does, at 0.654 of
it. Under `β = α/4` it comes out at 1.31 times the diffuse rate — faster than
diffuse, and faster than a ray that only ever meets two of the six surfaces
head-on could possibly manage.

The implementation therefore evaluates

    δ_n = (c/16) · (∮_S α(r)·|ψ_n(r)|² dS) / (∫_V |ψ_n(r)|² dV)

`damping.AdmittanceFromAlpha` holds the 1/8 and carries the derivation above in
its doc comment, because a bare `0.125` in an expression is exactly the kind of
constant that gets "corrected" by the next reader.

### 3. Both integrals are closed form. Nothing is sampled.

`ψ_n = cos(nx·πx/Lx)·cos(ny·πy/Ly)·cos(nz·πz/Lz)` separates, so both integrals
reduce to one-dimensional integrals of `cos²` over an interval:

    ∫_a^b cos²(n·πu/L) du = b − a                                    for n = 0
                          = (b−a)/2 + (L/(4nπ))·[sin(2nπb/L) − sin(2nπa/L)]  for n ≥ 1

Over a whole axis that is `L` for `n = 0` and `L/2` otherwise, which is the
familiar mean square of a cosine. So:

- the **volume** integral is the product of three such factors over `[0, L]`,
  i.e. `V·2^−(number of non-zero indices)`;
- a **rectangular patch** on any of the six faces is the product of two such
  factors over its own sub-intervals. The third factor — the axis the face
  faces along — is `cos²(n·π·0/L) = 1` at the near wall and `cos²(nπ) = 1` at the
  far one, exactly, because every wall of a rigid box is a pressure antinode of
  every mode. It is written as the literal 1 rather than computed, so it cannot
  arrive as 0.99999999.

There is no quadrature anywhere in `internal/damping`, and therefore no grid to
be wrong about. The only numerical guard is a clamp of each 1-D integral at zero:
it is non-negative analytically, being the integral of a square, but a narrow
strip straddling a node is computed as the difference of two nearly equal sines
and can land a few ulps below.

### 4. Position is optional, and omitting it is bit-for-bit today's answer

`stats.Assignment` gains `Position *geom.Rect`, and the matching `api.Assignment`
DTO gains the same field under `position`. A `geom.Rect` is
`{offsetM, sillM, widthM, heightM}` — **the same four numbers, named the same
way, that already position an aperture**, in the surface's own `(u, v)` frame:

|              | u                  | v                  |
|--------------|--------------------|--------------------|
| `WALL_A`, `WALL_C` | x, spanning Lx | z, spanning Lz |
| `WALL_B`, `WALL_D` | y, spanning Ly | z, spanning Lz |
| `FLOOR`, `CEILING` | x, spanning Lx | y, spanning Ly |

The client already models a panel this way (`web/js/state.js`), so a page that
can place a door can place a trap with no second vocabulary. `geom.Frame` fixes
which of each facing pair sits at the low end of its axis — `WALL_A` at `y = 0`,
`WALL_B` at `x = 0` — which had never been written down because nothing needed
it until a rectangle on a surface had to become a rectangle in the room.

**The compatibility rule is a switch, not a blend.** If no assignment in the plan
carries a position, every mode takes the route it has always taken:
`damping.For(freqHz, rt60)`, band RT60, one answer per band. The response is
identical, field by field, and `TestAPlanThatPositionsNothingIsUntouched`
compares it against a freshly computed `damping.For` for every mode rather than
against a stored copy. If *any* assignment carries a position, every mode takes
the modal integral. There is no threshold, no interpolation and no partial
adoption: the caller opts in by supplying the information the second route needs.

Within the modal route, an unpositioned patch is not a special case in the
arithmetic. It is the positioned case with the surface's own rectangle — the mean
square is taken over the whole face and diluted by `areaM2/faceArea`. That is
what "spread over the surface" has always silently meant, and
`TestAPatchCoveringAWholeSurfaceEqualsAnUnpositionedOne` asserts the two produce
the identical float.

**`areaM2` stays in charge of how much, `position` only of where.** The two are
allowed to disagree in their last digits, because the statistical layer rounds
patch areas and hands the last patch of a fully covered surface the exact
remainder (ADR [0009](0009-partial-area-assignment-resolution.md)). The weight of
a patch is `areaM2 · ⟨ψ_n²⟩_rect`, so one number governs the amount and the other
only the shape. An omitted `areaM2` *with* a position takes the rectangle's own
area — a caller who has drawn a rectangle has already stated its area, and making
them state it twice is how the two drift apart.

### 5. Openings hand their absorption back to the wall that holds them

A `DOOR` or `WINDOW` surface is not a face of the box. Its area was relocated out
of a wall (ADR 0008, ADR 0017), and one `DOOR` surface aggregates every door the
room has, possibly on different walls — so "the rectangle of the DOOR surface"
names nothing, and `geom.Room.Frame` deliberately refuses it. An assignment
carrying a position on `DOOR` or `WINDOW` is refused as an
`INVALID_ASSIGNMENT`/422, with the existing error type and code.

Instead, `internal/engine` splits an opening's absorption across the walls that
host it in proportion to aperture area, and spreads each share over that wall's
**gross** rectangle, exactly as an unpositioned patch. Two properties follow, and
both are load-bearing:

- **The six faces stay exactly tiled in the mode-weighted sense.** Every patch on
  a wall — its own finish plus the fractions handed back from its openings — sums
  to that wall's gross area, so uniform absorption integrates to the whole face
  and the Sabine recovery holds for a room with openings just as for one without.
  `TestARoomWithOpeningsStillRecoversTheStatisticalAnswer` runs the reference room
  with its door and window and checks every oblique mode against the response's
  own Sabine RT60.
- **An aperture's position stays inert.** Nothing in the chain reads a
  `Placement`'s offset or sill, only which wall it is on and how large it is, so
  ADR 0017's rule survives unconditionally rather than becoming "except on the
  modal route". Asserted by `TestAnAperturesOwnPositionStillChangesNothing`.

The price is stated in the limits below: an open door does not yet earn corner
credit for being in a corner.

### 6. Where the code lives

The computation goes in `internal/damping`, which already owns "how fast does a
mode decay". It cannot go in `internal/modal`, which knows only geometry and must
stay that way; it cannot go in `internal/stats`, which knows nothing about modes;
and a new package would split one question — *what damps this mode* — across two,
leaving `Tau` and `Bandwidth` on one side of a seam from the thing that now
computes their argument.

`internal/damping` therefore gains a dependency on `internal/geom`, where ADR
0017 recorded it as depending on `internal/octave` alone. `geom` has no
dependencies of its own, the seam stays acyclic, and the alternative — restating
room dimensions and surface identity in `damping`'s own vocabulary — would mint a
second geometry for the core to keep in step with. `damping` still imports
neither `material` nor `stats`, so `Distribution` is testable with a room, a
handful of rectangles and no catalog at all.

`internal/engine` remains where the two regimes meet: it reads α per band off the
catalog, turns `stats.Result.Breakdown` into `damping.Patch` values, and builds
one `Distribution` per octave band.

### 7. The wire

`modeDamping[i]` gains three fields and keeps every one it had:

- **`source`** — `"BANDED"` or `"PLACED"`, which route produced the figures.
- **`bandRT60S`** — the octave band's statistical RT60, always. On the banded
  route it equals `rt60S`; on the placed route it is the figure `rt60S` departs
  from, so a client can show both without a second request.
- **`deltaPerS`** — `δ`, the pressure envelope's decay rate in s⁻¹. It is the
  quantity the modal calculation produces first, and it is `3·ln(10)/rt60S` on
  either route.

`rt60S`, `tauS` and `bandwidthHz` keep their meaning exactly — "the reverberation
time these were derived from", and the two figures derived from it — which is why
the client needs no change to *read* the new physics: `tauS` and `bandwidthHz`
simply start differing between modes in one band. `τ = RT60/(6·ln 10)` and
`Δf = 2.2/RT60` are unchanged and still the single definition; the placed route
computes `δ`, converts to an effective `RT60 = 3·ln(10)/δ`, and calls the same
two functions, so `Δf = 1/(2πτ)` still holds to the same 0.054%.

## Validation

Every number below is asserted in a test, not recorded here from a run.

**The aggregate recovers Sabine.** With uniform α over every surface:

| mode | δ / δ_Sabine |
|---|---|
| oblique, any indices | **1.000000000000** (exact, rel. < 1e−12) |
| tangential yz | 0.846239 |
| tangential xz | 0.829154 |
| tangential xy | 0.824607 |
| axial z | 0.675393 |
| axial y | 0.670846 |
| axial x | 0.653761 |

Only oblique modes sit exactly at Sabine; axial and tangential modes are damped
less, because they graze four or two of the six surfaces. The oblique share of
the census grows with frequency, so the **mode-averaged** damping climbs towards
Sabine from below:

| f_max | modes | oblique share | mean δ / δ_Sabine |
|---|---|---|---|
| 300 Hz | 92 | 40.2% | 0.876436 |
| 600 Hz | 594 | 62.6% | 0.929636 |
| 1200 Hz | 4274 | 79.3% | 0.963157 |

That is the two-regime architecture holding: the two models agree exactly where
both are meant to be read — above the Schröder frequency, where the census is
almost all oblique — and differ exactly where the modal one is the only one worth
reading.

**The axial closed form.** For the (1,0,0) mode with uniform α the integral gives

    δ = (c·α/8)·(2·Ly·Lz + Lx·Lz + Lx·Ly)/V

against the Sabine equivalent `(c·α/8)·2·(LxLy + LyLz + LzLx)/V`: the two walls
the mode bounces between count **double**, being its antinodes, and the four it
grazes count once. Reproduced to zero relative error. (The brief's version of the
same algebra reads `(c·α/4)` throughout, consistent with its `β = α/4`; the shape
factor is identical and only the scalar differs — see §2.)

**Node versus antinode.** A 0.6 m square on the floor of the reference room,
against the (1,0,0) mode:

| patch | mean square pressure seen | |
|---|---|---|
| centred on the nodal plane at x = Lx/2 | 0.03226 | |
| pressed against the x = 0 antinode | 0.87841 | **27.2× the damping** |

and the ratio diverges as the patch shrinks onto the node — 118× at 0.3 m,
1091× at 0.1 m — because a point on a nodal plane absorbs nothing at all.

**Corners.** The claim that survives is sharper than "a corner beats mid-wall",
and the loose version is false, so both are pinned by tests.

- *What holds.* A corner patch never does worse than spreading the same area over
  the whole surface, **for every mode**, while the patch is no longer than a
  quarter of that mode's wavelength on each axis. The bound is exact: the mean
  square over `[0, w]` is `½ + sin(2kw)/(4kw)`, at or above the axis average of ½
  exactly while `2kw ≤ π`. Measured over the reference room's 92 modes at patch
  sizes 0.30, 0.20 and 0.10 m: minimum ratio **1.000000**, tight at 0.30 m, which
  is `Lx/(2·5)` for the (5,0,0) mode.
- *What does not.* "A corner damps every mode more than the same patch mid-wall"
  fails for a patch of finite size. The mean square is maximised when a strip is
  **centred** on an antinode, not when it starts on one, and the middle of a
  surface is an antinode of every even-indexed mode. Measured worst case for a
  0.6 m square: **0.4325** at mode (4,2,1).
- *Why corners anyway.* Averaged over the 92 modes the corner patch does **1.855
  times** the work of the mid-floor one, and on the mode each serves worst,
  **126 times** as much — the mid-floor patch being worse than not positioning it
  at all by a factor of nearly 200 (ratio 0.005114) for the mode whose node it
  straddles. A trap that helps every mode somewhat beats one that helps half of
  them twice over and the other half not at all. End to end, four 0.4 × 1.5 m
  `foam_100` traps in the four vertical corners against the same four panels
  mid-wall: worst-mode `τ` 230 ms versus 270 ms.

**Nothing pathological.** Positivity and finiteness of `δ`, `RT60`, `τ` and `Δf`
are asserted over every mode of the reference room for a fully absorbing room, a
single square centimetre of absorption in a corner, a patch of α = 0 beside one
that absorbs, and a patch pressed into the lowest mode's nodal plane. A room with
α = 0 everywhere is refused with a typed error rather than returned as an
infinity `encoding/json` cannot write — the same argument ADR 0017 made for
`damping.For`. Degenerate inputs: a zero-area patch is dropped as the no-op it is
(and cannot make a distribution count as positioned), a rectangle of zero extent
is refused, and a rectangle covering an entire face equals not positioning at all.

## Limits

**First-order perturbation, so small α.** The whole derivation assumes `ψ ≈ ψ_n`
and drops terms of order `β²`. It is a genuine small-α theory and it degrades
smoothly rather than failing loudly, which is the dangerous kind.

**The linear admittance relation is deliberately kept beyond its own accuracy.**
The exact random-incidence coefficient of a locally reacting surface of real
admittance β is

    α_random(β) = 8β·[ 1 + β − β²/(1+β) − 2β·ln(1 + 1/β) ]

whose bracket is 1 only in the limit. At β = 0.0125 it is 0.90, so `α = 8β`
overstates the true coefficient by about 11% already at α ≈ 0.1. We keep the
linear form anyway, for a reason that is architectural rather than lazy: **it is
the same linearisation Sabine's own formula rests on**, and departing from it
would make the modal layer disagree with the statistical one for a uniformly
treated room — the one case where the two must agree, and the case §Validation
uses to fix the constant at all. The absolute level of a modal `τ` at high α
inherits that error; the *relative* statements the feature exists to make — this
mode against that one, this placement against that one — do not, because the
error is common to both sides of every comparison.

**α = 1 is outside the model, and is not clamped.** No real locally reacting
admittance produces a random-incidence coefficient above about 0.95 (the maximum
of the expression above, near β ≈ 0.6). An open aperture at α = 1 (ADR
[0020](0020-open-apertures-are-perfect-absorbers.md)) is a pressure-release patch,
not a locally reacting one, and the perturbation is not small there in any case.
**We do not clamp.** Clamping would invent a number, which is the thing
`docs/CATALOG_SOURCES.md` opens by forbidding, and the arithmetic stays finite
and positive at α = 1 by construction — a fully absorbing room returns a real
`δ`, a real `RT60` and a real `τ` for every mode, they are simply an
over-estimate of the damping the perturbation theory can vouch for. What is
asserted instead is that nothing there can produce a NaN, an infinity or a
non-positive decay.

**Locally reacting boundaries.** The `β` in the derivation is a property of the
surface at a point, independent of the angle the wave arrives at. Real
porous absorbers over an air gap, and any surface with lateral wave propagation
inside it, are extended-reacting; modelling that needs a surface impedance that
depends on the trace wavenumber, which this model has no input for.

**The modal route reduces to Sabine, not to Eyring.** A first-order perturbation
is linear in α and Sabine is the linear model, so the placed route's effective
RT60 is Sabine-family while the band route reports Eyring (ADR 0017, for the
reasons given there). Adding one position therefore moves the *baseline* by the
Sabine–Eyring gap as well as by the placement effect: 1.4% for the untreated
reference room (2.823 s versus 2.785 s), 8.5% for the optimally treated one
(0.486 s versus 0.448 s). That gap is real information (ADR 0006) and is not
averaged away; it is smaller than the placement effects the feature exists to
show, and `bandRT60S` is on the wire precisely so a client can display the
statistical figure alongside rather than have it silently substituted.

**Openings do not yet earn corner credit.** An open door in a corner is spread
over its host wall, so it is treated as if its absorption were everywhere on that
wall. The escape hatch is the feature itself: a caller who wants a corner-weighted
opening positions a patch there. Making an aperture's own placement feed the modal
integral is possible and closed-form, but it would make ADR 0017's inertness claim
conditional, so it is deliberately out of scope here.

**Below the catalog's lowest band, nothing improves.** A 57 Hz mode still borrows
the 125 Hz band's α, and `outOfBandRange` still says so. Placement now tells the
truth about *where* that borrowed absorption sits; it cannot tell the truth about
how absorbent the material is at a frequency nobody measured.

## Consequences

- One optional request field. Omitting it is valid and always was, so the PRD
  reference room and every golden are untouched: `validate` reports 78/78/0 and
  no fixture was regenerated.
- Three additive fields on every `modeDamping[]` entry. A client reading `tauS`
  and `bandwidthHz` needs no change to see placement take effect; `source` is
  what it needs to *say* which physics it is showing.
- `internal/damping` now imports `internal/geom`, revising the note in ADR 0017.
- `internal/stats.SurfaceCoverage` gains an optional `position`, so the breakdown
  stays a complete description of what was resolved. It is nil for an untreated
  remainder, which by definition has no rectangle of its own.
- No new wire error code. A rectangle that will not fit its surface is an
  `INVALID_ASSIGNMENT`/422, the same as every other unsatisfiable assignment.
- Cost: one `Distribution` per octave band per analysis, and per mode a product
  of three sines and a sum over patches. The reference room's 92 modes are still
  microseconds; the work grows linearly in both modes and patches, and both are
  already bounded (ADR [0016](0016-bounded-inputs-at-the-modal-boundary.md)).
- **A client that positions absorption must not present the result as a new
  RT60.** `rt60S` on a placed entry is one mode's decay, not the room's. The
  room's reverberation time is `rt60` and `rtMid`, and those did not move —
  because moving a panel around a wall does not move them, which is the honest
  half of what this ADR establishes.
