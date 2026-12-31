// The stage: the room drawn as a wireframe, with its selected standing wave
// sampled on a volumetric lattice inside it.
//
// What is computed here and what is not
// -------------------------------------
// The ONLY physics evaluated in the browser is the standing-wave field itself,
//
//     p(x, y, z) = cos(nx·π·x/Lx) · cos(ny·π·y/Ly) · cos(nz·π·z/Lz)
//
// copied character for character from internal/modal/field.go — cos, not sin,
// endpoints inclusive, because rigid walls impose a Neumann boundary condition
// and are therefore pressure ANTINODES (ADR 0003). sin would put nodes at the
// walls and invert the entire picture. The decay envelope is the second and
// last local computation, and it is driven by tauS off the wire.
//
// Frequencies, RT60, tau, bandwidth, the Schroeder frequency, mode type and the
// overlap flags all arrive from the API. None of them is recomputed here.
//
// Absorption changes exactly two things on this stage: how fast the lattice
// fades, and nothing else. It never moves a frequency and never reshapes the
// standing pattern (ADR 0017). If the wave deforms when a material is added,
// the implementation is lying.
//
// The pressure scale is fixed at [−1, +1] and is never normalised — not per
// frame, not per mode, not per field (ADR 0012). There is no max-finding pass
// anywhere in this file.

import * as THREE from 'three';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';

const LIMEWASH = '#D7DEDA';
const PLASTER = '#EAEFEC';
const GRAPHITE = '#171D1E';
const BRONZE = '#A8630A';
const ULTRAMARINE = '#4F4CD6';

const MAX_POINTS = 12000;   // §7.10
const R0 = 0.055;           // world-space point radius at |p| = 1, in metres
const FOV_DEG = 38;
// Screen time runs slower than room time by this factor — the SAME factor for
// every mode. It used to be f/2, each mode slowed by its own frequency, which
// pinned the oscillation at 2 Hz and stretched the decay by a different amount
// per mode. That is faithful in CYCLES and wrong in DURATION: every mode in one
// octave band shares one RT60, so a 57 Hz and a 300 Hz mode ring for the same
// number of SECONDS and must fall silent at the same second of the window. Under
// f/2 the 300 Hz mode was stretched 150x against the 57 Hz mode's 28.6x and
// appeared five times more resonant, which the numbers never said. For a tool
// whose headline quantity is a time, duration is the property that has to
// survive the slowdown.
//
// 15 is the smallest factor that meets the oscillation limit, and the smallest
// is the one to take, because every increase stretches the decay and buys it out
// of the strike window:
//
//   at the default modal ceiling of 300 Hz a mode oscillates at 300/15 = 20 Hz
//   on screen — three frames per cycle at 60 fps, a 1.5x margin under the 30 Hz
//   Nyquist bound — while the reference room's first mode, 57.17 Hz, runs at
//   3.81 Hz, about 16 frames per cycle, still counted by eye rather than a blur.
//
// A modal ceiling raised past ~450 Hz aliases the oscillation. The envelope, the
// quantity this stage exists to show, stays exact at any ceiling.
const SLOWDOWN = 15;
// The strike window. It ends where the lattice ACTUALLY goes dark, which is not
// where the mathematics says the wave is over.
//
// 21 s used to be sized from the envelope reaching 5% of full amplitude. But the
// vertex shader culls sub-pixel points, so the picture is gone long before the
// number is small. A point survives only while
//
//     size = 2·R0·|amp|·uEnv·uScale / z  ≥  1 px
//
// so it is culled once uEnv < z / (2·R0·uScale·|amp|). Three things set that
// threshold, and none of them is 5% of anything:
//
//   |amp|   the point's own share of the standing pattern. The LAST point to go
//           is an antinode, |amp| = 1 — and the eight corners are antinodes in
//           every mode, because cos(nπ·0/L) = 1 and cos(nπ·L/L) = ±1. The floor
//           is therefore the same for every mode, which is what lets one
//           constant serve all of them.
//   z       its depth. frameRoom puts the camera at 1.12·r/sin(FOV/2) = 3.44·r
//           for a square-ish pane, r being the room's bounding radius, so the
//           nearest corner sits at z = 2.44·r. R0 is fixed in METRES while a
//           bigger room is framed further away, so a bigger room goes dark
//           sooner, not later.
//   uScale  (H/2)/tan(FOV/2), H the drawing buffer height in DEVICE pixels. A 2x
//           pane holds the field 2·τ·SLOWDOWN·ln2 longer than a 1x one.
//
// Together, for the reference room (r = 2.4087 m, so z = 5.877 m):
//
//     uEnv_dark = 2.44·r·tan(FOV/2) / (R0·H)  =  36.8 / H
//     t_dark    = 2·τ·SLOWDOWN·ln(H / 36.8)
//
// At the reference room's selected mode, τ = 179.2 ms off the wire, that is
// 12.0 s on a 341 px pane, 14.6 s on a 560 px desktop pane and 18.4 s on the
// same pane at 2x. Checked against the running page at 341 px: the lattice
// reaches zero ink between 11 s and 13 s. The formula is right.
//
// 13 s is taken from the SHORT end of that range deliberately. Overshooting is
// the defect this replaces: at 21 s the room stood completely empty for about
// 9 s, 43% of the window, and then snapped to full amplitude. Undershooting now
// costs nothing, because the window no longer ends in a snap — whatever
// amplitude is left is carried to zero by CLOSE_S and the rest frame rises out
// of the silence.
//
// The window is still FIXED and still never fitted to the room's own τ (ADR
// 0017). Normalising the decay to the window would land every room on silence at
// the same instant and erase the only thing absorption changes on this stage: a
// treated room has to be seen going quiet sooner, in the same window, than a
// live one. Only where the window ends has changed.
const STRIKE_S = 13;
const GAP_S = 0.25;         // the visible gap before the re-strike
// The last of the window, over which the envelope is taken the rest of the way
// to zero. It is not a decay and does not pretend to be one: it is the take
// ending. The gap already forced uEnv to 0 at this instant — a hard step from
// whatever the envelope had reached — so this only softens a cut that was
// always there, and it guarantees the rest frame rises from silence rather than
// from a live room's leftover 30%.
const CLOSE_S = 0.45;
// The rest frame is a diagram, not a sound, so it does not resume the ring — it
// appears. After the budget is spent the field is already at zero, and the
// standing pattern fades up over this long at a fixed phase. Rising is the only
// direction available (the rest frame is full amplitude by definition), which is
// exactly why it must not be run continuously with the decay: separated by the
// gap's silence it reads as a scene change, joined to it it would read as the
// room getting louder, which never happens after a strike.
const RISE_S = 0.6;
// How long the room is allowed to go on ringing before it comes to rest. THIS
// BUDGET IS NOT ARBITRARY AND IT IS NOT SPARE. The strike used to repeat for as
// long as the canvas was on screen, which is sustained 60 fps rendering that
// nobody asked for: real battery drain on a laptop with the tab left open, and
// catastrophic without a GPU — one software-rasterised session was measured at
// ≈900% CPU across 9 cores, for 14 minutes, with the resident set still
// climbing. Thirty seconds is long enough to watch a room ring out to silence
// and see the difference a material makes; #btn-strike is there for the next
// one.
const BUDGET_S = 30;
// Spent at a whole number of strikes, so the last one is heard out to its own
// silence instead of being cut off mid-decay. Rounded down, never up: the budget
// is a ceiling, not a target. A 13 s window fits TWO strikes in it, 26.5 s,
// where the old 21 s window bought only one — the same budget now shows the ring
// twice, which is worth having on a page whose whole argument is a comparison.
// RISE_S is spent after this and inside the remaining 3.5 s.
// At least one strike always plays, however small the budget is set.
const REST_S = Math.max(1, Math.floor(BUDGET_S / (STRIKE_S + GAP_S))) * (STRIKE_S + GAP_S);
const DISSOLVE_S = 0.22;    // cross-dissolve on mode change
const GRID_M = 0.5;         // floor grid spacing
// The wall letters: how far outside the footprint they stand, and how big they
// are, both as a fraction of the room's diagonal. Shared, because the plan view
// has to frame them and the shell has to place them, and a plan that crops the
// letter naming the wall is a plan nobody can orient themselves in.
const LETTER_OUT_MIN = 0.45;
const LETTER_OUT_F = 0.11;
const LETTER_SIZE_F = 0.08;
// The band across the top of the frame the view rotator occupies: its 8px inset
// plus a 44px touch target, plus 8px so a letter never comes up flush against a
// chip. Only the plan view has to know about it — see framePlan.
const PLAN_RESERVE_PX = 60;

function letterOut(diagonal) {
  return Math.max(LETTER_OUT_MIN, diagonal * LETTER_OUT_F);
}

// Which wall faces which way. The core is deliberately silent on this — a wall
// is named by the axis it spans, not by a compass point — so this is a
// rendering convention and nothing else. It matches geom's origin-edge rule:
// offsetM runs from x = 0 on walls A and C, and from y = 0 on walls B and D.
const WALL_PLANE = {
  WALL_A: { axis: 'y', at: 0 },
  WALL_C: { axis: 'y', at: 1 },
  WALL_B: { axis: 'x', at: 0 },
  WALL_D: { axis: 'x', at: 1 },
};

// Every surface a phonoabsorbent can be mounted on, as a flat (u, v) sheet. u is
// the axis an aperture's offsetM runs along and v the axis its sillM runs along,
// so an opening's modelled position drops straight into this frame with no
// second convention to keep in step. Floors and ceilings take u = x, v = y and
// carry no openings.
export const SURFACE_SHEET = {
  WALL_A:  { u: 'x', v: 'z', fixed: 'y', at: 0, sign: -1 },
  WALL_C:  { u: 'x', v: 'z', fixed: 'y', at: 1, sign: +1 },
  WALL_B:  { u: 'y', v: 'z', fixed: 'x', at: 0, sign: -1 },
  WALL_D:  { u: 'y', v: 'z', fixed: 'x', at: 1, sign: +1 },
  FLOOR:   { u: 'x', v: 'y', fixed: 'z', at: 0, sign: -1 },
  CEILING: { u: 'x', v: 'y', fixed: 'z', at: 1, sign: +1 },
};

// The five ways this stage will draw the same room. Only the FIRST one animates.
// The other four are stills, which is why switching to them stops the loop
// rather than adding to it — see animating(), which is the single authority.
//
// The last two are not another camera on the same picture; they answer two
// questions the first three cannot:
//
//   Absorption  where this mode's energy is actually leaving the room. The first
//               three draw the field in the AIR; this one draws what the walls do
//               with it, which is the only place damping happens.
//   Sum         every mode at once. A struck room does not ring one eigenmode,
//               and every other view on this stage shows exactly one.
export const VIEWS = [
  {
    id: 'room', name: 'Room',
    label: 'The room in three dimensions, ringing. Drag to orbit.',
  },
  {
    id: 'field', name: 'Field',
    label: 'The same wave held still at full amplitude, with the planes where '
      + 'its pressure is zero. Drag to orbit.',
  },
  {
    id: 'plan', name: 'Plan',
    label: 'Looking straight down on one layer of the lattice at mid height, '
      + 'where a nodal plane reads as a single line.',
  },
  {
    id: 'absorption', name: 'Absorption',
    label: 'The six surfaces shaded by how much of this mode each patch of them '
      + 'absorbs — the material’s absorption coefficient times the mode’s own '
      + 'pressure, squared. Drag to orbit.',
  },
  {
    id: 'sum', name: 'Sum',
    label: 'Every mode ringing at once, frozen at one instant after the strike. '
      + 'Use the time scrub under the frame to move through the decay. '
      + 'Drag to orbit.',
  },
];
const VIEW_ROOM = 0;
const VIEW_FIELD = 1;
const VIEW_PLAN = 2;
const VIEW_ABSORPTION = 3;
const VIEW_SUM = 4;

