// The editable model of the room, and the request it turns into.
//
// Geometry only. Every acoustic quantity is read back off the API response.

/** Walls A and C span Lx; walls B and D span Ly. This is geom's convention. */
export const WALLS = ['WALL_A', 'WALL_B', 'WALL_C', 'WALL_D'];

/** Canonical surface order, matching geom.AllSurfaceIDs(). */
export const SURFACE_ORDER = [
  'FLOOR', 'CEILING', 'WALL_A', 'WALL_B', 'WALL_C', 'WALL_D', 'DOOR', 'WINDOW',
];

/** The surfaces a phonoabsorbent can be attached to: the room's own shell. */
export const HOSTABLE_SURFACES = ['FLOOR', 'CEILING', 'WALL_A', 'WALL_B', 'WALL_C', 'WALL_D'];

/**
 * The finish a surface keeps when it is left unassigned (PRD §B2 default
 * table). Shown in the "Keep the default (…)" option and in the remainder line.
 */
/**
 * The catalog id for free space: α = 1.0 in every band, by definition rather
 * than by measurement (Kuttruff §2.4, ADR 0020). An opening standing open is
 * given this material over the area that is open; it is never offered as a
 * type, because "open" is a state of a door, not a thing a door is made of.
 */
export const APERTURE_OPEN = 'aperture_open';

export const DEFAULT_MATERIAL = {
  FLOOR: 'concrete_painted',
  CEILING: 'concrete_painted',
  WALL_A: 'concrete_painted',
  WALL_B: 'concrete_painted',
  WALL_C: 'concrete_painted',
  WALL_D: 'concrete_painted',
  DOOR: 'door_wood',
  WINDOW: 'glass_single',
};

let nextObjectId = 1;

export function newObjectId() {
  return nextObjectId++;
}

/** The reference room of PRD §B2, which every golden figure is stated against. */
export function initialState() {
  return {
    room: { lx: 3.0, ly: 2.7, lz: 2.63 },
    fMaxHz: 300,
    // Every thing the room carries, doors, windows and phonoabsorbents alike,
    // in the one shape described above objectsOn().
    objects: [
      {
        id: newObjectId(), category: 'door', type: '', hostSurface: 'DOOR',
        widthM: 0.62, heightM: 2.0, onWall: 'WALL_A', offsetM: 1.19, sillM: 0,
        openFraction: 0,
      },
      {
        id: newObjectId(), category: 'window', type: '', hostSurface: 'WINDOW',
        widthM: 1.82, heightM: 1.2, onWall: 'WALL_B', offsetM: 0.44, sillM: 0.715,
        openFraction: 0,
      },
    ],
    // surface id -> { materialId: '' | id, coverage: 0..1 } — the surface's own
    // finish, distinct from the objects attached to it.
    assignments: {},
    selectedIndex: 0,
  };
}

/**
 * One shape for all three categories, and now one way of being SIZED:
 *
 *   { id, category, type, hostSurface, widthM, heightM, offsetM, sillM, … }
 *
 *   category    'door' | 'window' | 'phonoabsorbent'
 *   type        a materialId whose catalog category matches, or '' for "leave
 *               it to the surface default"
 *   hostSurface the SurfaceID the object's absorption lands on: DOOR and WINDOW
 *               for the two aggregate opening surfaces, any of FLOOR, CEILING
 *               or WALL_A..D for a phonoabsorbent
 *   widthM      the extent along the host surface's u axis, in METRES
 *   heightM     the extent along its v axis, in METRES
 *   offsetM     where the near edge sits along u
 *   sillM       where the near edge sits along v
 *
 * A phonoabsorbent used to be the odd one out, sized by a `coverage` FRACTION
 * of its host while the other two were sized in metres. It no longer is: every
 * object is w × h metres, every area is w · h, and `coverage` survives only as
 * a DERIVED read-out — coverageFraction() below — never as stored state. One
 * schema, one unit, one area rule.
 *
 * The (u, v) frame is the same one the renderer draws a surface in, SURFACE_SHEET
 * in stage.js, and the same one an opening's position has always used, so a
 * panel and a door on one wall are positioned by the identical two numbers:
 *
 *   WALL_A, WALL_C   u = x, spanning Lx     v = z, spanning Lz
 *   WALL_B, WALL_D   u = y, spanning Ly     v = z, spanning Lz
 *   FLOOR, CEILING   u = x, spanning Lx     v = y, spanning Ly
 *
 * On a wall that reads as geom's origin-edge rule — offsetM runs from x = 0 on
 * walls A and C and from y = 0 on walls B and D, sillM runs up from the floor.
 * On a floor or a ceiling there is no floor to measure from and no "sill": both
 * numbers are plain offsets, offsetM along Lx from the wall-B edge (x = 0) and
 * sillM along Ly from the wall-A edge (y = 0). The rail labels them that way
 * rather than borrowing the wall words, because "sill height" on a floor is
 * nonsense; the field keeps the shared name so one clamp serves both.
 *
 * Doors and windows additionally carry `onWall` — a phonoabsorbent's hostSurface
 * IS its wall — and `openFraction`, how much of the opening is standing open,
 * 0 (shut) to 1 (no leaf at all).
 *
 * A phonoabsorbent may also carry `unplaced`, set by placeAbsorbers() when the
 * surface has no free rectangle left to hold it. An unplaced panel claims no
 * area and is not drawn; see placeAbsorbers().
 */
