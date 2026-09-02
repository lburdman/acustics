# 0018 — The standing wave is rendered in three dimensions and animated

## Status

Accepted. Supersedes **one sentence** of
[0003](0003-modal-visualization-standing-wave.md) — its render consequence — and
nothing else in it. Frontend only: no Go file, no golden and no wire contract
changes, and `make validate` reports the same 78 gating checks, 78 passing, 0
failing before and after.

## Context

### What 0003 decided, and which half of it is being changed

ADR 0003 made two decisions in one document and they have very different
lifetimes.

The first is **physics**, and it stands unchanged. The only field this project
visualises is the standing-wave pressure distribution of one eigenmode,

    p(x, y, z) = cos(nx·π·x/Lx) · cos(ny·π·y/Ly) · cos(nz·π·z/Lz)

with `cos` and not `sin`, because rigid walls impose a Neumann boundary
condition — zero particle velocity, therefore a pressure **antinode** at every
wall. Getting that backwards puts nodes at the walls and inverts the whole
picture, which is why the B5 goldens assert it directly. Its corollary stands
too: a cut plane that lands on a node renders as flat zero, and that is correct
physics rather than a broken renderer. Both are restated here as **still
binding**, and the new stage obeys them: the lattice's spatial pattern is
`cos·cos·cos` evaluated at sample points inclusive of both walls, so the
boundary samples are the loudest points in the room.

The second is **render**, and it is what changes. 0003 says:

> The render is a static 2D heatmap. There is **no time axis and no animation**.

That was the right call for a page whose only job was to be legible. It is the
wrong call for a page whose job is to make treatment visible, for a reason ADR
[0017](0017-aperture-position-and-modal-damping.md) had already uncovered:
absorption does not move a mode's frequency and does not reshape its field, so a
static picture of a treated room is **pixel-identical** to a static picture of a
bare one. The only thing that changes is how fast the mode decays and how wide
its resonance is. A still frame cannot show a rate. Without a time axis there is
literally nothing on screen for treatment to act on.

### PRD scope, and the override

This is a deliberate departure from the PRD, recorded here rather than argued
away.

- **§B8** scopes the frontend to *"understandable, nothing more"* and specifies
  *"lightweight HTML+JS … 2D heatmap of the selected mode … No visual polish."*
- **§10's DO-NOT list** says *"DO NOT invest in frontend aesthetics: B8 is
  'understandable', nothing more, and is deferrable."*

The user explicitly overrode both, commissioned `docs/FRONTEND_DESIGN.md` as the
design authority, and directed that the frontend be replaced with the interface
it specifies. `PRD.md` is left untouched: it records what was originally asked
for, and this ADR records the decision to do otherwise. Anyone reading §B8 and
finding a 3D animated stage should be able to find out why in one hop.

**The neighbouring DO-NOT entry is not overridden and is not violated.** §10 also
says *"DO NOT replace the modal visualization with traveling-wave/circle
animation (decorative, incorrect)."* That prohibition is about depicting the
wrong physics — a disturbance propagating across the room. Nothing here
propagates. The spatial pattern is fixed in place, exactly as 0003 requires; what
moves is the pressure at each fixed point, oscillating in sign and dying away.
That is what a standing wave does, and animating it is the only way to say so.

## Decision

### 1. The stage is a volumetric pressure lattice, drawn light

The air inside a graphite wireframe of the room is sampled on a lattice of a few
thousand points. Each point's **size** is `|p|`, the spatially fixed standing
pattern; each point's **colour** is its instantaneous signed pressure, swinging
bronze → limewash → ultramarine. Nodes shrink to nothing, so the nodal planes
appear as empty sheets carved through the volume.

Size and colour are split deliberately. Driving size with the oscillation is
literally correct and visually intolerable — the entire lattice blinks out twice
per cycle. Size carries the pattern, colour carries time.

The page ground and the stage background are the same colour, and that colour
**is** the zero of the pressure scale. Silence is therefore rendered as literal
blankness: the drawing erases itself back to blank plaster. A dark viewer cannot
do that, because on black "no pressure" and "background" are the same colour by
accident rather than on purpose.

### 2. The pressure envelope decays in 2τ, not τ

`modeDamping[i].tauS` is the **energy** time constant: `E(t) = E₀·e^(−t/τ)`.
Pressure is the square root of energy, so a pressure envelope decays at half
that rate, `e^(−t/(2τ))`. The stage draws pressure. Using τ makes every room look
exactly twice as dead as it is, and it looks plausible, which is why it is
written down here as well as at the use site in `web/js/stage.js`.

Measured on the untreated reference room: `tauS` = 179 ms, and the pressure
envelope's 1/e point is at 358 ms. Both readings of one number; ADR 0017's
derivation is the authority.

The animation runs on a stretched clock — one second of screen time is two
cycles of the selected mode, `S = f/2` — and the decay is stretched by *exactly*
the same factor, so the number of rings before silence is physically exact and
the untreated and treated rooms are stretched identically. Only the clock moves.