const VERT = `
attribute float amp;
uniform float uPhase;   // cos(2π·(f/SLOWDOWN)·t), the oscillation in screen time
uniform float uEnv;     // the pressure envelope, e^(−t/(2·τ_display))
uniform float uR0;      // world-space radius at |p| = 1, metres
uniform float uScale;   // pixels per metre at unit depth
uniform float uGain;    // exposure: 1 in every view but Sum — see SUM_GAIN
uniform float uSlice;     // 1 in the plan view, 0 otherwise
uniform float uSliceY;    // the retained lattice layer, in three-space y
uniform float uSliceHalf; // half a lattice step, so exactly one layer survives
varying float vSigned;
varying float vSize;
void main() {
  // The plan view is a SLICE, not a projection: a top-down render of the whole
  // lattice would stack every height on top of every other and turn a mode with
  // nz > 0 into mush. One layer is kept and the rest are culled by the same
  // mechanism the sub-pixel test uses.
  if (uSlice > 0.5 && abs(position.y - uSliceY) > uSliceHalf) {
    vSigned = 0.0; vSize = 0.0; gl_PointSize = 1.0;
    gl_Position = vec4(2.0, 2.0, 2.0, 1.0);
    return;
  }
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  // Size carries the standing pattern, which is spatially fixed. Driving size
  // with the oscillation would blink the whole lattice out twice per cycle.
  float r = uR0 * abs(amp) * uEnv * uGain;
  float size = min(2.0 * r * uScale / max(-mv.z, 0.001), 56.0);
  vSize = size;
  vSigned = amp * uPhase * uEnv * uGain;
  gl_PointSize = size;
  gl_Position = projectionMatrix * mv;
  // A node has zero amplitude and must vanish completely, not survive as a
  // one-pixel speck: push sub-pixel points outside the clip volume.
  if (size < 1.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); }
}
`;

const FRAG = `
uniform vec3 uNeg;
uniform vec3 uZero;
uniform vec3 uPos;
uniform vec3 uRing;
varying float vSigned;
varying float vSize;
void main() {
  vec2 c = gl_PointCoord - 0.5;
  float d = length(c) * 2.0;
  if (d > 1.0) discard;
  // Clamped to [−1, 1] and never rescaled to the frame's own range (ADR 0012).
  float t = clamp(vSigned, -1.0, 1.0);
  vec3 col = t >= 0.0 ? mix(uZero, uPos, t) : mix(uZero, uNeg, -t);
  // A 1px ring keeps the lattice's structure readable at the instant the field
  // passes through zero and every point is exactly the page's own colour.
  float ringW = clamp(2.0 / max(vSize, 2.0), 0.02, 0.5);
  float ring = smoothstep(1.0 - ringW - 0.10, 1.0 - ringW, d);
  col = mix(col, uRing, ring * 0.20);   // --graphite-12, near enough at this size
  gl_FragColor = vec4(col, 1.0);
  #include <colorspace_fragment>
}
`;

// ── Phonoabsorbents ────────────────────────────────────────────────────────
//
// A phonoabsorbent is a rectangle of a given size AT A GIVEN PLACE on its host
// surface — width, height, and the two offsets that put it there, exactly as an
// opening has always been. It is drawn where the model says it is, and nowhere
// else. There is no allocator any more and nothing is invented.
//
// That is a change of kind, not of degree. A panel used to carry an area and no
// position, so this file laid it out itself: a raster budget spent from the top
// of the wall down, flowing around any opening. Inventing a position was
// defensible only because nobody had chosen one. Now somebody has, and the only
// honest thing to do with a chosen position is honour it.
//
// Two things the allocator guaranteed still hold, by construction rather than by
// bookkeeping:
//
//   the area is true    the rectangle drawn is w × h, which is the same w × h
//                       the patch charges absorption for. Not "within a raster
//                       cell of" — the same two numbers, used twice. Rasterising
//                       the fill to the texture costs at most half a cell,
//                       2.5 mm, of drawn EDGE, rounded to the nearest cell edge
//                       and therefore unbiased.
//   it is deterministic the same configuration draws the same picture, because
//                       the picture is now a direct reading of the state.
//
// And one thing has been given up on purpose: a panel is never drawn across an
// opening or across another panel, because state.js will not let one get there.
// See surfaceObstacles() for why that rule was chosen over clipping.
//
// Drawn as material ON a surface, never as a hole THROUGH one: a perforated
// panel, a pale plaster field over a regular grid of holes whose pitch is fixed
// in METRES, so the count of holes reads as area directly and a larger panel is
// visibly more panel. An aperture gets the opposite treatment — a dark wash or a
// hatch — because an aperture is a void. Plaster and graphite only: bronze and
// ultramarine mean pressure on this stage and nothing else (ADR 0012).

const ABSORB_PX = 200;     // raster cells per metre — one cell is 25 mm²
const ABSORB_MAX = 900;    // and a ceiling, so a 12 m surface stays a texture
const HOLE_PITCH_M = 0.062;
const HOLE_SIZE_M = 0.026;

/** A surface's two spans, in the (u, v) frame SURFACE_SHEET defines. */
export function sheetSpans(room, sheet) {
  const len = { x: room.lx, y: room.ly, z: room.lz };
  return { spanU: len[sheet.u], spanV: len[sheet.v] };
}

/**
 * One panel's rectangle in texture pixels, with v already flipped for a canvas
 * that runs downwards.
 *
 * FRACTIONAL, deliberately. Snapping each side to the nearest cell edge costs up
 * to half a cell of drawn edge per side, which is 2.8% of a 30 cm panel once
 * ABSORB_MAX has coarsened the raster on a large surface — a visible
 * disagreement with the area that same panel charges absorption for. Canvas
 * takes float coordinates and antialiases the boundary, so the rectangle drawn
 * is w × h EXACTLY, out of the very numbers the assignment patch is built from,
 * and the only error left is sub-pixel coverage along the edge.
 *
 * Exported so that can be checked rather than believed: this rectangle's area,
 * converted back to metres, must equal widthM × heightM for any panel on any
 * surface.
 */
export function panelRect(panel, spanU, spanV, W, H) {
  return {
    x: (panel.offsetM / spanU) * W,
    // v runs up the surface and the canvas runs down.
    y: H - ((panel.sillM + panel.heightM) / spanV) * H,
    w: (panel.widthM / spanU) * W,
    h: (panel.heightM / spanV) * H,
  };
}

/** The raster a surface's panels are drawn into. */
export function absorberRaster(spanU, spanV) {
  const px = Math.min(ABSORB_PX, ABSORB_MAX / Math.max(spanU, spanV));
  const W = Math.max(1, Math.round(spanU * px));
  const H = Math.max(1, Math.round(spanV * px));
  return { W, H, cellM2: (spanU / W) * (spanV / H) };
}

function absorberTexture(surface, room, absorbers) {
  const sheet = SURFACE_SHEET[surface];
  const { spanU, spanV } = sheetSpans(room, sheet);
  if (!(spanU > 0 && spanV > 0)) return null;
  const { W, H } = absorberRaster(spanU, spanV);

  const cv = document.createElement('canvas');
  cv.width = W; cv.height = H;
  const ctx = cv.getContext('2d');
  ctx.clearRect(0, 0, W, H);

  const pitch = Math.max(4, (HOLE_PITCH_M / spanU) * W);
  const hole = Math.max(1.5, (HOLE_SIZE_M / spanU) * W);
  let drawn = 0;

  for (const panel of absorbers) {
    const { x, y, w, h } = panelRect(panel, spanU, spanV, W, H);
    if (!(w > 0 && h > 0)) continue;
    drawn++;

    ctx.save();
    ctx.beginPath();
    ctx.rect(x, y, w, h);
    ctx.fillStyle = 'rgba(234,239,236,0.72)';   // plaster: the page's raised surface
    ctx.fill();
    ctx.clip();
    ctx.fillStyle = 'rgba(23,29,30,0.52)';
    const first = Math.floor(y / pitch) * pitch + pitch / 2;
    for (let hy = first; hy < y + h + pitch; hy += pitch) {
      for (let hx = pitch / 2; hx < W; hx += pitch) {
        ctx.fillRect(hx - hole / 2, hy - hole / 2, hole, hole);
      }
    }
    ctx.restore();
    // Outside the clip, so the panel's own edge keeps its full width. Two panels
    // butted together therefore read as two things and not as one merged block,
    // which is what the allocator's drawn joint used to buy.
    ctx.strokeStyle = 'rgba(23,29,30,0.34)';
    ctx.lineWidth = 2;
    ctx.strokeRect(x, y, w, h);
  }
  if (!drawn) return null;

  const tex = new THREE.CanvasTexture(cv);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.flipY = true;
  return tex;
}

// ── Absorption ─────────────────────────────────────────────────────────────
//
// What the Absorption view draws, per point on the boundary:
//
//     a(r) = α_band(r) · |ψₙ(r)|²
//
// This is NOT a decoration of the material picture. It is the integrand of the
// modal damping constant, the rate at which the mode's pressure envelope decays
// as e^(−δₙ·t),
//
//     δₙ = (c/16) · ∫_S α·|ψₙ|² dS / ∫_V |ψₙ|² dV
//
// as internal/damping defines it (ADR 0021): the wall admittance is β = α/8 and
// δₙ = (c/2)·∫_S β·|ψₙ|² dS / ∫_V |ψₙ|² dV. So whatever is dark on these six
// sheets is exactly what damps that mode, and whatever stays at the page's
// colour is contributing nothing to it. That is the whole reason the view
// exists: it answers "why do bass traps go
// in corners?" by showing it rather than asserting it. A corner is an antinode of
// EVERY mode at once — cos(nπ·0/L) = 1 and cos(nπ·L/L) = ±1 for every n — so a
// panel in one is bright whichever mode is selected, and a panel sitting on a
// nodal plane of the selected mode is the same material over the same area doing
// nothing at all.
//
// SEPARABILITY. On a face the coordinate normal to the surface is pinned at 0 or
// at L, where that cosine is exactly ±1 and squares away. So on every sheet
//
//     |ψₙ|²(u, v) = cos²(n_u·π·u/L_u) · cos²(n_v·π·v/L_v)
//
// which is two one-dimensional tables and one multiply per texel, not three
// cosines. The same tables serve the picture and the integral below, so the
// number reported and the number drawn cannot drift apart.
//
// THE SCALE IS ABSOLUTE AND IS NEVER RENORMALISED. a(r) is bounded by
// construction: α ≤ 1 and |ψ|² ≤ 1, so a ∈ [0, 1], and a = 1 has a physical
// name — a perfectly absorbing patch standing at a pressure antinode, which in
// this model is an open aperture in a corner (α = 1.0 by definition, ADR 0020).
// That is the anchor, and it belongs to no room and no mode: two screenshots of
// two rooms are comparable, and an untreated room looks untreated. Rescaling to
// the frame's own maximum would make a bare concrete box look exactly as treated
// as a room lined with mineral wool, which is the same defect ADR 0012 already
// rules out for the pressure field.
//
// THE RAMP IS CUBE-ROOT, and that is part of the scale rather than a filter over
// it. Painted concrete is α = 0.01: at an antinode its a is 1% of the ceiling,
// which on a linear ramp is one step of ink and reads as nothing. But an
// untreated room DOES absorb — badly, not not at all — and a view that floors it
// to the page colour tells the opposite lie to the one renormalising tells.
// Perceived lightness goes roughly as the cube root of luminance (this is what
// CIE L* is), so ink = a^(1/3) spends the ramp on what the eye can actually
// separate: 0.01 lands at 22% of the ramp, 0.20 (a 50 mm mineral-wool panel at
// 125 Hz) at 58%, 1.00 at the end. One fixed transfer function, stated in the
// legend, applied to every room and every mode.
//
// THE HUE IS GRAPHITE, rising out of the page's own limewash. Bronze and
// ultramarine are the pressure sign on this stage and mean nothing else (ADR
// 0012); putting a second quantity on those two hues would make both unreadable.
// Absorbed power is a non-negative scalar, so it wants one hue and not two, and
// graphite is already this page's colour for MATERIAL — the wireframe, the
// panels, the openings. Absorption is a property of material. More ink is more
// power leaving the room. (On a light page "brighter" is more ink, not more
// light: a patch doing nothing falls back to the page and disappears, which is
// the most legible possible reading of "no effect".)