export function objectsOn(state, surface) {
  return state.objects.filter((o) => o.hostSurface === surface);
}

/** Doors and windows, in creation order — what geom is told about. */
export function apertures(state) {
  return state.objects.filter((o) => o.category === 'door' || o.category === 'window');
}

/** The wire `kind` for an opening. */
export function apertureKind(o) {
  return o.category === 'door' ? 'DOOR' : 'WINDOW';
}

/** What a material's `appliesTo` is compared against. Openings have no kind. */
export function surfaceKind(surface) {
  if (surface === 'FLOOR') return 'floor';
  if (surface === 'CEILING') return 'ceiling';
  if (surface === 'WALL_A' || surface === 'WALL_B' || surface === 'WALL_C' || surface === 'WALL_D') return 'wall';
  return null;
}

export function clamp01(v) {
  return Math.min(1, Math.max(0, Number.isFinite(v) ? v : 0));
}

/** The horizontal span of a wall: A and C span Lx, B and D span Ly. */
export function wallWidth(room, wall) {
  return wall === 'WALL_A' || wall === 'WALL_C' ? room.lx : room.ly;
}

/** Below this a panel is not a panel. The same floor the aperture inputs use. */
export const MIN_PANEL_M = 0.05;

/** Geometry is compared at this tolerance, as it is in geom. */
const EPS = 1e-9;

/**
 * A hostable surface's two spans in the (u, v) frame described above objectsOn.
 * This is the model-side twin of SURFACE_SHEET in stage.js, which names the same
 * frame in world axes for the renderer; the two must agree, and wallWidth above
 * is the same convention stated for u alone.
 */
export function surfaceSpans(room, surface) {
  if (surface === 'FLOOR' || surface === 'CEILING') return { spanU: room.lx, spanV: room.ly };
  if (surface === 'WALL_A' || surface === 'WALL_C') return { spanU: room.lx, spanV: room.lz };
  if (surface === 'WALL_B' || surface === 'WALL_D') return { spanU: room.ly, spanV: room.lz };
  return { spanU: 0, spanV: 0 };
}

/** The rectangle an object occupies on its surface, in that surface's frame. */
export function objectRect(o) {
  return {
    u0: o.offsetM, u1: o.offsetM + o.widthM,
    v0: o.sillM, v1: o.sillM + o.heightM,
  };
}

/**
 * Do two rectangles on one surface overlap? Strict on both axes, so touching
 * along an edge is not an overlap — a panel butted up against a door casing, or
 * two panels sharing a joint, are real things to draw. Identical to geom's own
 * test.
 */
export function rectsOverlap(a, b) {
  return a.u0 < b.u1 - EPS && b.u0 < a.u1 - EPS
    && a.v0 < b.v1 - EPS && b.v0 < a.v1 - EPS;
}

/**
 * Everything already occupying part of `surface`: the openings cut into it, and
 * every OTHER phonoabsorbent on it.
 *
 * ── The overlap decision, and why ────────────────────────────────────────────
 *
 * A panel may not overlap an opening, and may not overlap another panel. Both
 * are refused by clamping the movement, never by letting it through.
 *
 * The alternative was to allow it, clip the drawing around the opening and tell
 * the user the drawn area is now less than the claimed area. That was rejected.
 * A wall's usable area already has its doors and windows subtracted, so a panel
 * lying across a door claims wall that is not there at that spot: the ACCOUNTING
 * would survive — assignmentsPayload still bounds every patch by the surface's
 * net area — but the PICTURE would be claiming material where there is only a
 * hole, and the one promise this drawing makes is that a panel's drawn area is
 * the area it charges for. A disclosure that the two have come apart is a worse
 * answer than not letting them come apart.
 *
 * The old renderer flowed panels AROUND openings with a raster allocator, which
 * was honest precisely because placement was automatic: nothing the user chose
 * was being moved. With free placement that trick becomes dishonest — it would
 * silently relocate material somebody deliberately put somewhere — so the
 * allocator is gone and the constraint is enforced here instead.
 *
 * Panel-on-panel gets the same rule for a second reason: non-overlapping
 * rectangles inside the surface can never sum past it, so the over-subscription
 * guard that `coverage` used to need is now a consequence of the geometry rather
 * than a separate piece of arithmetic that could disagree with the drawing.
 *
 * It is also the rule the core already applies to openings — ApertureOverlapError
 * says two openings may not overlap — so the page now has one story about what
 * may sit on top of what, rather than one story per category.
 */
export function surfaceObstacles(state, surface, exceptId = null) {
  const out = [];
  for (const a of apertures(state)) {
    if (a.onWall !== surface) continue;
    if (a.widthM > 0 && a.heightM > 0) out.push(objectRect(a));
  }
  for (const o of objectsOn(state, surface)) {
    if (o.category !== 'phonoabsorbent' || o.id === exceptId) continue;
    if (o.widthM > 0 && o.heightM > 0 && !o.unplaced) out.push(objectRect(o));
  }
  return out;
}

/** One rectangle seen along one axis: p is the axis in question, q the other. */
function project(rect, axis) {
  return axis === 'u'
    ? { p0: rect.u0, p1: rect.u1, q0: rect.v0, q1: rect.v1 }
    : { p0: rect.v0, p1: rect.v1, q0: rect.u0, q1: rect.u1 };
}

