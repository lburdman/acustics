# 0020 — An open aperture absorbs everything, and "open" is a state, not a material

## Status

Accepted. Extends the catalog of [0004](0004-octave-band-vector-and-pinned-catalog.md)
and [0014](0014-catalog-v2-researched-materials.md), and the taxonomy of
[0019](0019-material-taxonomy.md), with one material and one category value.
Uses the partial-area assignment machinery of
[0009](0009-partial-area-assignment-resolution.md) unchanged. Keeps the rule of
[0017](0017-aperture-position-and-modal-damping.md) that absorption never moves
a mode's frequency. No published α moves; `make validate` reports 78/78 before
and after, with one expected count updated.

## Context

A door can be shut or standing open, and the difference is the largest single
change a user of this tool can make to a small room without buying anything. The
model had no way to say it. Every opening carried a leaf — `door_wood`,
`glass_single` — and the only way to express "the door is open" was to delete the
door, which is wrong twice over: it hands the opening's area back to the wall at
the wall's α, and it removes the hole from the geometry the 3D view draws.

The physics is not in doubt and is not ours to choose, which is why this ADR
exists mainly to write it down and to fence off what it does *not* claim.

## Decision

### 1. α = 1.0 in every band, by definition

`aperture_open` is added to `catalog_v2.json` with
`alpha = [1.0, 1.0, 1.0, 1.0, 1.0, 1.0]`.

Kuttruff, *Room Acoustics* §2.4, defines an open window as "an imaginary,
laterally bounded surface behind which free space extends", and states that "by
definition its absorption coefficient is 1". The derivation is the wall
impedance: for free space behind the surface, `Z = ρ₀c/cos Θ`, which substituted
into the reflection factor gives `R = 0` and therefore `α = 1 − |R|² = 1` at
**every** angle of incidence Θ, and so in every band. §5.7 confirms that the same
treatment is the right one for a coupling area viewed from one of the two rooms.

This is not one more measured row. It is the historical **open window unit** from
which the sabin itself derives: one sabin is one square foot of open window. The
coefficient is a consequence of the unit the whole calculation is expressed in,
not an input to it, which is why `docs/CATALOG_SOURCES.md` records it under a
source key of its own and says explicitly that no laboratory measured it.

Two guards already in the code make the value safe, and both were checked rather
than assumed:

- `Material.Validate` admits α = 1.0 — the bound is `[0, 1]` inclusive
  (`material.go:77`), and its doc comment already named the open window as the
  reason. `TestLoadJSONAcceptsFullyAbsorbingMaterial` covers it.
- `stats.maxMeanAlpha = 0.99` (`stats.go:38-39`) caps ᾱ before Eyring's
  `ln(1−ᾱ)`, so even a room made entirely of open apertures cannot reach `ln(0)`.

### 2. "Open" is a state of an opening, not a material the user picks

`aperture_open` is never offered in a type dropdown. The client models openness
as `openFraction` on the door or window object, 0 (shut) to 1 (no leaf at all),
and turns it into patches at payload time:

| `φ` | patches emitted on `DOOR`/`WINDOW` |
|---|---|
| 0 | one: the leaf's own type over `w·h` |
| 1 | one: `aperture_open` over `w·h` |
| 0 < φ < 1 | two: `aperture_open` over `φ·w·h`, and the leaf's type over `(1−φ)·w·h` |

The alternative — listing "Open aperture" beside "Solid wood door" in the type
select — was rejected because it is a category error the UI would teach. A door
is *made of* wood; it is not made of open. Worse, it would make "ajar" —
which is what a door usually is — unrepresentable without inventing a second,
smaller door, so a control that looked simpler would produce a model that was
less honest.

A fraction rather than a boolean for the same reason: the physics is linear in
area, so half open is exactly half the area at α = 1 and half still a leaf, and
there is no cost to supporting it.

**The geometry does not move when a door opens.** `w·h` is unchanged, the
aperture still relocates the same area out of its wall, and the request sent to
`geom` is byte-identical. Only the material over that area changes. That is what
keeps every invariant in `internal/geom` out of this feature entirely.