const ABSORB_FIELD_PX = 72;    // texels per metre for the shaded sheets
const ABSORB_FIELD_MAX = 288;  // and a per-axis ceiling, so a 12 m wall stays cheap
const RAMP_FROM = [0xD7, 0xDE, 0xDA];  // limewash: a = 0, the page itself
const RAMP_TO = [0x17, 0x1D, 0x1E];    // graphite: a = 1, the physical ceiling

const AXIS_MODE_INDEX = { x: 'nx', y: 'ny', z: 'nz' };
const AXIS_LENGTH = { x: 'lx', y: 'ly', z: 'lz' };

/** The texel grid one absorption sheet is evaluated on. */
export function absorptionRaster(spanU, spanV) {
  const px = Math.min(ABSORB_FIELD_PX, ABSORB_FIELD_MAX / Math.max(spanU, spanV));
  const clamp = (n) => Math.max(8, Math.min(ABSORB_FIELD_MAX, Math.round(n)));
  return { W: clamp(spanU * px), H: clamp(spanV * px) };
}

/**
 * One surface's absorption sheet: the α map, the two |ψ|² tables, and the texel
 * area. Exported because the picture and the self-check integral are the same
 * arithmetic and must stay that way.
 *
 * `info` is { alpha, patches[] } — the surface's own finish as a single number,
 * and the rectangles laid over it, each with its own α, in the surface's (u, v)
 * frame. Openings are patches like any other: a shut one carries its leaf's α, an
 * open one carries 1.0, an ajar one the area-weighted blend of the two.
 */
export function absorptionSheet(room, mode, surface, info) {
  const sheet = SURFACE_SHEET[surface];
  if (!sheet || !info) return null;
  const { spanU, spanV } = sheetSpans(room, sheet);
  if (!(spanU > 0 && spanV > 0)) return null;

  const { W, H } = absorptionRaster(spanU, spanV);
  const du = spanU / W;
  const dv = spanV / H;

  const nU = mode[AXIS_MODE_INDEX[sheet.u]];
  const nV = mode[AXIS_MODE_INDEX[sheet.v]];
  const lenU = room[AXIS_LENGTH[sheet.u]];
  const lenV = room[AXIS_LENGTH[sheet.v]];

  // Midpoint sampling on both axes, so the texel grid is a quadrature rule and
  // not a set of corner probes: the integral below is then the midpoint rule
  // over exactly the pixels drawn.
  const cu2 = new Float64Array(W);
  for (let i = 0; i < W; i++) {
    const c = Math.cos((nU * Math.PI * (i + 0.5) * du) / lenU);
    cu2[i] = c * c;
  }
  // Row 0 is the TOP of the sheet: the texture is uploaded flipY, exactly as the
  // panel raster is, so v runs up the surface while the canvas runs down.
  const cv2 = new Float64Array(H);
  for (let j = 0; j < H; j++) {
    const c = Math.cos((nV * Math.PI * (spanV - (j + 0.5) * dv)) / lenV);
    cv2[j] = c * c;
  }

  const alpha = new Float32Array(W * H).fill(Math.max(0, info.alpha || 0));
  for (const p of info.patches || []) {
    if (!(p.widthM > 0 && p.heightM > 0)) continue;
    const uLo = p.offsetM;
    const uHi = p.offsetM + p.widthM;
    const vLo = p.sillM;
    const vHi = p.sillM + p.heightM;
    const j0 = Math.max(0, Math.floor((spanV - vHi) / dv));
    const j1 = Math.min(H, Math.ceil((spanV - vLo) / dv));
    const i0 = Math.max(0, Math.floor(uLo / du));
    const i1 = Math.min(W, Math.ceil(uHi / du));
    for (let j = j0; j < j1; j++) {
      const v = spanV - (j + 0.5) * dv;
      if (v < vLo || v > vHi) continue;
      for (let i = i0; i < i1; i++) {
        const u = (i + 0.5) * du;
        if (u < uLo || u > uHi) continue;
        alpha[j * W + i] = Math.max(0, p.alpha || 0);
      }
    }
  }

  return { W, H, du, dv, cu2, cv2, alpha, dA: du * dv, spanU, spanV };
}

/**
 * The self-check the Absorption view owes: numerically integrate the rendered
 * a(r) over all six surfaces, against the volume integral, which for a rigid box
 * is exact and needs no quadrature at all —
 *
 *     ∫_V |ψₙ|² dV = V / 2^(number of non-zero mode indices)
 *
 * because ∫₀^L cos²(nπx/L) dx is L for n = 0 and L/2 otherwise. δₙ then follows
 * from the ratio, and the caller can hold it against modeDamping[].bandwidthHz.
 *
 * The core computes damping per mode from position when an assignment carries
 * `position` (ADR 0021). This page sends none, so for its requests Δf is the
 * band figure: 2.2/RT60 from the Eyring value of the octave band containing the
 * mode (ADR 0017), which knows the band's total absorption and nothing about
 * WHERE that absorption sits. This integral does, so the two are not expected to
 * agree: within one band Δf is one number, while δₙ varies with the mode's type
 * and with placement.
 */
export function absorptionIntegral(room, mode, absorption, speedOfSoundMps) {
  if (!mode || !absorption || !absorption.surfaces) return null;
  const perSurface = {};
  let surfaceIntegral = 0;
  for (const surface of Object.keys(SURFACE_SHEET)) {
    const s = absorptionSheet(room, mode, surface, absorption.surfaces[surface]);
    if (!s) continue;
    let acc = 0;
    for (let j = 0; j < s.H; j++) {
      const cv = s.cv2[j];
      const row = j * s.W;
      for (let i = 0; i < s.W; i++) acc += s.alpha[row + i] * s.cu2[i] * cv;
    }
    acc *= s.dA;
    perSurface[surface] = acc;
    surfaceIntegral += acc;
  }
  const nonZero = [mode.nx, mode.ny, mode.nz].filter((n) => n > 0).length;
  const volumeIntegral = (room.lx * room.ly * room.lz) / Math.pow(2, nonZero);
  const c = speedOfSoundMps > 0 ? speedOfSoundMps : 343;
  return {
    perSurface,
    surfaceIntegral,
    volumeIntegral,
    nonZero,
    // δₙ = (c/16)·∫α|ψ|²dS / ∫|ψ|²dV, in reciprocal seconds: the pressure
    // envelope's decay constant, half the energy's.
    deltaN: (c / 16) * (surfaceIntegral / volumeIntegral),
  };
}

/**
 * Evaluate the standing-wave field at one point. Copied from
 * internal/modal/field.go: cos, not sin.
 */
export function fieldAt(room, mode, x, y, z) {
  return (
    Math.cos((mode.nx * Math.PI * x) / room.lx) *
    Math.cos((mode.ny * Math.PI * y) / room.ly) *
    Math.cos((mode.nz * Math.PI * z) / room.lz)
  );
}

/** Sample step and per-axis counts, inclusive of both walls (§4.1). */
export function latticeShape(room) {
  const volume = room.lx * room.ly * room.lz;
  let s = Math.min(0.30, Math.max(0.10, Math.cbrt(volume / MAX_POINTS)));
  let nx, ny, nz;
  // Rigid walls are pressure antinodes, so the boundary samples are the loudest
  // points in the room; dropping them would invert the story.
  for (let guard = 0; guard < 200; guard++) {
    nx = Math.max(2, Math.round(room.lx / s) + 1);
    ny = Math.max(2, Math.round(room.ly / s) + 1);
    nz = Math.max(2, Math.round(room.lz / s) + 1);
    if (nx * ny * nz <= MAX_POINTS) break;
    s *= 1.03;
  }
  return { s, nx, ny, nz, count: nx * ny * nz };
}