/**
 * The largest obstacle-free interval on one axis that contains the panel where
 * it currently stands, and the surface's span on that axis.
 *
 * Every obstacle that overlaps the panel on the OTHER axis is necessarily wholly
 * before it or wholly after it on this one — otherwise the two would already be
 * overlapping, which the invariant forbids — so the interval is just the nearest
 * such edge on each side, bounded by the surface itself. Obstacles that clear the
 * panel on the other axis constrain nothing and are skipped.
 *
 * This one function is what both moving and resizing are clamped against, which
 * is why a resize can never leave a panel in an invalid position: the free
 * interval it may grow into is the same interval it may slide along.
 */
function axisRange(state, o, axis) {
  const spans = surfaceSpans(state.room, o.hostSurface);
  const span = axis === 'u' ? spans.spanU : spans.spanV;
  const self = project(objectRect(o), axis);
  let lo = 0;
  let hi = span;
  // An unplaced panel is by definition sitting on top of something, so the
  // "wholly before or wholly after" premise does not hold for it: it is clamped
  // to the bare surface until placeAbsorbers finds it a home.
  if (o.unplaced) return { lo, hi, span };
  for (const ob of surfaceObstacles(state, o.hostSurface, o.id)) {
    const r = project(ob, axis);
    if (r.q1 <= self.q0 + EPS || r.q0 >= self.q1 - EPS) continue;
    if (r.p1 <= self.p0 + EPS) lo = Math.max(lo, r.p1);
    else if (r.p0 >= self.p1 - EPS) hi = Math.min(hi, r.p0);
  }
  return { lo, hi, span };
}

/**
 * Move a panel along one axis. The requested position is clamped into the free
 * interval the panel is standing in, WITH ITS OWN SIZE ACCOUNTED FOR: the far
 * edge stops at the obstacle or at the surface edge, so the panel slides up
 * against a door and stops rather than passing through it or hanging off the
 * wall. `axis` is 'u' (offsetM) or 'v' (sillM).
 */
export function moveAbsorber(state, o, axis, value) {
  const { lo, hi } = axisRange(state, o, axis);
  const size = axis === 'u' ? o.widthM : o.heightM;
  const next = Math.min(Math.max(Number.isFinite(value) ? value : 0, lo), Math.max(lo, hi - size));
  if (axis === 'u') o.offsetM = next; else o.sillM = next;
  return next;
}

/**
 * Resize a panel along one axis, and RE-CLAMP its position in the same breath.
 *
 * This is the other half of "respecting the width": a panel grown while it sits
 * near the far edge would otherwise end up with offsetM + widthM past the span,
 * which is an invalid state that no later move would necessarily repair. So the
 * new size is capped at the free interval's length, and the near edge is then
 * pulled back — never past the obstacle behind it — until the panel fits inside
 * that interval. Growth is bounded by free space, and the position follows.
 */
export function resizeAbsorber(state, o, axis, value) {
  const { lo, hi, span } = axisRange(state, o, axis);
  const free = Math.max(0, hi - lo);
  const size = Math.min(Math.max(Number.isFinite(value) ? value : 0, MIN_PANEL_M), span, free);
  const start = axis === 'u' ? o.offsetM : o.sillM;
  const next = Math.min(Math.max(start, lo), Math.max(lo, hi - size));
  if (axis === 'u') { o.widthM = size; o.offsetM = next; }
  else { o.heightM = size; o.sillM = next; }
  return { size, start: next };
}

/**
 * The first free slot of the given size, preferring the one nearest `near` so a
 * repair moves a panel as little as it can. Ties, and the case where there is no
 * `near` to be near, fall back to the anchor edge: the top of a wall, or the
 * wall-B/wall-A corner of a floor or ceiling. That was the raster allocator's
 * rule and it is kept, because the top of a wall is where panelling goes and it
 * keeps a new panel clear of a door.
 *
 * A centimetre grid, plus the exact far edge, which no grid step is guaranteed
 * to land on.
 */
function findSlot(obstacles, spanU, spanV, widthM, heightM, near, surface) {
  if (widthM > spanU + EPS || heightM > spanV + EPS) return null;
  const fromTop = surface !== 'FLOOR' && surface !== 'CEILING';

  const axisCandidates = (span, size) => {
    const max = Math.max(0, span - size);
    const out = [];
    for (let t = 0; t < max - EPS; t += 0.01) out.push(Math.round(t * 100) / 100);
    out.push(max);
    return out;
  };
  const us = axisCandidates(spanU, widthM);
  const vs = axisCandidates(spanV, heightM);

  let best = null;
  let bestCost = Infinity;
  for (const v of vs) {
    for (const u of us) {
      const rect = { u0: u, u1: u + widthM, v0: v, v1: v + heightM };
      if (obstacles.some((ob) => rectsOverlap(rect, ob))) continue;
      // Distance from where the panel already is, so nothing jumps across a wall
      // it did not have to. With no incumbent, the anchor edge decides: highest
      // v on a wall, lowest on a floor, then lowest u.
      const cost = near
        ? Math.hypot(u - near.offsetM, v - near.sillM)
        : (fromTop ? (spanV - heightM - v) : v) * 1000 + u;
      if (cost < bestCost) { bestCost = cost; best = { offsetM: u, sillM: v }; }
    }
  }
  return best;
}