**The split is exact by construction.** The two patch areas are computed as
`φ·w·h` and `w·h − φ·w·h`, which sum to `w·h` with no rounding, and the existing
discipline in `assignmentsPayload` is unchanged: patches are rounded to 4 dp,
clamped against the surface's remaining free area, and the last patch of a fully
covered surface takes the exact remainder. Splitting one aperture into two
patches doubles the number of independent roundings on a surface, which is
precisely the drift that rule already exists to absorb. Verified over 400
randomised configurations of one to four ajar doors of awkward sizes: worst
over-claim 0.0, and exact tiling (`Σ patch areas − S = 0`, not merely within
tolerance) whenever every aperture carried a type.

### 3. Category: a new value, `aperture`

The enum was `structural | door | window | phonoabsorbent | furnishing`. An open
aperture is none of them, because it is the *absence* of material. Two options
were live:

**(a) A new value `aperture`** — chosen.
**(b) Reuse `door`** — rejected.

Honesty decides it, and the UI agrees. `category` is documented as naming *what
kind of object a material is* (`taxonomy.go`, ADR 0019), and free space is not a
door leaf; filing it as one would make the catalog assert something false about
itself for the convenience of not editing an enum. The practical consequence
points the same way: the client builds its type dropdowns with
`materialsFor(category, kind)`, which filters on exactly this field. Under (b),
`aperture_open` would appear in the door type list — the one place decision 2
says it must never appear. Under (a) it appears in no list at all, which is
correct: nothing should offer it, because it is reached by a slider.

The category therefore costs nothing in UX and buys a true statement.
`appliesTo` is `wall`, for the reason ADR 0019 gives for doors and windows: an
opening is cut *out of* a wall, and geom relocates its area from the wall into
the `DOOR` or `WINDOW` surface. `TestOpeningsBelongToWalls` was widened to
enforce that for apertures too.

**Adding an enum value does not invalidate any existing entry**, so
`catalog_v1.json` is untouched and stays frozen at the seven PRD §7 materials.
Widening the enum remains a three-place edit — the constant, `Valid`, and the
independently transcribed set in `taxonomy_test.go` — which is the point.

### 4. No catalog version bump

`catalog_v2.json` stays `v2`.

The immutability rule at `material.go:11-14` is that **a published alpha value is
not editable in place**, because every RT60 golden is the arithmetic consequence
of those values. This change edits no published α. The diff on `catalog_v2.json`
is purely additive — one new entry appended, and one `}` that gained a comma —
and every existing material's coefficients, name and taxonomy are byte-identical.
So the rule is not triggered, and every golden derived from v2 still holds:
`rt60_untreated`, `rt60_carpet_panels`, `rt60_optimal` and
`compare_reference_table` were re-run unchanged and unregenerated.

ADR 0019 set the precedent that additive metadata does not bump the version, and
gave the reason: the version is stamped into every stored result so an archived
number stays reproducible (ADR 0004), and bumping it for a change that moves no
arithmetic would make every existing result *look* stale while being identical,
training readers to ignore the one signal that is supposed to mean "these numbers
changed". That argument is about **whether any number moved**, not about whether
a field or a row was added, and it applies unchanged here: a v2 result computed
before this change is bit-for-bit reproducible after it, because a material
nothing referenced cannot alter a calculation that did not reference it.

The counter-argument — that a new *material* is a bigger event than a new
*field* — was considered and rejected. A catalog that must mint a version to gain
a row can never gain a row, since each mint strands every archived result on the
previous version.

## The three idealisations

These are the limits of the claim. All three are stated rather than corrected,
because this project's rule is that no unsourced number enters the model, and
each correction below would require one.

**1. The adjacent space is treated as anechoic.** α = 1 means energy that leaves
through the aperture never comes back. That is exact for an opening onto free
space and a good approximation for a large, dead adjacent volume. It is *not*
exact for a door onto a small, live room: some fraction of what leaves is
returned, and the effective α seen from this room is below 1. Kuttruff §5.7
treats the coupled case properly, with an energy balance between two rooms;
modelling it would mean modelling the second room, which this tool has no concept
of. A user opening a door onto a tiled bathroom is getting an optimistic answer,
and the size of that optimism is not something we can put a number on here.