export function createStage(canvas, options = {}) {
  const onError = options.onError || (() => {});
  const onViewChange = options.onViewChange || (() => {});

  let renderer;
  try {
    renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: false });
  } catch (err) {
    onError(err);
    return null;
  }
  if (!renderer.getContext()) {
    onError(new Error('no WebGL context'));
    return null;
  }

  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.setClearColor(new THREE.Color(LIMEWASH), 1);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(FOV_DEG, 1, 0.05, 500);
  // The plan view's own camera. Orthographic, because a plan whose far edge is
  // narrower than its near one is not a plan — the whole reason to offer this
  // view is that a nodal plane comes out as one straight line, and perspective
  // would bend it.
  const planCamera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0.01, 500);
  // Room +y is three −z, so this puts room +y up the screen and room +x across
  // it: the plan is read the way the dimensions are entered.
  planCamera.up.set(0, 0, -1);

  const controls = new OrbitControls(camera, canvas);
  controls.enablePan = false;
  controls.enableDamping = true;
  controls.dampingFactor = 0.08;
  // Polar is measured from straight up, so clamping to [10°, 88°] keeps the
  // camera above the floor plane at every zoom level.
  controls.minPolarAngle = THREE.MathUtils.degToRad(10);
  controls.maxPolarAngle = THREE.MathUtils.degToRad(88);

  const shellGroup = new THREE.Group();
  const absorberGroup = new THREE.Group();
  const apertureGroup = new THREE.Group();
  const labelGroup = new THREE.Group();
  const nodalGroup = new THREE.Group();
  const selfNodalGroup = new THREE.Group();
  const absorptionGroup = new THREE.Group();
  scene.add(shellGroup, absorberGroup, apertureGroup, labelGroup,
    nodalGroup, selfNodalGroup, absorptionGroup);
  // Only the still views carry the selected mode's own nodal geometry: in the
  // Room view the lattice is moving and already says where the zeros are by
  // going pale twice a cycle.
  selfNodalGroup.visible = false;
  absorptionGroup.visible = false;

  const uniforms = {
    uPhase: { value: 1 },
    uEnv: { value: 1 },
    uR0: { value: R0 },
    uGain: { value: 1 },
    uScale: { value: 500 },
    uSlice: { value: 0 },
    uSliceY: { value: 0 },
    uSliceHalf: { value: 0 },
    uNeg: { value: new THREE.Color(ULTRAMARINE) },
    uZero: { value: new THREE.Color(LIMEWASH) },
    uPos: { value: new THREE.Color(BRONZE) },
    uRing: { value: new THREE.Color(GRAPHITE) },
  };
  const pointMaterial = new THREE.ShaderMaterial({
    uniforms, vertexShader: VERT, fragmentShader: FRAG, transparent: false,
  });
  let points = null;

  const state = {
    room: null,
    mode: null,
    tauS: null,
    partner: null,
    view: VIEW_ROOM,
    singleStrike: false,
    shape: null,
    ampsTo: null,
    ampsFrom: null,
    // The Absorption view's α map, and whether the sheets built from it are
    // still current. The sheets are built LAZILY — six textures is real work and
    // nothing should pay for it while the view is closed.
    absorption: null,
    absorptionKey: '',
    absorptionBuilt: '',
    // The Sum view. sumEntries is one record per mode with its three cosine
    // tables already resolved; sumAmps is the field at the scrub position.
    sumEntries: null,
    sumAmps: null,
    sumNorm: 1,
    sumGain: 1,
    sumTMaxS: 0,
    sumCostMs: 0,
    scrub: 0,
    dissolveStart: 0,
    playing: true,
    reducedMotion: false,
    running: false,
    settled: false,
    onScreen: true,
    clockStart: 0,
    pausedAt: 0,
    frameHandle: 0,
    framedOnce: false,
    disposed: false,
  };

  // ── Geometry helpers ─────────────────────────────────────────────────────

  // Room coordinates are (x, y, z) with z up; three.js is y-up. This mapping
  // is right-handed, so the room is not mirrored, and it centres the box on the
  // origin so orbiting rotates about the room's middle.
  function toThree(room, x, y, z, out = new THREE.Vector3()) {
    return out.set(x - room.lx / 2, z - room.lz / 2, -(y - room.ly / 2));
  }

  function clearGroup(group) {
    for (const child of group.children.slice()) {
      group.remove(child);
      child.geometry?.dispose();
      if (child.material) {
        if (child.material.map) child.material.map.dispose();
        child.material.dispose();
      }
    }
  }

  // WebGL renders every line at one device pixel regardless of `linewidth`, so
  // the room's edges are thin boxes instead. Their thickness scales with the
  // room, which keeps them at roughly two pixels at the default framing.
  function edgeMesh(a, b, thickness, material) {
    const dir = new THREE.Vector3().subVectors(b, a);
    const len = dir.length();
    const geom = new THREE.BoxGeometry(thickness, len, thickness);
    const mesh = new THREE.Mesh(geom, material);
    mesh.position.copy(a).add(b).multiplyScalar(0.5);
    mesh.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), dir.normalize());
    return mesh;
  }

  function buildShell(room) {
    clearGroup(shellGroup);
    clearGroup(labelGroup);

    const diagonal = Math.hypot(room.lx, room.ly, room.lz);
    const thickness = diagonal * 0.0037;
    const graphite = new THREE.MeshBasicMaterial({ color: new THREE.Color(GRAPHITE) });

    const c = [];
    for (const z of [0, room.lz]) {
      for (const y of [0, room.ly]) {
        for (const x of [0, room.lx]) c.push(toThree(room, x, y, z));
      }
    }
    // Indices into c: bit 0 = x, bit 1 = y, bit 2 = z.
    const edges = [
      [0, 1], [2, 3], [4, 5], [6, 7],
      [0, 2], [1, 3], [4, 6], [5, 7],
      [0, 4], [1, 5], [2, 6], [3, 7],
    ];
    for (const [i, j] of edges) shellGroup.add(edgeMesh(c[i], c[j], thickness, graphite));

    // Floor grid, 0.5 m.
    const gridPts = [];
    for (let x = GRID_M; x < room.lx - 1e-9; x += GRID_M) {
      gridPts.push(toThree(room, x, 0, 0), toThree(room, x, room.ly, 0));
    }
    for (let y = GRID_M; y < room.ly - 1e-9; y += GRID_M) {
      gridPts.push(toThree(room, 0, y, 0), toThree(room, room.lx, y, 0));
    }
    if (gridPts.length) {
      const g = new THREE.BufferGeometry().setFromPoints(gridPts);
      shellGroup.add(new THREE.LineSegments(g, new THREE.LineBasicMaterial({
        color: new THREE.Color(GRAPHITE), transparent: true, opacity: 0.12,
      })));
    }

    // Wall letters, so the naming used in the controls means something in
    // space. They stand clear of the footprint and carry a plaster chip behind
    // them, so a letter for a wall facing away from the camera still reads as a
    // label rather than as something drawn on the near wall.
    const out = letterOut(diagonal);
    const letterAt = {
      WALL_A: toThree(room, room.lx / 2, -out, 0),
      WALL_C: toThree(room, room.lx / 2, room.ly + out, 0),
      WALL_B: toThree(room, -out, room.ly / 2, 0),
      WALL_D: toThree(room, room.lx + out, room.ly / 2, 0),
    };
    for (const [wall, pos] of Object.entries(letterAt)) {
      const sprite = makeLetterSprite(wall.slice(-1));
      sprite.position.copy(pos);
      sprite.scale.setScalar(diagonal * LETTER_SIZE_F);
      labelGroup.add(sprite);
    }
  }

  function makeLetterSprite(letter) {
    const size = 64;
    const cv = document.createElement('canvas');
    cv.width = size; cv.height = size;
    const ctx = cv.getContext('2d');
    ctx.fillStyle = PLASTER;
    ctx.beginPath();
    ctx.arc(size / 2, size / 2, 22, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = GRAPHITE;
    ctx.font = '600 30px "IBM Plex Mono", monospace';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(letter, size / 2, size / 2 + 2);
    const tex = new THREE.CanvasTexture(cv);
    tex.colorSpace = THREE.SRGBColorSpace;
    return new THREE.Sprite(new THREE.SpriteMaterial({
      map: tex, transparent: true, depthTest: false,
    }));
  }

  // Openings are drawn in graphite, not in a pressure hue, because they are
  // material and not field. The rectangle comes from the response's placements
  // array whenever one exists, so the picture is the geometry the core resolved.
  function buildApertures(room, placements) {
    clearGroup(apertureGroup);
    for (const p of placements || []) {
      const plane = WALL_PLANE[p.onWall];
      if (!plane) continue;
      const corners = apertureCorners(room, p, plane);
      if (!corners) continue;

      const geom = new THREE.BufferGeometry();
      const pos = new Float32Array(4 * 3);
      corners.forEach((v, i) => { pos[i * 3] = v.x; pos[i * 3 + 1] = v.y; pos[i * 3 + 2] = v.z; });
      geom.setAttribute('position', new THREE.BufferAttribute(pos, 3));
      geom.setAttribute('uv', new THREE.BufferAttribute(new Float32Array([0, 0, 1, 0, 1, 1, 0, 1]), 2));
      geom.setIndex([0, 1, 2, 0, 2, 3]);

      const tex = apertureTexture(p);
      const mesh = new THREE.Mesh(geom, new THREE.MeshBasicMaterial({
        map: tex, transparent: true, side: THREE.DoubleSide, depthWrite: false,
      }));
      // Over any panel, never under one. state.js will not let a panel be moved
      // onto an opening, so the two never actually meet; this stays as the
      // backstop, because if they ever did the hole is the thing that has to
      // stay legible.
      mesh.renderOrder = 2;
      apertureGroup.add(mesh);
    }
  }

  function apertureCorners(room, p, plane) {
    const w = p.widthM;
    const h = p.heightM;
    const z0 = p.sillM;
    const z1 = p.sillM + h;
    const a = p.offsetM;
    const b = p.offsetM + w;
    if (!(w > 0 && h > 0)) return null;

    // Nudged a few millimetres clear of the wall plane so the fill and the
    // wireframe never fight over the same depth.
    const eps = 0.004;
    if (plane.axis === 'y') {
      const y = plane.at === 0 ? -eps : room.ly + eps;
      return [
        toThree(room, a, y, z0), toThree(room, b, y, z0),
        toThree(room, b, y, z1), toThree(room, a, y, z1),
      ];
    }
    const x = plane.at === 0 ? -eps : room.lx + eps;
    return [
      toThree(room, x, a, z0), toThree(room, x, b, z0),
      toThree(room, x, b, z1), toThree(room, x, a, z1),
    ];
  }

  // Door: graphite at 14% with a fine outline. Window: 45° cross-hatch with the
  // same outline. Drawn into a texture sized in world units, so the hatch pitch
  // is constant in metres rather than stretching with the opening.
  function apertureTexture(p) {
    const px = 180;
    const cv = document.createElement('canvas');
    cv.width = Math.max(8, Math.round(p.widthM * px));
    cv.height = Math.max(8, Math.round(p.heightM * px));
    const ctx = cv.getContext('2d');
    ctx.clearRect(0, 0, cv.width, cv.height);

    if (p.kind === 'DOOR') {
      ctx.fillStyle = 'rgba(23,29,30,0.14)';
      ctx.fillRect(0, 0, cv.width, cv.height);
    } else {
      ctx.strokeStyle = 'rgba(23,29,30,0.30)';
      ctx.lineWidth = 1;
      const pitch = 12;
      for (let i = -cv.height; i < cv.width + cv.height; i += pitch) {
        ctx.beginPath(); ctx.moveTo(i, 0); ctx.lineTo(i + cv.height, cv.height); ctx.stroke();
        ctx.beginPath(); ctx.moveTo(i, cv.height); ctx.lineTo(i + cv.height, 0); ctx.stroke();
      }
    }
    ctx.strokeStyle = GRAPHITE;
    ctx.lineWidth = 3;
    ctx.strokeRect(1.5, 1.5, cv.width - 3, cv.height - 3);

    const tex = new THREE.CanvasTexture(cv);
    tex.colorSpace = THREE.SRGBColorSpace;
    // The texture is drawn top-down; the quad's v runs bottom-up.
    tex.flipY = true;
    return tex;
  }

  // ── Phonoabsorbents ──────────────────────────────────────────────────────

  /** The surface's own rectangle, nudged clear of the plane like an opening. */
  function sheetCorners(room, surface) {
    const sheet = SURFACE_SHEET[surface];
    const { spanU, spanV } = sheetSpans(room, sheet);
    const len = { x: room.lx, y: room.ly, z: room.lz };
    // Inside the aperture's own 4 mm, so a panel and an opening on one wall
    // never fight over the same depth.
    const at = len[sheet.fixed] * sheet.at + sheet.sign * 0.003;
    const pt = (u, v) => {
      const c = { x: 0, y: 0, z: 0 };
      c[sheet.u] = u; c[sheet.v] = v; c[sheet.fixed] = at;
      return toThree(room, c.x, c.y, c.z);
    };
    return [pt(0, 0), pt(spanU, 0), pt(spanU, spanV), pt(0, spanV)];
  }

  function buildAbsorbers(room, absorbers) {
    clearGroup(absorberGroup);
    const bySurface = new Map();
    for (const a of absorbers || []) {
      if (!SURFACE_SHEET[a.surface] || !(a.widthM > 0 && a.heightM > 0)) continue;
      if (!bySurface.has(a.surface)) bySurface.set(a.surface, []);
      bySurface.get(a.surface).push(a);
    }
    for (const [surface, list] of bySurface) {
      const tex = absorberTexture(surface, room, list);
      if (!tex) continue;
      const corners = sheetCorners(room, surface);
      const geom = new THREE.BufferGeometry();
      const pos = new Float32Array(4 * 3);
      corners.forEach((v, i) => { pos[i * 3] = v.x; pos[i * 3 + 1] = v.y; pos[i * 3 + 2] = v.z; });
      geom.setAttribute('position', new THREE.BufferAttribute(pos, 3));
      geom.setAttribute('uv', new THREE.BufferAttribute(new Float32Array([0, 0, 1, 0, 1, 1, 0, 1]), 2));
      geom.setIndex([0, 1, 2, 0, 2, 3]);
      const mesh = new THREE.Mesh(geom, new THREE.MeshBasicMaterial({
        map: tex, transparent: true, side: THREE.DoubleSide, depthWrite: false,
      }));
      mesh.renderOrder = 1;
      absorberGroup.add(mesh);
    }
  }

  // ── The absorption sheets ────────────────────────────────────────────────

  /**
   * One surface's shaded sheet. The colour is the fixed absolute ramp described
   * at the head of this file — a^(1/3) from limewash to graphite, never fitted
   * to the frame — and every patch is outlined in plaster afterwards so that a
   * panel doing nothing is still visibly a panel. "Same material, same area, no
   * effect" is only legible if the rectangle survives going pale.
   */
  function absorptionTexture(room, mode, surface, info) {
    const s = absorptionSheet(room, mode, surface, info);
    if (!s) return null;

    const cv = document.createElement('canvas');
    cv.width = s.W; cv.height = s.H;
    const ctx = cv.getContext('2d');
    const img = ctx.createImageData(s.W, s.H);
    const px = img.data;
    for (let j = 0; j < s.H; j++) {
      const cvv = s.cv2[j];
      const row = j * s.W;
      for (let i = 0; i < s.W; i++) {
        const n = row + i;
        const a = Math.min(1, Math.max(0, s.alpha[n] * s.cu2[i] * cvv));
        const k = Math.cbrt(a);
        const o = n * 4;
        px[o] = RAMP_FROM[0] + k * (RAMP_TO[0] - RAMP_FROM[0]);
        px[o + 1] = RAMP_FROM[1] + k * (RAMP_TO[1] - RAMP_FROM[1]);
        px[o + 2] = RAMP_FROM[2] + k * (RAMP_TO[2] - RAMP_FROM[2]);
        px[o + 3] = 255;
      }
    }
    ctx.putImageData(img, 0, 0);

    // Plaster, not graphite: this hairline has to read against both ends of the
    // ramp, and a graphite line on a graphite patch is not a line.
    ctx.strokeStyle = 'rgba(234,239,236,0.86)';
    ctx.lineWidth = Math.max(1, Math.min(s.W, s.H) / 110);
    for (const p of info.patches || []) {
      if (!(p.widthM > 0 && p.heightM > 0)) continue;
      const r = panelRect(p, s.spanU, s.spanV, s.W, s.H);
      ctx.strokeRect(r.x, r.y, r.w, r.h);
    }

    const tex = new THREE.CanvasTexture(cv);
    tex.colorSpace = THREE.SRGBColorSpace;
    tex.flipY = true;
    return tex;
  }

  /** The outward normal of a surface, in three-space. */
  function outwardNormal(sheet) {
    // toThree maps room +x to three +x, room +y to three −z, room +z to three +y.
    const map = { x: [1, 0, 0], y: [0, 0, -1], z: [0, 1, 0] };
    const [x, y, z] = map[sheet.fixed];
    return new THREE.Vector3(x, y, z).multiplyScalar(sheet.sign);
  }

  function buildAbsorption(room, mode, absorption) {
    clearGroup(absorptionGroup);
    if (!mode || !absorption || !absorption.surfaces) return;

    for (const surface of Object.keys(SURFACE_SHEET)) {
      const info = absorption.surfaces[surface];
      if (!info) continue;
      const tex = absorptionTexture(room, mode, surface, info);
      if (!tex) continue;

      const corners = sheetCorners(room, surface);
      const geom = new THREE.BufferGeometry();
      const pos = new Float32Array(4 * 3);
      corners.forEach((v, i) => { pos[i * 3] = v.x; pos[i * 3 + 1] = v.y; pos[i * 3 + 2] = v.z; });
      geom.setAttribute('position', new THREE.BufferAttribute(pos, 3));
      geom.setAttribute('uv', new THREE.BufferAttribute(new Float32Array([0, 0, 1, 0, 1, 1, 0, 1]), 2));

      // Wound so the front face points OUT of the room, then drawn back-face
      // only. The reader is outside the box and the near three sheets are
      // therefore culled, which is what makes this a view INTO a room rather
      // than a shaded solid showing three of its outsides. The (u, v) frames do
      // not share a handedness — SURFACE_SHEET's `sign` alternates — so the
      // winding is decided from the geometry rather than assumed.
      const e1 = new THREE.Vector3().subVectors(corners[1], corners[0]);
      const e2 = new THREE.Vector3().subVectors(corners[3], corners[0]);
      const facing = new THREE.Vector3().crossVectors(e1, e2);
      const out = outwardNormal(SURFACE_SHEET[surface]);
      geom.setIndex(facing.dot(out) >= 0 ? [0, 1, 2, 0, 2, 3] : [0, 2, 1, 0, 3, 2]);

      absorptionGroup.add(new THREE.Mesh(geom, new THREE.MeshBasicMaterial({
        map: tex, side: THREE.BackSide,
      })));
    }
  }

  // Six textures is real work, so it is only ever done for a view that is open.
  // The key is every input the sheets depend on; anything else changing costs
  // nothing at all.
  function absorptionKeyOf(room, mode, absorption) {
    if (!room || !mode || !absorption) return '';
    return `${room.lx},${room.ly},${room.lz}|${mode.nx},${mode.ny},${mode.nz}|`
      + JSON.stringify(absorption.surfaces || {});
  }

  function syncAbsorption() {
    if (state.view !== VIEW_ABSORPTION) return;
    if (state.absorptionBuilt === state.absorptionKey && absorptionGroup.children.length) return;
    buildAbsorption(state.room, state.mode, state.absorption);
    state.absorptionBuilt = state.absorptionKey;
  }

  // ── Nodal geometry ───────────────────────────────────────────────────────

  /** Where a mode's pressure is exactly zero. Capped at 12 planes to stay read. */
  function nodalPlanes(room, mode) {
    const planes = [];
    for (let k = 0; k < mode.nx && planes.length < 12; k++) {
      planes.push({ axis: 'x', at: (room.lx * (2 * k + 1)) / (2 * mode.nx) });
    }
    for (let k = 0; k < mode.ny && planes.length < 12; k++) {
      planes.push({ axis: 'y', at: (room.ly * (2 * k + 1)) / (2 * mode.ny) });
    }
    for (let k = 0; k < mode.nz && planes.length < 12; k++) {
      planes.push({ axis: 'z', at: (room.lz * (2 * k + 1)) / (2 * mode.nz) });
    }
    return planes;
  }

  function planeQuad(room, pl) {
    if (pl.axis === 'x') {
      return [[pl.at, 0, 0], [pl.at, room.ly, 0], [pl.at, room.ly, room.lz], [pl.at, 0, room.lz]];
    }
    if (pl.axis === 'y') {
      return [[0, pl.at, 0], [room.lx, pl.at, 0], [room.lx, pl.at, room.lz], [0, pl.at, room.lz]];
    }
    return [[0, 0, pl.at], [room.lx, 0, pl.at], [room.lx, room.ly, pl.at], [0, room.ly, pl.at]];
  }

  // The selected mode's OWN nodal planes, drawn only in the two still views.
  // Where the partner outline is a dashed silhouette, this is a faint sheet with
  // a solid edge, so both sets on screen at once never read as one set. In the
  // plan view a vertical sheet comes out as a single line, which is the whole
  // reason that view exists.
  function buildSelfNodal(room, mode) {
    clearGroup(selfNodalGroup);
    if (!mode) return;
    const planes = nodalPlanes(room, mode);
    if (!planes.length) return;

    const pts = [];
    for (const pl of planes) {
      const quad = planeQuad(room, pl);
      const pos = new Float32Array(12);
      quad.forEach((c, i) => {
        const v = toThree(room, c[0], c[1], c[2]);
        pos[i * 3] = v.x; pos[i * 3 + 1] = v.y; pos[i * 3 + 2] = v.z;
      });
      const geom = new THREE.BufferGeometry();
      geom.setAttribute('position', new THREE.BufferAttribute(pos, 3));
      geom.setIndex([0, 1, 2, 0, 2, 3]);
      selfNodalGroup.add(new THREE.Mesh(geom, new THREE.MeshBasicMaterial({
        color: new THREE.Color(GRAPHITE), transparent: true, opacity: 0.11,
        side: THREE.DoubleSide, depthWrite: false,
      })));
      for (let i = 0; i < 4; i++) {
        const a = quad[i];
        const b = quad[(i + 1) % 4];
        pts.push(toThree(room, a[0], a[1], a[2]), toThree(room, b[0], b[1], b[2]));
      }
    }
    const geom = new THREE.BufferGeometry().setFromPoints(pts);
    selfNodalGroup.add(new THREE.LineSegments(geom, new THREE.LineBasicMaterial({
      color: new THREE.Color(GRAPHITE), transparent: true, opacity: 0.72,
    })));
  }

  // The dashed silhouette of a bracketed partner's nodal planes: the two modes
  // are heard as one peak, so the second one's geometry belongs on screen too.
  function buildNodalOutline(room, partner) {
    clearGroup(nodalGroup);
    if (!partner) return;

    const planes = nodalPlanes(room, partner);
    if (!planes.length) return;

    const pts = [];
    for (const pl of planes) {
      const quad = planeQuad(room, pl);
      for (let i = 0; i < 4; i++) {
        const a = quad[i];
        const b = quad[(i + 1) % 4];
        pts.push(toThree(room, a[0], a[1], a[2]), toThree(room, b[0], b[1], b[2]));
      }
    }
    const geom = new THREE.BufferGeometry().setFromPoints(pts);
    const line = new THREE.LineSegments(geom, new THREE.LineDashedMaterial({
      color: new THREE.Color(GRAPHITE), transparent: true, opacity: 0.45,
      dashSize: 0.09, gapSize: 0.07,
    }));
    line.computeLineDistances();
    nodalGroup.add(line);
  }

  // ── The lattice ──────────────────────────────────────────────────────────

  function buildLattice(room, mode, forceRebuild) {
    const shape = latticeShape(room);
    const rebuildGeometry =
      forceRebuild || !points || !state.shape || state.shape.count !== shape.count;

    const amps = new Float32Array(shape.count);
    let positions = rebuildGeometry ? new Float32Array(shape.count * 3) : null;

    let i = 0;
    const v = new THREE.Vector3();
    for (let iz = 0; iz < shape.nz; iz++) {
      const z = (room.lz * iz) / (shape.nz - 1);
      const cz = Math.cos((mode.nz * Math.PI * z) / room.lz);
      for (let iy = 0; iy < shape.ny; iy++) {
        const y = (room.ly * iy) / (shape.ny - 1);
        const cy = Math.cos((mode.ny * Math.PI * y) / room.ly);
        for (let ix = 0; ix < shape.nx; ix++) {
          const x = (room.lx * ix) / (shape.nx - 1);
          amps[i] = Math.cos((mode.nx * Math.PI * x) / room.lx) * cy * cz;
          if (positions) {
            toThree(room, x, y, z, v);
            positions[i * 3] = v.x; positions[i * 3 + 1] = v.y; positions[i * 3 + 2] = v.z;
          }
          i++;
        }
      }
    }

    if (rebuildGeometry) {
      if (points) {
        scene.remove(points);
        points.geometry.dispose();
        points = null;
      }
      const geom = new THREE.BufferGeometry();
      geom.setAttribute('position', new THREE.BufferAttribute(positions, 3));
      geom.setAttribute('amp', new THREE.BufferAttribute(new Float32Array(amps), 1));
      points = new THREE.Points(geom, pointMaterial);
      points.frustumCulled = false;
      scene.add(points);
      state.ampsFrom = null;
    } else {
      // Same grid, new mode: cross-dissolve the old amplitudes into the new.
      state.ampsFrom = Float32Array.from(points.geometry.getAttribute('amp').array);
    }

    state.shape = shape;
    state.ampsTo = amps;
    state.dissolveStart = performance.now();
    if (!state.ampsFrom) writeAmps(amps);
  }

  function writeAmps(source) {
    if (!points) return;
    const attr = points.geometry.getAttribute('amp');
    attr.array.set(source);
    attr.needsUpdate = true;
  }

  function stepDissolve(now) {
    if (!state.ampsFrom || !points) return;
    const t = (now - state.dissolveStart) / (DISSOLVE_S * 1000);
    if (state.reducedMotion || t >= 1) {
      writeAmps(state.ampsTo);
      state.ampsFrom = null;
      return;
    }
    const k = 1 - Math.pow(1 - t, 3);
    const attr = points.geometry.getAttribute('amp');
    const out = attr.array;
    for (let i = 0; i < out.length; i++) {
      out[i] = state.ampsFrom[i] + (state.ampsTo[i] - state.ampsFrom[i]) * k;
    }
    attr.needsUpdate = true;
  }

  // ── The sum of every mode ────────────────────────────────────────────────
  //
  // What the Sum view draws:
  //
  //     p(r, t) = Σₙ wₙ · ψₙ(r) · cos(2π·fₙ·t) · e^(−t/(2·τₙ))
  //
  // Every term comes off the wire. wₙ is modes[].energyWeight — 1.0 axial, 0.5
  // tangential, 0.25 oblique — and is NOT invented here, for two reasons: it is
  // the same weighting curve.js already sums, so the chart and the picture agree
  // about which modes matter; and it approximates a corner source, which excites
  // every mode at once and is the standard worst case. fₙ is modes[].freqHz and
  // τₙ is modeDamping[].tauS, neither recomputed (ADR 0017). The envelope decays
  // in 2τ and not τ, because τ is the ENERGY time constant and pressure is its
  // square root — the same factor of two envelopeAt() carries.
  //
  // At t = 0 every cosine is 1 and every exponential is 1, so every mode is in
  // phase. That is the impulse: one sharp peak that immediately falls apart.
  //
  // WHY THIS IS FROZEN, WITH A SCRUB, AND NOT AN ANIMATION. This is the whole
  // performance strategy and it is not a matter of taste:
  //
  //   · 92 modes over 12000 lattice points is ~1.1M evaluations. Per frame at
  //     60 fps that is 66M/s of JavaScript, which it will not do.
  //   · but ψₙ(r) is fixed per mode per point. Only cos(2π·fₙ·t)·e^(−t/(2τₙ))
  //     moves with t, and that is ONE scalar per mode.
  //   · so the sum is recomputed once per scrub position — a few milliseconds,
  //     which is nothing for a discrete update — and never per frame.
  //
  // THE LOOP STAYS STOPPED IN THIS VIEW, exactly as it does for Field and Plan:
  // animating() is false here and setScrub paints one frame directly. That is
  // load-bearing, not tidiness. Continuous rendering on this stage was measured
  // once at ≈900% CPU across 9 cores for 14 minutes with the resident set still
  // climbing, which is what BUDGET_S exists to prevent; a new view that quietly
  // reintroduced it would undo that.
  //
  // ψ needs no precomputed matrix. A 12000 × 92 float matrix is ~4.4 MB and was
  // measured against the alternative rather than assumed: ψₙ is separable, so
  // three one-dimensional cosine tables per mode (a few hundred floats in total)
  // reduce the inner loop to two multiplies and an add, and a whole recompute
  // costs single-digit milliseconds. The matrix buys nothing and costs megabytes.

  // How far the scrub runs: 2·τ_max·ln 10, where the LONGEST-lived mode in this
  // room has fallen to a tenth of its own starting pressure, −20 dB.
  //
  // Three things about that choice. It comes from the τ values actually present,
  // not from a constant, so a treated room's scrub is SHORTER than a live one's
  // — which is the difference this whole page is about, and a fixed window would
  // hide it. It is the longest τ and not the mean, so the window always contains
  // the last mode still ringing rather than cutting it off. And a tenth is the
  // same threshold the readout counts modes by, so the window ends exactly when
  // the last mode stops being counted: one number, used twice, instead of two
  // that a reader has to reconcile.
  //
  // Taken from the short end deliberately, for the same reason STRIKE_S is. A
  // scrub whose last third is an empty room is a third of a control wasted, and
  // the picture is gone before the arithmetic is — the shader culls a point once
  // it falls under about a tenth of full scale, so the room reads as silent well
  // before −60 dB. Measured on the reference room the field is still legible at
  // the far end of this window and empty a little past it.
  const SUM_TAIL = Math.log(10);

  function buildSum(room, modes, damping) {
    state.sumEntries = null;
    state.sumAmps = null;
    state.sumNorm = 1;
    state.sumGain = 1;
    state.sumTMaxS = 0;
    if (!points || !state.shape || !modes || !modes.length || !damping) return;

    const shape = state.shape;
    // cos(nπ·x_i/L) with x_i = L·i/(count−1) is cos(nπ·i/(count−1)): the room's
    // length cancels, so one table per axis per distinct index serves every mode
    // that shares it.
    const cache = { x: new Map(), y: new Map(), z: new Map() };
    const table = (axis, n, count) => {
      const hit = cache[axis].get(n);
      if (hit) return hit;
      const t = new Float64Array(count);
      const last = Math.max(1, count - 1);
      for (let i = 0; i < count; i++) t[i] = Math.cos((n * Math.PI * i) / last);
      cache[axis].set(n, t);
      return t;
    };

    const entries = [];
    let norm = 0;
    let tauMax = 0;
    for (let m = 0; m < modes.length; m++) {
      const d = damping[m];
      if (!d || !(d.tauS > 0)) continue;
      const w = Number.isFinite(modes[m].energyWeight) ? modes[m].energyWeight : 1;
      entries.push({
        w,
        f: modes[m].freqHz,
        tau: d.tauS,
        cx: table('x', modes[m].nx, shape.nx),
        cy: table('y', modes[m].ny, shape.ny),
        cz: table('z', modes[m].nz, shape.nz),
      });
      norm += Math.abs(w);
      if (d.tauS > tauMax) tauMax = d.tauS;
    }
    if (!entries.length) return;
    state.sumEntries = entries;
    state.sumAmps = new Float32Array(shape.count);

    // ── THE NORMALISATION, ONCE, HELD FOR THE WHOLE SCRUB ───────────────────
    //
    // The single-mode views' fixed ±1 would clip badly here: the sum's t = 0
    // peak is Σ|wₙ|, which grows with the modal ceiling, so 92 modes in phase
    // are far past 1. That peak is known EXACTLY and needs no max-finding pass:
    // ψₙ(0, 0, 0) = 1 for every mode, so the origin corner attains Σ|wₙ| at
    // t = 0, and the triangle inequality says nothing anywhere can beat it.
    // (Only that one corner does. At x = Lx the factor is cos(nₓπ) = (−1)^nₓ,
    // so the other seven corners take a signed sum and partly cancel — which is
    // why the strike shows up as ONE bright corner and not eight.)
    //
    // Dividing by it puts t = 0 on exactly ±1. It is fixed for the whole scrub
    // and stated in the legend; it is never refitted per scrub position, which
    // would hold the picture at constant brightness and erase the decay.
    state.sumNorm = norm > 0 ? norm : 1;
    state.sumTMaxS = 2 * tauMax * SUM_TAIL;

    // ── AND THE EXPOSURE, WHICH IS A SEPARATE THING AND IS ALSO DERIVED ─────
    //
    // The scale above is right and, on its own, unwatchable. At t = 0 every mode
    // is in phase and they add to Σ|wₙ|. An instant later they are not, and they
    // add in quadrature to about √(Σwₙ²) — measured on the reference room the
    // peak falls from 1.000 to 0.137 within a tenth of the scrub and to 0.010 by
    // the end of it. The vertex shader culls any point under about a tenth of
    // full scale, deliberately, so that a node vanishes instead of surviving as
    // a speck; against a ring that never gets above 0.14 that cull erases the
    // entire view after its first frame.
    //
    // So the Sum view — and no other — is EXPOSED for the ring rather than for
    // the strike, by the sum's own crest factor
    //
    //     gain = Σ|wₙ| / √(Σwₙ²)
    //
    // which is not a taste-chosen brightness but the exact number saying how
    // much taller a coherent impulse is than the incoherent ring it decays into.
    // The strike is then off the top of the scale — which is the truth about an
    // impulse and reads as one — and the ring occupies the scale it deserves,
    // still decaying to darkness by the end of the window rather than being held
    // up there. The figure is printed in the legend, so nothing is hidden, and
    // it changes ONLY with the mode set, never with t: two scrub positions and
    // two rooms stay comparable, which is the whole of ADR 0012's rule.
    let sq = 0;
    for (const e of entries) sq += e.w * e.w;
    state.sumGain = sq > 0 ? state.sumNorm / Math.sqrt(sq) : 1;
  }

  function scrubSeconds() {
    return state.scrub * state.sumTMaxS;
  }

  function computeSum(tSeconds) {
    if (!state.sumEntries || !state.sumAmps || !state.shape) return;
    const t0 = performance.now();
    const out = state.sumAmps;
    out.fill(0);
    const { nx, ny, nz } = state.shape;
    for (const e of state.sumEntries) {
      const k = e.w * Math.cos(2 * Math.PI * e.f * tSeconds) * Math.exp(-tSeconds / (2 * e.tau));
      // A mode whose contribution is below a ten-thousandth of the normalised
      // scale cannot move a pixel, and skipping it is why scrubbing gets CHEAPER
      // as the field dies — which is exactly the shape of the thing being shown.
      if (Math.abs(k) < 1e-5 * state.sumNorm) continue;
      const { cx, cy, cz } = e;
      let i = 0;
      for (let iz = 0; iz < nz; iz++) {
        const a = k * cz[iz];
        for (let iy = 0; iy < ny; iy++) {
          const b = a * cy[iy];
          for (let ix = 0; ix < nx; ix++) out[i++] += b * cx[ix];
        }
      }
    }
    const inv = 1 / state.sumNorm;
    for (let i = 0; i < out.length; i++) out[i] *= inv;
    state.sumCostMs = performance.now() - t0;
  }

  /**
   * Hand the `amp` attribute back and forth. The Sum view writes the summed
   * field into the same buffer the single mode uses, so entering and leaving it
   * must restore what was there.
   *
   * A cross-dissolve in flight is FINISHED first rather than left to overwrite
   * the sum on its next frame — and finishing it clears `ampsFrom`, which is
   * what keeps animating() false and the loop stopped in this view.
   */
  function syncSum() {
    if (!points) return;
    if (state.view === VIEW_SUM) {
      if (state.ampsFrom) {
        writeAmps(state.ampsTo);
        state.ampsFrom = null;
      }
      if (!state.sumEntries) return;
      computeSum(scrubSeconds());
      writeAmps(state.sumAmps);
      return;
    }
    if (state.ampsTo && !state.ampsFrom) writeAmps(state.ampsTo);
  }

  /**
   * Where the scrub is, and what is left of the room at that instant.
   *
   * `peak` is a READING, not the scale: the loudest point in the room at this
   * instant as a fraction of the strike. It is reported and never fed back into
   * the normalisation — refitting the display to it is exactly what would make
   * the decay stop looking like a decay.
   */
  function scrubInfo() {
    const t = scrubSeconds();
    let alive = 0;
    let topHz = 0;
    for (const e of state.sumEntries || []) {
      if (Math.exp(-t / (2 * e.tau)) < 0.1) continue;
      alive++;
      if (e.f > topHz) topHz = e.f;
    }
    let peak = 0;
    for (const v of state.sumAmps || []) {
      const a = v < 0 ? -v : v;
      if (a > peak) peak = a;
    }
    return {
      fraction: state.scrub,
      tS: t,
      tMaxS: state.sumTMaxS,
      total: (state.sumEntries || []).length,
      alive,
      topHz,
      peak,
      gain: state.sumGain,
      costMs: state.sumCostMs,
    };
  }

  // ── Camera ───────────────────────────────────────────────────────────────

  function frameRoom(room, { animate = true } = {}) {
    const diagonal = Math.hypot(room.lx, room.ly, room.lz);
    const radius = diagonal / 2;
    const vFov = THREE.MathUtils.degToRad(FOV_DEG);
    const aspect = camera.aspect || 1;
    const hFov = 2 * Math.atan(Math.tan(vFov / 2) * aspect);
    const fitFov = Math.min(vFov, hFov);
    const distance = (radius / Math.sin(fitFov / 2)) * 1.12; // 12% margin

    controls.minDistance = 0.6 * diagonal;
    controls.maxDistance = 3 * diagonal;

    const azim = THREE.MathUtils.degToRad(38);
    const elev = THREE.MathUtils.degToRad(22);
    const d = THREE.MathUtils.clamp(distance, controls.minDistance, controls.maxDistance);
    const target = new THREE.Vector3(0, 0, 0);
    const to = new THREE.Vector3(
      d * Math.cos(elev) * Math.sin(azim),
      d * Math.sin(elev),
      d * Math.cos(elev) * Math.cos(azim),
    );

    if (!animate || state.reducedMotion) {
      camera.position.copy(to);
      controls.target.copy(target);
      controls.update();
      return;
    }
    const from = camera.position.clone();
    const start = performance.now();
    const tick = () => {
      const t = Math.min(1, (performance.now() - start) / 400);
      const k = 1 - Math.pow(1 - t, 3);
      camera.position.lerpVectors(from, to, k);
      controls.update();
      if (t < 1) requestAnimationFrame(tick);
    };
    tick();
  }

  // The plan is framed to the footprint PLUS the wall letters standing outside
  // it, not to the footprint alone. A plan is where a reader most needs to know
  // which wall is which, and the perspective view only gets away with framing to
  // the room's bounding sphere because perspective happens to leave the letters
  // inside the frame; orthographic does not. The margin is smaller than the 12%
  // the perspective view leaves because the letters are most of it already.
  function framePlan(room) {
    const rect = canvas.getBoundingClientRect();
    // The plan is framed into the space BELOW the view rotator, not into the
    // whole frame. Room and Field never needed this: their wall letters stand on
    // the floor plane and land in the lower half, so the top strip really is
    // empty. The plan lays the room out flat and puts wall C's letter on the
    // frame's centre line a few pixels down from the top — measured at 17px into
    // a 390px frame — which is exactly where the view's name now sits. Framing to
    // the free region keeps "nothing is ever drawn in the top strip" true for all
    // three views instead of true for two of them.
    const heightPx = Math.max(1, rect.height || 1);
    const freePx = Math.max(1, heightPx - PLAN_RESERVE_PX);
    const aspect = Math.max(0.05, (rect.width || 1) / freePx);
    const diagonal = Math.hypot(room.lx, room.ly, room.lz);
    const pad = letterOut(diagonal) + (diagonal * LETTER_SIZE_F) / 2;
    let hw = (room.lx / 2 + pad) * 1.05;
    let hh = (room.ly / 2 + pad) * 1.05;
    if (hw / hh < aspect) hw = hh * aspect; else hh = hw / aspect;
    // hh is the half-height of the FREE region; the reserved band is added back
    // on the top side only. An orthographic frustum may be asymmetric, so this
    // needs no second camera and no moved target — and because the band is
    // converted at the free region's own scale, a metre stays the same number of
    // pixels and updateScale's px-per-metre is unchanged.
    const band = PLAN_RESERVE_PX * ((2 * hh) / freePx);
    const d = Math.hypot(room.lx, room.ly, room.lz);
    planCamera.left = -hw; planCamera.right = hw;
    planCamera.top = hh + band; planCamera.bottom = -hh;
    planCamera.near = 0.01;
    planCamera.far = d * 3;
    planCamera.position.set(0, d, 0);
    planCamera.lookAt(0, 0, 0);
    planCamera.updateProjectionMatrix();
    planCamera.updateMatrixWorld();
  }

  // ── Loop ─────────────────────────────────────────────────────────────────

  function activeCamera() {
    return state.view === VIEW_PLAN ? planCamera : camera;
  }

  /** Which single lattice layer the plan view keeps, and how thick the slab is. */
  function updateSlice() {
    const on = state.view === VIEW_PLAN && !!state.room && !!state.shape;
    uniforms.uSlice.value = on ? 1 : 0;
    if (!on) return;
    const nz = state.shape.nz;
    const step = state.room.lz / Math.max(1, nz - 1);
    // The sample nearest mid height. Half a step of slab, less a hair, so
    // exactly one layer survives however the lattice happened to divide.
    const k = Math.round((nz - 1) / 2);
    uniforms.uSliceY.value = k * step - state.room.lz / 2;
    uniforms.uSliceHalf.value = step * 0.45;
  }

  function updateScale() {
    const buffer = renderer.getDrawingBufferSize(new THREE.Vector2());
    if (state.view === VIEW_PLAN) {
      // The shader divides by the point's depth, which is the right thing under
      // perspective and meaningless under an orthographic camera, where a metre
      // is the same number of pixels everywhere. Depth is constant across the
      // slice, so uScale simply absorbs it and the points come out at true size.
      const pxPerM = buffer.y / Math.max(1e-6, planCamera.top - planCamera.bottom);
      const depth = Math.max(0.001, planCamera.position.y - uniforms.uSliceY.value);
      uniforms.uScale.value = pxPerM * depth;
      return;
    }
    uniforms.uScale.value = (buffer.y / 2) / Math.tan(THREE.MathUtils.degToRad(FOV_DEG) / 2);
  }

  function resize() {
    const rect = canvas.getBoundingClientRect();
    const w = Math.max(1, Math.round(rect.width));
    const h = Math.max(1, Math.round(rect.height));
    renderer.setSize(w, h, false);
    camera.aspect = w / h;
    camera.updateProjectionMatrix();
    if (state.room) framePlan(state.room);
    updateSlice();
    updateScale();
    render();
  }

  function render() {
    // Only the orbiting camera has damping to advance; calling update() with the
    // plan up would also dispatch 'change' for a camera nothing is driving.
    if (state.view === VIEW_PLAN) {
      renderer.render(scene, planCamera);
      return;
    }
    controls.update();
    renderer.render(scene, camera);
  }

  // The selected mode's oscillation as it appears on screen: its own frequency
  // divided by the one slowdown every mode shares. A higher mode therefore beats
  // visibly faster, which is true of the room; what it no longer does is ring for
  // longer than its band-mates, which never was.
  function screenHz() {
    return state.mode ? state.mode.freqHz / SLOWDOWN : 0;
  }

  function envelopeAt(tSeconds) {
    if (!state.tauS || !state.mode) return 1;
    // Slow time: one second on screen is 1/SLOWDOWN of a second in the room, and
    // the decay is stretched by exactly that factor and nothing else. So the
    // RATIO between any two decays is physically exact — treated against
    // untreated, band against band — and every mode sharing an RT60 goes quiet at
    // the same second of the window.
    // What the window does not show is every ring down to −60 dB. It runs to
    // about 5% of full amplitude, −26 dB, which is where the lattice has already
    // vanished; carrying the reference room all the way to RT60 would take 34 s
    // of screen time for one mode. The true count of cycles to silence is in the
    // readout, and it is the room's count, not the clock's.
    const tauDisplay = state.tauS * SLOWDOWN;
    // THE PRESSURE ENVELOPE DECAYS IN 2τ, NOT τ. tauS is the ENERGY time
    // constant: E(t) = E₀·e^(−t/τ). Pressure is the square root of energy, so
    // its envelope is e^(−t/(2τ)) (ADR 0017). Using τ here would make every
    // room look exactly twice as dead as it is — for the untreated reference
    // room, 179 ms instead of the true 358 ms.
    return Math.exp(-tSeconds / (2 * tauDisplay));
  }

  // The window's last CLOSE_S, over which the envelope is carried the rest of
  // the way to zero. Smoothstep, so it leaves the decay without a corner and
  // reaches silence without one. This is the one place on this stage where the
  // envelope is not the physics — and it is the same instant the code has always
  // cut the field off dead, at t > STRIKE_S, only now it is a close and not a
  // chop. It is the same 0.45 s for every room, so it never flatters one: which
  // room went quiet first is settled seconds before this runs.
  function closeAt(t) {
    const into = t - (STRIKE_S - CLOSE_S);
    if (into <= 0) return 1;
    const k = Math.min(1, into / CLOSE_S);
    return 1 - k * k * (3 - 2 * k);
  }

  function frame() {
    state.frameHandle = 0;
    if (state.disposed) return;
    const now = performance.now();
    stepDissolve(now);

    if (state.view === VIEW_ROOM && state.playing && !state.reducedMotion && !state.settled) {
      const elapsed = (now - state.clockStart) / 1000;
      const budget = state.singleStrike ? (STRIKE_S + GAP_S) : REST_S;
      if (elapsed >= budget) {
        // The budget is spent. The field is already at zero — the close took it
        // there and the gap has been holding it — so the room does not resume at
        // full amplitude, it FADES UP into the frame reduced motion holds: t = 0,
        // peak compression, full amplitude. Rising out of silence reads as the
        // diagram arriving; rising straight out of the decay would read as the
        // room getting louder, which is why the gap sits between the two.
        // The loop stops only once it is fully up, so the arrival owes its own
        // frames instead of being a step between two states.
        const k = Math.min(1, (elapsed - budget) / RISE_S);
        uniforms.uPhase.value = 1;
        uniforms.uEnv.value = 1 - Math.pow(1 - k, 3);
        if (k >= 1) state.settled = true;
      } else {
        const t = elapsed % (STRIKE_S + GAP_S);
        if (t > STRIKE_S) {
          // The visible gap before the re-strike, so the loop restart does not
          // read as the animation glitching.
          uniforms.uPhase.value = 1;
          uniforms.uEnv.value = 0;
        } else {
          uniforms.uPhase.value = Math.cos(2 * Math.PI * screenHz() * t);
          uniforms.uEnv.value = envelopeAt(t) * closeAt(t);
        }
      }
    }

    render();
    // Asked every frame, so the loop ends on the frame that stopped owing one
    // instead of waiting for an external event to notice.
    if (!animating()) stop();
    else if (state.running) state.frameHandle = requestAnimationFrame(frame);
  }

  // What still owes frames. Two things do: a strike that has not yet come to
  // rest — including the rise into the rest frame, which is why `settled` is
  // only set once that finishes — and a cross-dissolve in flight. The dissolve
  // counts even when paused, under reduced motion, or with a still view up, or
  // selecting a mode while the room is quiet would leave the old amplitudes on
  // screen under the new mode's label. The still views owe nothing at all: they
  // hold one frame, which is the point of them.
  function animating() {
    return (state.view === VIEW_ROOM && state.playing && !state.reducedMotion && !state.settled)
      || state.ampsFrom !== null;
  }

  // The strike clock can be held. A pause holds it, and so does stepping away to
  // a still view: the budget is spent on ringing that was actually watched,
  // never on seconds the room was not being shown.
  function holdClock() {
    if (!state.pausedAt) state.pausedAt = performance.now();
  }
  function releaseClock() {
    if (!state.pausedAt) return;
    state.clockStart += performance.now() - state.pausedAt;
    state.pausedAt = 0;
  }

  // Damping needs a loop to converge: update() applies only dampingFactor of
  // the pending rotation and keeps the rest, so with the loop at rest the
  // camera would trail the pointer and freeze mid-glide on release. Orbiting
  // while stopped is driven one repaint per 'change' event, which is exactly
  // the undamped case the reduced-motion path has always used.
  function syncDamping() {
    controls.enableDamping = state.running && !state.reducedMotion;
  }

  function start() {
    if (state.disposed) return;
    state.running = true;
    syncDamping();
    if (!state.frameHandle) state.frameHandle = requestAnimationFrame(frame);
  }

  function stop() {
    state.running = false;
    syncDamping();
    if (state.frameHandle) cancelAnimationFrame(state.frameHandle);
    state.frameHandle = 0;
  }

  function refreshRunning() {
    // A stage with nothing left to animate needs no loop at all: it holds one
    // frame, and orbiting repaints through the controls' own change event.
    const wants = state.onScreen && !document.hidden && !state.disposed && animating();
    if (wants) start(); else stop();
  }

  // Orbiting while the loop is stopped still has to repaint. It must not go
  // through render(), because render() calls controls.update(), which dispatches
  // 'change' again — that is an infinite recursion, and it is silent until the
  // stack blows.
  let pendingRender = 0;
  function scheduleRender() {
    if (state.running || pendingRender) return;
    pendingRender = requestAnimationFrame(() => {
      pendingRender = 0;
      if (!state.disposed) renderer.render(scene, activeCamera());
    });
  }
  controls.addEventListener('change', scheduleRender);

  // A strike is the whole budget, from the beginning: #btn-strike buys another
  // REST_S of ringing rather than resuming whatever was left of the last lot.
  function strike({ single = false } = {}) {
    state.singleStrike = single;
    state.clockStart = performance.now();
    state.pausedAt = 0;
    state.settled = false;
    uniforms.uPhase.value = 1;
    uniforms.uEnv.value = 1;
    // A strike set going while a still view is up — a dimension nudged with the
    // Plan open, say — is held at its first instant rather than run down behind
    // the reader's back. It is waiting when they come back to the Room.
    if (state.view !== VIEW_ROOM) holdClock();
    refreshRunning();
    // A strike with no loop to run it — under reduced motion, or while paused —
    // still owes its own first frame.
    if (!state.running) render();
  }

  // What the buttons do, as against what a recomputation does. Striking is
  // something the Room view shows, so ASKING for one from a still view brings
  // that view back; a re-strike the page decided on by itself does not, because
  // moving a slider is not a request to stop reading the plan.
  function userStrike(options) {
    if (state.view !== VIEW_ROOM) setView(VIEW_ROOM);
    strike(options);
  }

  // ── Views ────────────────────────────────────────────────────────────────

  /**
   * What each view has on screen. One place, so five views cannot drift into
   * five sets of ad-hoc toggles.
   *
   *   nodal sheets   the selected mode's own zeros. Not in the Room view, where
   *                  the lattice already says where they are twice a cycle, and
   *                  not in the Sum view, where the field is 92 modes and the
   *                  selected one's zeros would be a lie drawn over it.
   *   partner        a bracketed neighbour's outline. It describes a DIFFERENT
   *                  mode, so it is out of both new views: absorption is the
   *                  selected mode's integrand and the sum is everybody's.
   *   lattice        the field in the air. The Absorption view is about the
   *                  boundary, and a lattice in front of it only occludes it.
   *   panels/openings drawn as material everywhere except the Absorption view,
   *                  which draws them as α instead and outlines them in plaster.
   */
  function applyViewChrome() {
    const v = state.view;
    // Nothing drives the plan camera, so the orbit controls stop listening
    // rather than accumulating rotation nobody will see applied.
    controls.enabled = v !== VIEW_PLAN;
    selfNodalGroup.visible = v === VIEW_FIELD || v === VIEW_PLAN || v === VIEW_ABSORPTION;
    nodalGroup.visible = v !== VIEW_ABSORPTION && v !== VIEW_SUM;
    absorptionGroup.visible = v === VIEW_ABSORPTION;
    absorberGroup.visible = v !== VIEW_ABSORPTION;
    apertureGroup.visible = v !== VIEW_ABSORPTION;
    if (points) points.visible = v !== VIEW_ABSORPTION;
    // Exposure, not scale: see buildSum. Every other view is at unity, so the
    // single-mode picture is untouched.
    uniforms.uGain.value = v === VIEW_SUM ? state.sumGain : 1;
  }

  function setView(index) {
    if (state.disposed) return;
    const next = ((index % VIEWS.length) + VIEWS.length) % VIEWS.length;
    if (next === state.view) return;
    const leavingRoom = state.view === VIEW_ROOM;
    state.view = next;

    if (next === VIEW_ROOM) {
      // Only if the stage was actually playing: a room paused before the view
      // changed must stay paused, and must not be handed the seconds back twice.
      if (state.playing) releaseClock();
    } else {
      if (leavingRoom) holdClock();
      // A still view is the standing pattern at rest — the same frame reduced
      // motion holds, and the same one the budget settles on.
      uniforms.uPhase.value = 1;
      uniforms.uEnv.value = 1;
    }
    applyViewChrome();
    syncAbsorption();
    syncSum();
    resize();
    refreshRunning();
    onViewChange(next, VIEWS[next]);
  }

  const resizeObserver = new ResizeObserver(resize);
  resizeObserver.observe(canvas);

  const intersectionObserver = new IntersectionObserver((entries) => {
    state.onScreen = entries.some((e) => e.isIntersecting);
    refreshRunning();
  }, { threshold: 0 });
  intersectionObserver.observe(canvas);

  const onVisibility = () => refreshRunning();
  document.addEventListener('visibilitychange', onVisibility);

  canvas.addEventListener('dblclick', () => {
    // The plan has one framing and no other, so there is nothing to reset.
    if (state.room && state.view !== VIEW_PLAN) frameRoom(state.room);
  });

  resize();

  // ── Public surface ───────────────────────────────────────────────────────

  return {
    /** Rebuild the shell, the openings, the panels and the lattice. */
    setScene({
      room, placements, mode, tauS, partner, absorbers, reframe,
      absorption, modes, damping,
    }) {
      const roomChanged =
        !state.room ||
        state.room.lx !== room.lx || state.room.ly !== room.ly || state.room.lz !== room.lz;

      if (roomChanged) {
        buildShell(room);
      }
      buildApertures(room, placements);
      buildAbsorbers(room, absorbers);
      buildNodalOutline(room, partner);
      buildSelfNodal(room, mode);

      const modeChanged =
        !state.mode || !mode ||
        state.mode.nx !== mode.nx || state.mode.ny !== mode.ny || state.mode.nz !== mode.nz;

      // Absorption reaches this stage as tauS and nothing else (ADR 0017), so a
      // new decay is only ever visible in a strike. The loop no longer runs on
      // forever to show it at the next cycle: it has to be struck again.
      const tauChanged = state.tauS !== tauS;

      state.room = { ...room };
      state.tauS = tauS;
      state.partner = partner;

      if (mode) {
        state.mode = mode;
        if (roomChanged || modeChanged) buildLattice(room, mode, roomChanged);
        if (roomChanged || modeChanged || tauChanged) strike();
      } else if (points) {
        scene.remove(points);
        points.geometry.dispose();
        points = null;
        state.shape = null;
        state.mode = null;
      }

      // The two extra views, both derived from what has just been set. The
      // absorption sheets are only KEYED here and built when the view is open;
      // the sum's tables are cheap and are rebuilt outright, because a new τ is
      // exactly what changes the scrub's own length.
      state.absorption = absorption || null;
      state.absorptionKey = absorptionKeyOf(state.room, state.mode, state.absorption);
      buildSum(state.room, modes, damping);
      // buildLattice may have replaced `points` with a fresh object, which comes
      // up visible; the chrome is reapplied so a rebuild cannot put the lattice
      // back in front of the absorption sheets.
      applyViewChrome();
      syncAbsorption();
      syncSum();

      if (roomChanged || reframe) {
        // The very first framing has no previous camera to move from.
        frameRoom(room, { animate: state.framedOnce });
        state.framedOnce = true;
      }
      resize();
      refreshRunning();
    },

    strike() { userStrike(); },
    resetView() { if (state.room && state.view !== VIEW_PLAN) frameRoom(state.room); },

    /** The view set, and which of them is up. */
    views: VIEWS,
    view() { return { index: state.view, ...VIEWS[state.view] }; },
    setView(index) { setView(index); },
    nextView() { setView(state.view + 1); },
    prevView() { setView(state.view - 1); },

    /**
     * Move the Sum view's time scrub, 0 to 1 of the decay window. One recompute
     * and ONE frame painted directly — the loop is not started and animating()
     * is not consulted, because nothing here owes a second frame.
     */
    setScrub(fraction) {
      state.scrub = Math.min(1, Math.max(0, Number.isFinite(fraction) ? fraction : 0));
      if (state.view !== VIEW_SUM) return;
      syncSum();
      render();
    },
    scrub() { return scrubInfo(); },

    /**
     * The Absorption view's own arithmetic, integrated over the six sheets and
     * held against the volume integral. Development-time only: see
     * absorptionIntegral for what the numbers mean and why they are not expected
     * to agree with the bandwidth the core returns for this page's requests.
     */
    absorptionCheck(speedOfSoundMps) {
      if (!state.room || !state.mode || !state.absorption) return null;
      return absorptionIntegral(state.room, state.mode, state.absorption, speedOfSoundMps);
    },

    setPlaying(playing) {
      state.playing = playing;
      if (!playing) {
        holdClock();
        refreshRunning();
        render();
        return;
      }
      // Pause holds the budget rather than spending it, so resuming carries the
      // clock forward by however long the stage stood still and picks the strike
      // up where it was left. A budget already spent has nothing to resume, so
      // Play on a room at rest strikes it instead.
      // Decided BEFORE the view is brought back, because bringing it back is
      // itself what releases the held clock.
      const resuming = !state.settled && !!state.pausedAt;
      // Play means "show me the ring", and only the Room view shows one.
      if (state.view !== VIEW_ROOM) setView(VIEW_ROOM);
      if (!resuming) {
        userStrike();
        return;
      }
      releaseClock();
      refreshRunning();
    },
    isPlaying() { return state.playing; },

    setReducedMotion(reduced) {
      state.reducedMotion = reduced;
      if (reduced) {
        // One static frame at t = 0: peak compression, full amplitude.
        uniforms.uPhase.value = 1;
        uniforms.uEnv.value = 1;
        state.playing = false;
        refreshRunning();
      } else {
        // Motion is welcome again, so the room is struck rather than woken on a
        // clock that ran out while the preference was on, which would settle it
        // on the frame it is already holding and look like nothing happened.
        state.playing = true;
        strike();
      }
      render();
    },

    /**
     * Run a single strike even under reduced motion — user-initiated motion.
     * One strike, which is what the button says: the budget holds two, so this
     * one runs on its own shorter budget and settles itself. By the time the
     * timeout fires, the loop has already closed, held silence and raised the
     * rest frame, so restoring the preference restores a flag and never snaps
     * the picture.
     */
    playOnce() {
      const wasReduced = state.reducedMotion;
      state.reducedMotion = false;
      state.playing = true;
      userStrike({ single: true });
      window.setTimeout(() => {
        state.reducedMotion = wasReduced;
        if (wasReduced) {
          state.playing = false;
          uniforms.uPhase.value = 1;
          uniforms.uEnv.value = 1;
          refreshRunning();
          render();
        }
      }, (STRIKE_S + GAP_S + RISE_S) * 1000 + 150);
    },

    dispose() {
      state.disposed = true;
      stop();
      if (pendingRender) cancelAnimationFrame(pendingRender);
      resizeObserver.disconnect();
      intersectionObserver.disconnect();
      document.removeEventListener('visibilitychange', onVisibility);
      controls.dispose();
      renderer.dispose();
    },
  };
}