/**
 * Bring every panel on one surface back inside the rules, in creation order.
 * Sizes are capped at the surface, positions clamped into it, and anything left
 * overlapping an opening or an earlier panel is moved to the nearest free slot;
 * failing that it is shrunk until one exists.
 *
 * This runs on every render because the panels are not the only thing that moves:
 * shrinking the room, dragging a door across a wall, or moving a panel to a new
 * host can all invalidate a placement that was legal when it was made. Panels
 * already legal cost one rectangle test each and are left exactly where they are.
 *
 * A panel that fits nowhere at all — a surface tiled edge to edge — is marked
 * `unplaced` rather than being allowed to overlap: it claims no area, draws
 * nothing, and the rail says so. The flag clears itself as soon as room appears.
 */
export function placeAbsorbers(state, surface) {
  const { spanU, spanV } = surfaceSpans(state.room, surface);
  if (!(spanU > 0 && spanV > 0)) return;

  // Seniority is what makes this deterministic and what makes it FAIR. The
  // obstacle list grows as the pass walks the surface, so a panel yields to the
  // openings and to the panels added before it and never to one added after: the
  // panel that has been there longest is the one that stays put. Testing against
  // every other panel at once instead would let the FIRST panel be shoved aside
  // by the newest arrival, which is the opposite of what anyone would expect.
  const fixed = [];
  for (const a of apertures(state)) {
    if (a.onWall === surface && a.widthM > 0 && a.heightM > 0) fixed.push(objectRect(a));
  }

  for (const o of objectsOn(state, surface)) {
    if (o.category !== 'phonoabsorbent') continue;

    // A panel larger than its surface is clamped to it, never allowed through.
    o.widthM = Math.min(Math.max(o.widthM ?? 0, MIN_PANEL_M), spanU);
    o.heightM = Math.min(Math.max(o.heightM ?? 0, MIN_PANEL_M), spanV);
    o.offsetM = Math.min(Math.max(o.offsetM ?? 0, 0), Math.max(0, spanU - o.widthM));
    o.sillM = Math.min(Math.max(o.sillM ?? 0, 0), Math.max(0, spanV - o.heightM));

    const wasUnplaced = !!o.unplaced;
    o.unplaced = false;
    if (!fixed.some((ob) => rectsOverlap(objectRect(o), ob))) {
      fixed.push(objectRect(o));
      continue;
    }

    // Same size, nearest free slot. An unplaced panel has no meaningful "where
    // it is", so it is placed at the anchor rather than near its stale position.
    const near = wasUnplaced ? null : { offsetM: o.offsetM, sillM: o.sillM };
    let slot = findSlot(fixed, spanU, spanV, o.widthM, o.heightM, near, surface);
    let widthM = o.widthM;
    let heightM = o.heightM;
    // Still nothing: shrink in step, keeping the aspect, until it fits.
    for (let i = 0; !slot && i < 12; i++) {
      const nextW = Math.max(MIN_PANEL_M, Math.round(widthM * 0.85 * 100) / 100);
      const nextH = Math.max(MIN_PANEL_M, Math.round(heightM * 0.85 * 100) / 100);
      if (nextW === widthM && nextH === heightM) break;   // already at the floor
      widthM = nextW;
      heightM = nextH;
      slot = findSlot(fixed, spanU, spanV, widthM, heightM, near, surface);
    }
    if (!slot) { o.unplaced = true; continue; }
    o.widthM = widthM;
    o.heightM = heightM;
    o.offsetM = slot.offsetM;
    o.sillM = slot.sillM;
    fixed.push(objectRect(o));
  }
}

/** The formula chip's text: where a surface's area came from. */
export function areaFormula(surface, cutM2) {
  const base =
    surface === 'FLOOR' || surface === 'CEILING' ? 'Lx·Ly'
      : surface === 'WALL_A' || surface === 'WALL_C' ? 'Lx·Lz'
        : surface === 'WALL_B' || surface === 'WALL_D' ? 'Ly·Lz'
          : 'w·h';
  return cutM2 > 0 ? `${base} − ${cutM2.toFixed(2)}` : base;
}

/**
 * Derived surface areas, following geom rather than intuition: floor and
 * ceiling Lx·Ly, walls A/C Lx·Lz, walls B/D Ly·Lz, each wall less exactly the
 * openings placed on it. An aperture relocates area out of its wall; it never
 * adds any. Nor does a phonoabsorbent: a panel covers wall that is already
 * there, so it is an assignment patch on its host and never a surface of its
 * own.
 *
 * The response's own `surfaces` array is authoritative once it arrives — this
 * exists so the rail can render its readouts before the first answer, and so
 * the coverage read-out always has a denominator.
 */
export function derivedSurfaces(state) {
  const { room } = state;
  const cut = { WALL_A: 0, WALL_B: 0, WALL_C: 0, WALL_D: 0 };
  let doorArea = 0;
  let windowArea = 0;

  for (const a of apertures(state)) {
    const area = a.widthM * a.heightM;
    if (cut[a.onWall] !== undefined) cut[a.onWall] += area;
    if (a.category === 'door') doorArea += area;
    else windowArea += area;
  }

  const out = {
    FLOOR: { areaM2: room.lx * room.ly, cutM2: 0, exists: true },
    CEILING: { areaM2: room.lx * room.ly, cutM2: 0, exists: true },
    WALL_A: { areaM2: room.lx * room.lz - cut.WALL_A, cutM2: cut.WALL_A, exists: true },
    WALL_B: { areaM2: room.ly * room.lz - cut.WALL_B, cutM2: cut.WALL_B, exists: true },
    WALL_C: { areaM2: room.lx * room.lz - cut.WALL_C, cutM2: cut.WALL_C, exists: true },
    WALL_D: { areaM2: room.ly * room.lz - cut.WALL_D, cutM2: cut.WALL_D, exists: true },
    DOOR: { areaM2: doorArea, cutM2: 0, exists: doorArea > 0 },
    WINDOW: { areaM2: windowArea, cutM2: 0, exists: windowArea > 0 },
  };
  return out;
}