**2. The aperture is assumed large against the wavelength.** The `α = 1`
derivation is a plane-wave, locally-reacting-impedance argument; it holds when
the opening is many wavelengths across. The default door is 0.62 × 2.0 m and the
125 Hz band has λ = c/f = 343/125 = 2.74 m. The door's width is a quarter of a
wavelength and its height is *comparable* to one. At that ratio the aperture
diffracts rather than swallowing the wave, and the true effective absorption at
125 Hz is below 1 — in the direction of the model over-predicting how much a
small open door helps in the bass, which is exactly the band where a small room
needs the most help.

**We do not model this.** There is no single sourced correction for the
frequency-dependent radiation efficiency of a finite aperture that fits the
octave-band, area-times-α form the rest of this model is built on, and inventing
a coefficient — even a plausible one — would violate the rule
`docs/CATALOG_SOURCES.md` opens with: no number without a citation, no band
interpolated, estimated or invented. A stated idealisation is a smaller error
than a fabricated correction, because the reader can reason about it.

**3. Rigid-wall eigenfunctions are retained.** `internal/modal` enumerates
`f = (c/2)·√((nx/Lx)² + (ny/Ly)² + (nz/Lz)²)` with `cos·cos·cos` mode shapes,
both of which follow from the room's dimensions and the rigid-wall boundary
condition alone. A real opening is a pressure-release patch: it perturbs the mode
shapes near the aperture and shifts frequencies slightly downward, by an end
correction of the same kind that lengthens an organ pipe beyond its physical
length. We keep ADR 0017's rule — **absorption changes how fast a mode decays and
how wide it is; it does not move the mode's frequency and does not change its
shape** — and opening a door is treated as absorption. This is deliberate
architectural consistency, not an accident: a visualisation that slid the peaks
along the frequency axis when a door opened would be showing something the model
does not compute, and it would look convincing. What *does* change, correctly, is
the damping: RT60 falls, so `τ` falls and `Δf` widens for every mode
(`internal/damping`). The frequencies are asserted unmoved, and measured at
max |Δf| = 0 across all 92 modes of the reference room.

## Measured effect

Reference room (PRD §B2, 3.00 × 2.70 × 2.63 m), every surface on its default
finish, the 0.62 × 2.0 m = 1.24 m² door opened from `door_wood` to
`aperture_open`:

| band | shut (Eyring) | open (Eyring) | Δ |
|---|---|---|---|
| 125 Hz | 2.48 s | 1.37 s | −44.5% |
| 250 Hz | 3.09 s | 1.51 s | −51.0% |
| 500 Hz | 2.51 s | 1.34 s | −46.5% |
| 1 kHz | 2.78 s | 1.42 s | −49.1% |

One 1.24 m² hole roughly halves the reverberation time of this room in every
band. That is the correct order of magnitude and it is why the feature is worth
having: it is the only "treatment" in the tool that costs nothing.

The room-independent statement of the same result, which is the one actually
worth asserting, is that opening the door adds exactly
`S_door · (1 − α_door,band)` to the absorption area in every band — measured
residual 2.2e-16, i.e. one ulp — and changes `S_total` not at all.

## Consequences

- One new material and one new category value. The catalog is 47 materials; four
  places that pinned 46 were updated: `internal/material/material_test.go`,
  `internal/api/api_test.go`, `internal/engine/local_test.go`, and the B1 golden
  check in `internal/validation/checks.go`. **No golden file was regenerated**,
  because none of them enumerates the catalog — they hold RT60 vectors, and every
  one is unmoved.
- The category enum has six values. A client switching on it exhaustively needs
  the new case; the `/api/materials` contract is otherwise unchanged, and no DTO
  moved.
- `aperture` is excluded from the client's surface-finish list as well as from
  the type lists. A wall finished in free space is not a finish, and offering it
  there would let a user delete a wall from a dropdown.
- The untreated baseline the frontend compares against sends `assignments: []`,
  so it is unaffected by open state. Opening a door therefore reads as an
  improvement against the baseline, which is what it is.
- Nothing in `internal/geom`, `internal/stats`, `internal/modal` or
  `internal/damping` changed, and nothing needed to. The whole feature is one
  catalog row plus the client's decision about which material covers which part
  of an opening's area.
- **Still missing: the 3D view does not draw the hole.** An opening at φ = 1 is
  rendered exactly as a shut one. The absorption is right and the picture is not,
  which is the wrong way round for a tool whose purpose is to make treatment
  visible. That is a `web/js/stage.js` change and is deliberately not in this
  ADR's scope.