### 3. Nothing else is computed in the browser

The client evaluates two things and no more: the `cos·cos·cos` field, and the
envelope above. Frequencies, RT60, τ, Δf, the Schröder frequency, mode
classification and the overlap flags are all read off `/api/analyze`.

This is enforceable rather than aspirational, and one number proves it. The
design plan quotes the untreated reference room's Schröder frequency as 728 Hz,
which is what `2000·√(RT_mid/V)` gives for the **Sabine** RT_mid. The core uses
**Eyring** (`internal/engine/local.go`) and answers **723.2 Hz**. The page shows
723 Hz, because it reads `schroederHz` off the response and never recomputes it.
Any client-side re-derivation of a published quantity is a second implementation
of the physics, and a second implementation drifts.

The field itself is the one thing that must be duplicated — the API serves 2D
z-cuts and a volume would be dozens of requests — so on `localhost` the page
fetches `/api/mode-field` once and asserts its own evaluation against the
server's over the same plane. Observed maximum absolute difference: **1.11e-16**,
against a 1e-12 threshold. If it ever fails, the client is wrong.

### 4. The pressure scale stays fixed at [−1, +1]

ADR [0012](0012-pressure-field-is-not-rescaled.md) is unchanged and is now
enforced in a shader: the fragment stage clamps to [−1, 1] and there is no
min/max-finding pass anywhere in the render path. Two different modes are
therefore comparable by eye, which is the entire point. The response curve gets
the same treatment one level up: its decibel reference is computed once from the
untreated room and reused for the treated one, because recomputing it per
analysis would re-zero the axis and hide the change the chart exists to show.

### 5. Two `/api/analyze` calls per edit, not `analyze` + `compare`

The design plan §7.8 specifies `POST /api/analyze` plus `POST /api/compare` in
parallel, with `compare` supplying the ghost curve and the untreated Schröder
value. **It cannot.** `CompareResponse` is a table of reverberation times by
design (ADR 0017 says so explicitly) and carries neither `modeDamping` nor
`schroederHz`. Deriving the ghost's `Δf` from `compare`'s Eyring vector would
mean recomputing `2.2/RT60` in JavaScript, which is exactly the client-side
physics §7.3 of the task and this ADR both forbid.

So the page issues **two `/api/analyze` requests in parallel** — the current plan
and the same room with nothing assigned — debounced 350 ms and aborted as a pair
on every edit. The untreated run supplies the ghost curve, the untreated Δf, and
the "was 723 Hz" value beside the Schröder band. When nothing is treated the
second request is skipped and the first answer is reused.

### 6. No build step, and it still works offline

Three.js r185.1 is vendored at `web/vendor/three/` and resolved through a native
import map. Fonts are self-hosted `woff2` in `web/fonts/`. There is no npm, no
bundler, no CDN and no network dependency, so `cmd/server -web web` keeps serving
the whole page from disk. That property was worth keeping and is the reason the
stage is plain ES modules rather than a framework.

## Consequences

- **ADR 0003's render sentence is superseded and its physics is not.** A reader
  arriving at 0003 must be able to tell which half survived; that is what this
  document is for. The `cos`-not-`sin` decision, the antinode-at-the-wall
  boundary condition and the nodal-plane caveat are unchanged, still asserted by
  the B5 goldens, and still true of the new render.
- **`/api/mode-field` is no longer the page's main visualisation path.** It is
  kept, unchanged, and is now used as a correctness oracle for the client's own
  evaluation. Removing it would remove the only check that the two agree.
- **The frontend now has a hard dependency on `modeDamping`.** Without per-mode
  τ and Δf there is nothing to animate and nothing for treatment to change. That
  dependency was created deliberately by ADR 0017 and is now load-bearing.
- **The page is heavier than §B8's "lightweight".** Roughly 100 KB of fonts and
  the vendored Three.js, against a previous 541 lines and nothing else. It still
  has no build step and no network dependency, which were the properties §B8
  actually protected.
- **The bass-specific payoff is a teaching feature, not a defect.** The PRD's
  §B2 "optimal" treatment takes RT_mid from 2.823 s to 0.486 s and the 125 Hz
  band only from 2.476 s to 2.033 s — so the lattice barely changes while the
  headline number falls sixfold. Real bass absorption (membrane traps, 100 mm
  wool) takes the 125 Hz band to 0.182 s, τ to 13 ms and Δf to 12.08 Hz, and the
  lattice is gone inside a second. Measured, not estimated. The material picker
  shows α₁₂₅ in every option label so a user can find out *why*, and the page is
  built to let them discover that a carpeted room is still boomy rather than to
  hide it.
- **WebGL is now a soft requirement.** Without it the canvas is replaced by a
  static isometric of the room and the line "Every number below is unaffected",
  which is true: nothing below the stage depends on the renderer.
- **`PRD.md` and §B8 are left contradicting the shipped page.** That is
  intentional. The PRD is the record of what was specified; changing it after
  the fact would erase the override rather than document it.