/**
 * The area one object claims on its host surface: width × height, for all three
 * categories alike. `areaM2` is the host's area and is no longer read — it stays
 * in the signature because every caller has it to hand and because a future
 * category sized as a fraction would need it back.
 *
 * A panel that could not be placed claims nothing, which is the whole point of
 * the flag: it is not drawn either, so drawn area and claimed area agree at zero.
 */
export function objectAreaM2(o, areaM2) {   // eslint-disable-line no-unused-vars
  if (o.category === 'phonoabsorbent' && o.unplaced) return 0;
  return o.widthM * o.heightM;
}

/**
 * How much of its host surface an object covers, as a fraction. DERIVED, always:
 * this is a read-out for the rail, and nothing writes it back. It is what the
 * old stored `coverage` field became.
 */
export function coverageFraction(o, areaM2) {
  if (!(areaM2 > 0)) return 0;
  return Math.min(1, objectAreaM2(o, areaM2) / areaM2);
}

/**
 * How much of an opening is standing open, as a fraction. A phonoabsorbent has
 * no leaf to open, so it is always 0.
 *
 * The hole in the wall does not change when a door swings: `objectAreaM2` is
 * still w·h either way, and the geometry sent to the core is untouched. What
 * changes is only which material that area is made of.
 */
export function openFraction(o) {
  if (o.category === 'phonoabsorbent') return 0;
  return clamp01(o.openFraction ?? 0);
}

/** The open area of one opening, in m² — the quantity that drives the physics. */
export function openAreaM2(o) {
  if (o.category === 'phonoabsorbent') return 0;
  return openFraction(o) * o.widthM * o.heightM;
}

/**
 * The fraction of a surface its attached objects claim, whether or not they
 * have a type yet. An untyped object still occupies its area — the server just
 * hands that area to the surface default instead.
 *
 * `exceptId` leaves one object out, which is what a slider needs: how much of
 * its surface is free for it, everything else already on there taken off.
 */
export function objectFraction(state, areas, surface, exceptId = null) {
  const info = areas[surface];
  const areaM2 = info && info.exists ? info.areaM2 : 0;
  if (areaM2 <= 0) return 0;
  let f = 0;
  for (const o of objectsOn(state, surface)) {
    if (o.id === exceptId) continue;
    f += objectAreaM2(o, areaM2) / areaM2;
  }
  return f;
}

/**
 * The client-side over-subscription guard, applied before anything is sent.
 *
 * Objects have priority over the surface's own finish, because that is what
 * they physically are: a panel mounted on a painted wall covers the paint, it
 * does not add area to the room. So the finish is capped by whatever the objects
 * left, and two panels can never between them claim more than the wall.
 *
 * The panels' half of that used to be arithmetic — each one capped by the
 * fraction the ones before it had left. It is now GEOMETRY: placeAbsorbers keeps
 * every panel inside its surface and off every opening and every other panel, and
 * rectangles that do not overlap inside a surface cannot sum past it. The guard
 * and the picture can no longer disagree, because they are the same constraint.
 */
export function clampSurfaces(state, areas) {
  for (const surface of HOSTABLE_SURFACES) {
    placeAbsorbers(state, surface);
    const used = objectFraction(state, areas, surface);
    const base = state.assignments[surface];
    if (base) base.coverage = Math.min(clamp01(base.coverage ?? 1), Math.max(0, 1 - used));
  }
}

/**
 * Every patch a surface carries, in the order the payload writes them: its
 * objects first, then its own finish with what is left. This is the N-patches
 * shape that replaced one assignment per surface — the core has always summed
 * a slice of coverages per surface, so stacking needs nothing from the server.
 *
 * A patch with an empty materialId is a real claim on the area that simply has
 * no material yet; the core's remainder gives it the surface default.
 *
 * An opening that is standing open contributes *two* patches rather than one:
 * the open part is free space, α = 1 in every band (ADR 0020), and the rest is
 * still whatever the leaf is made of. Shut and fully open are the degenerate
 * cases of that split — one of the two areas is zero and is dropped below — so
 * there is one rule rather than three.
 */
export function surfacePatches(state, areas, surface) {
  const info = areas[surface];
  const areaM2 = info && info.exists ? info.areaM2 : 0;
  const out = [];
  if (areaM2 <= 0) return out;

  for (const o of objectsOn(state, surface)) {
    const own = objectAreaM2(o, areaM2);
    const open = openAreaM2(o);
    // The leaf first, then the hole beside it: the two sum to `own` by
    // construction, so the surface's total claim is unchanged by opening
    // anything and no clamp above this has to learn about open apertures.
    if (own - open > 0) {
      out.push({ key: `obj-${o.id}`, object: o, materialId: o.type || '', areaM2: own - open });
    }
    if (open > 0) {
      out.push({ key: `obj-${o.id}-open`, object: o, materialId: APERTURE_OPEN, areaM2: open });
    }
  }
  // DOOR and WINDOW have no finish of their own: their whole area is openings,
  // and each opening now carries its own type.
  const base = state.assignments[surface];
  if (base && surfaceKind(surface)) {
    out.push({ key: 'base', object: null, materialId: base.materialId || '', areaM2: clamp01(base.coverage ?? 1) * areaM2 });
  }
  return out;
}

/** The fraction of a surface that has a material on it. */
export function treatedFraction(state, areas, surface) {
  const info = areas[surface];
  const areaM2 = info && info.exists ? info.areaM2 : 0;
  if (areaM2 <= 0) return 0;
  let f = 0;
  for (const p of surfacePatches(state, areas, surface)) {
    if (p.materialId) f += p.areaM2 / areaM2;
  }
  return Math.min(1, f);
}

/**
 * Coverage -> areaM2, per ADR 0009 and the design plan §7.5, extended to the N
 * patches a surface can now carry.
 *
 *   one patch, whole surface   send {surface, materialId} with no areaM2 —
 *                              blank means all of it, and sending the number
 *                              instead invites float noise. This shortcut is
 *                              only ever taken alone: with a second patch on
 *                              the same surface, "all of it" plus anything is
 *                              a guaranteed SURFACE_OVERFLOW.
 *   otherwise                  round to 4 dp as before, then clamp each patch
 *                              against what is still free. N patches rounded
 *                              independently can sum past the surface by up to
 *                              5e-5 each, which the core's 1e-9 tolerance will
 *                              not absorb.
 *
 * Openings tile their aggregate surface exactly — the DOOR surface *is* the sum
 * of the doors — so when the patches were meant to fill the surface the last
 * one is given the exact remainder rather than its own rounded area. Without
 * that, three awkward doors leave a 0.0001 m² sliver that the core dutifully
 * hands to door_wood.
 *
 * An opening with no type contributes no patch, and mixing typed and untyped
 * openings on one surface is deliberately allowed: the patches then sum to less
 * than the surface, the core's remainder is exactly the untyped openings' area,
 * and it gives that area the surface default — which is precisely what an
 * untyped opening should get. Omitting every patch on the surface as soon as
 * one opening is untyped would throw away the types the user did choose.
 *
 * An ajar opening is two patches, so it doubles the number of independent
 * roundings on its surface. That is exactly the drift the exact-remainder rule
 * above exists for, and it needs nothing new: the split is computed as
 * `own − open` and `open`, which sum to the opening's area with no rounding at
 * all, and the last patch of a filled surface still takes whatever is left
 * rather than its own rounded share.
 *
 * Phonoabsorbents sized in metres need nothing new either, and are in fact
 * kinder to this code than the coverage fractions they replace. A panel's area
 * is w · h off two centimetre-rounded inputs, so it is exact to 4 dp before this
 * function rounds anything, where a fraction of an irrational-looking wall area
 * never was. What still matters is that several panels plus a finish on one wall
 * are several independent roundings, so the clamp against `info.areaM2 - used`
 * stays load-bearing: placeAbsorbers guarantees the true areas fit, and this
 * guarantees the ROUNDED ones do too.
 */
export function assignmentsPayload(state, areas) {
  const out = [];
  for (const surface of SURFACE_ORDER) {
    const info = areas[surface];
    if (!info || !info.exists || info.areaM2 <= 0) continue;

    const patches = surfacePatches(state, areas, surface)
      .filter((p) => p.materialId && p.areaM2 > 0);
    if (!patches.length) continue;

    if (patches.length === 1 && patches[0].areaM2 >= info.areaM2 - 1e-9) {
      out.push({ surface, materialId: patches[0].materialId });
      continue;
    }

    const claimed = patches.reduce((sum, p) => sum + p.areaM2, 0);
    const fills = claimed >= info.areaM2 - 1e-9;
    let used = 0;
    patches.forEach((p, i) => {
      const last = i === patches.length - 1;
      const areaM2 = last && fills
        ? info.areaM2 - used
        : Math.min(Math.round(p.areaM2 * 1e4) / 1e4, info.areaM2 - used);
      if (areaM2 <= 1e-9) return;
      used += areaM2;
      out.push({ surface, materialId: p.materialId, areaM2 });
    });
  }
  return out;
}

/**
 * The /api/analyze body. Aperture positions are always explicit: two apertures
 * on one wall with no positions given both centre and therefore collide, and
 * the core is right to refuse that (ADR 0017).
 *
 * `untreated` is the baseline this page compares against: the same shell, the
 * same openings in the same positions, the same modal ceiling, every surface on
 * its server-side default finish and every phonoabsorbent removed. That is one
 * field's difference from the live payload — `assignments: []` — and nothing
 * else.
 */
export function analyzePayload(state, areas, { untreated = false } = {}) {
  return {
    room: { lx: state.room.lx, ly: state.room.ly, lz: state.room.lz },
    apertures: apertures(state).map((a) => ({
      kind: apertureKind(a),
      widthM: a.widthM,
      heightM: a.heightM,
      onWall: a.onWall,
      offsetM: a.offsetM,
      sillM: a.sillM,
    })),
    assignments: untreated ? [] : assignmentsPayload(state, areas),
    fMaxHz: state.fMaxHz,
  };
}

/** Clamp an aperture's position into the range its wall and the room allow. */
export function clampAperture(room, aperture) {
  const w = wallWidth(room, aperture.onWall);
  const maxOffset = Math.max(0, w - aperture.widthM);
  const maxSill = Math.max(0, room.lz - aperture.heightM);
  aperture.offsetM = Math.min(Math.max(0, aperture.offsetM), maxOffset);
  aperture.sillM = Math.min(Math.max(0, aperture.sillM), maxSill);
  return { maxOffset, maxSill };
}

/** The size a new opening is born at, before any wall has been chosen. */
function apertureShape(room, category) {
  const isDoor = category === 'door';
  const widthM = isDoor ? Math.min(0.82, room.lx * 0.9, room.ly * 0.9) : Math.min(1.2, room.lx * 0.9, room.ly * 0.9);
  const heightM = isDoor ? Math.min(2.03, room.lz) : Math.min(1.2, room.lz);
  const sillM = isDoor ? 0 : Math.max(0, (room.lz - heightM) / 2);
  return { widthM, heightM, sillM };
}

/**
 * Where a new opening of this category would land on this wall, or null when
 * that wall has no clear span for it. Answers the question the surface picker
 * asks of every wall BEFORE anything is added, so a wall that cannot take the
 * opening is offered as refused rather than as a click that silently fails.
 * It mints no id and mutates nothing.
 */
export function apertureSlot(state, category, wall) {
  const { room } = state;
  const { widthM, heightM, sillM } = apertureShape(room, category);
  const span = wallWidth(room, wall);
  if (span < widthM) return null;
  const offsetM = freeOffset(state, wall, widthM, heightM, sillM, span);
  if (offsetM === null) return null;
  return { widthM, heightM, sillM, offsetM };
}

/**
 * A new door is 0.82 × 2.03 m, a new window 1.20 × 1.20 m centred at sill
 * (Lz − h)/2. Both are placed where they do not intersect an opening already on
 * that wall, because the core refuses overlaps.
 *
 * `wall` names the wall the object is being added to — the surface the user
 * picked. It stays optional: called without one this keeps the old behaviour of
 * taking the first wall with room, which is what the initial state and any
 * caller that has not asked the user still want. Returns null when the NAMED
 * wall has no room, because a deliberate choice deserves a refusal rather than
 * a silent relocation to another wall.
 */
export function makeAperture(state, category, wall = null) {
  const { room } = state;
  const isDoor = category === 'door';
  const { widthM, heightM, sillM } = apertureShape(room, category);
  const shape = {
    id: newObjectId(), category, type: '',
    hostSurface: isDoor ? 'DOOR' : 'WINDOW',
    widthM, heightM, sillM, openFraction: 0,
  };

  if (wall) {
    const slot = apertureSlot(state, category, wall);
    return slot ? { ...shape, onWall: wall, offsetM: slot.offsetM } : null;
  }

  for (const w of WALLS) {
    const slot = apertureSlot(state, category, w);
    if (slot) return { ...shape, onWall: w, offsetM: slot.offsetM };
  }
  // Nothing fits cleanly: place it centred on wall A and let the core say so.
  return { ...shape, onWall: 'WALL_A', offsetM: Math.max(0, (room.lx - widthM) / 2) };
}

/**
 * A new phonoabsorbent still takes a quarter of the emptiest surface it can
 * find — that is the behaviour this replaces, and it is worth keeping — but it
 * takes it as a RECTANGLE now rather than as a coverage fraction. The target
 * area is the same 25% of what that surface has free; the shape is the surface's
 * own aspect ratio, so a panel on a long wall comes out long, and it is rounded
 * to the centimetre the size inputs work in.
 *
 * It is then placed at the anchor edge — the top of a wall, the wall-B/wall-A
 * corner of a floor — clear of every opening and every panel already there. If
 * the surface has no free rectangle that size the panel is shrunk until it fits,
 * and if nothing fits at all this returns null: an object that cannot be put
 * anywhere should not be added and then complained about.
 */
export function absorberSlot(state, areas, surface) {
  const info = areas[surface];
  if (!info || !info.exists || info.areaM2 <= 0) return null;

  const { spanU, spanV } = surfaceSpans(state.room, surface);
  if (!(spanU > 0 && spanV > 0)) return null;

  const free = Math.max(0, (1 - objectFraction(state, areas, surface)) * info.areaM2);
  const target = free * 0.25;
  const round = (v, span) =>
    Math.min(span, Math.max(MIN_PANEL_M, Math.round(v * 100) / 100));
  let widthM = round(Math.sqrt(Math.max(target, 0) * (spanU / spanV)), spanU);
  let heightM = round(Math.sqrt(Math.max(target, 0) * (spanV / spanU)), spanV);

  const obstacles = surfaceObstacles(state, surface);
  let slot = findSlot(obstacles, spanU, spanV, widthM, heightM, null, surface);
  for (let i = 0; !slot && i < 12; i++) {
    const nextW = Math.max(MIN_PANEL_M, Math.round(widthM * 0.85 * 100) / 100);
    const nextH = Math.max(MIN_PANEL_M, Math.round(heightM * 0.85 * 100) / 100);
    if (nextW === widthM && nextH === heightM) break;
    widthM = nextW;
    heightM = nextH;
    slot = findSlot(obstacles, spanU, spanV, widthM, heightM, null, surface);
  }
  if (!slot) return null;

  return { widthM, heightM, offsetM: slot.offsetM, sillM: slot.sillM, freeM2: free };
}

/**
 * `surface` names the host the user picked. Without one the old rule stands:
 * the emptiest surface that can actually hold a panel — "emptiest" alone was
 * not enough, since the roomiest surface by area can still have no free
 * RECTANGLE left in it.
 */
export function makeAbsorber(state, areas, materialId = '', surface = null) {
  let host = surface;
  let slot = host ? absorberSlot(state, areas, host) : null;

  if (!host) {
    let bestFree = -1;
    for (const s of HOSTABLE_SURFACES) {
      const info = areas[s];
      if (!info || !info.exists || info.areaM2 <= 0) continue;
      const free = (1 - objectFraction(state, areas, s)) * info.areaM2;
      if (free <= bestFree) continue;
      const candidate = absorberSlot(state, areas, s);
      if (!candidate) continue;
      host = s;
      slot = candidate;
      bestFree = free;
    }
  }
  if (!host || !slot) return null;

  return {
    id: newObjectId(), category: 'phonoabsorbent', type: materialId,
    hostSurface: host, widthM: slot.widthM, heightM: slot.heightM,
    offsetM: slot.offsetM, sillM: slot.sillM,
  };
}

/**
 * Which surfaces may receive a new object of this category, and what is in the
 * way where they may not. The picker in the rail is drawn straight from this:
 * every candidate is listed, in the order the rest of the app names surfaces,
 * and one that cannot take the object is offered as refused with the reason,
 * never hidden. Knowing WHY a wall is unavailable is half of knowing what to do
 * about it.
 *
 * An opening goes on a wall; a phonoabsorbent goes on any of the six surfaces.
 * Nothing here mints an id or touches state.
 */
export function hostCandidates(state, areas, category) {
  if (category === 'phonoabsorbent') {
    return HOSTABLE_SURFACES.map((surface) => {
      const info = areas[surface];
      if (!info || !info.exists || info.areaM2 <= 0) {
        return { surface, ok: false, hint: 'not in this room' };
      }
      const slot = absorberSlot(state, areas, surface);
      if (!slot) return { surface, ok: false, hint: 'no free space left' };
      return {
        surface, ok: true,
        hint: `${slot.freeM2.toFixed(2)} m² free · ${slot.widthM.toFixed(2)} × ${slot.heightM.toFixed(2)} m`,
      };
    });
  }

  return WALLS.map((wall) => {
    const span = wallWidth(state.room, wall);
    if (!(span > 0)) return { surface: wall, ok: false, hint: 'not in this room' };
    const slot = apertureSlot(state, category, wall);
    if (!slot) return { surface: wall, ok: false, hint: 'no clear span left' };
    return {
      surface: wall, ok: true,
      hint: `${span.toFixed(2)} m wide · ${slot.widthM.toFixed(2)} × ${slot.heightM.toFixed(2)} m`,
    };
  });
}

/**
 * Move a panel to a new host surface, keeping it as close as the new surface
 * allows to the size it had. Returns false when the new host has no room, in
 * which case nothing is changed and the panel stays where it was.
 */
export function rehostAbsorber(state, o, surface) {
  const { spanU, spanV } = surfaceSpans(state.room, surface);
  if (!(spanU > 0 && spanV > 0)) return false;
  const from = {
    hostSurface: o.hostSurface, offsetM: o.offsetM, sillM: o.sillM,
    widthM: o.widthM, heightM: o.heightM,
  };
  o.hostSurface = surface;
  o.widthM = Math.min(o.widthM, spanU);
  o.heightM = Math.min(o.heightM, spanV);
  const slot = findSlot(
    surfaceObstacles(state, surface, o.id), spanU, spanV,
    o.widthM, o.heightM, null, surface);
  if (!slot) {
    // placeAbsorbers would shrink it to fit, which is the right behaviour for a
    // repair but a surprising one for a deliberate move: better to say no.
    Object.assign(o, from);
    return false;
  }
  o.offsetM = slot.offsetM;
  o.sillM = slot.sillM;
  return true;
}

// freeOffset walks the wall in 1 cm steps looking for a slot the new opening
// can occupy without intersecting one already there. Touching along an edge is
// not an overlap — a door and a sidelight sharing a jamb is a real thing to
// draw — so the test is strict inequality on both axes, exactly as geom's is.
//
// Centred is preferred, then from the left, and last flush with the far edge,
// which no grid step is guaranteed to land on. The answer is given to the
// centimetre where that position is itself free, and exactly where rounding
// would push it into a neighbour. It never exceeds span − widthM, not even by
// the EPS that touching a neighbour is allowed. The caller has already refused
// an opening wider than the wall.
function freeOffset(state, wall, widthM, heightM, sillM, span) {
  const others = apertures(state).filter((a) => a.onWall === wall);
  const max = span - widthM;
  const clear = (offsetM) => !others.some((o) => rectsOverlap(
    objectRect({ offsetM, sillM, widthM, heightM }), objectRect(o)));

  const candidates = [max / 2];
  for (let x = 0; x < max; x += 0.01) candidates.push(x);
  candidates.push(max);

  for (const offsetM of candidates) {
    if (!clear(offsetM)) continue;
    const rounded = Math.min(Math.round(offsetM * 100) / 100, max);
    return clear(rounded) ? rounded : offsetM;
  }
  return null;
}
