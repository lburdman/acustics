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
      },
      {
        id: newObjectId(), category: 'window', type: '', hostSurface: 'WINDOW',
        widthM: 1.82, heightM: 1.2, onWall: 'WALL_B', offsetM: 0.44, sillM: 0.715,
      },
    ],
    // surface id -> { materialId: '' | id, coverage: 0..1 } — the surface's own
    // finish, distinct from the objects attached to it.
    assignments: {},
    selectedIndex: 0,
  };
}

/**
 * One shape for all three categories:
 *
 *   { id, category, type, hostSurface, … }
 *
 *   category    'door' | 'window' | 'phonoabsorbent'
 *   type        a materialId whose catalog category matches, or '' for "leave
 *               it to the surface default"
 *   hostSurface the SurfaceID the object's absorption lands on: DOOR and WINDOW
 *               for the two aggregate opening surfaces, any of FLOOR, CEILING
 *               or WALL_A..D for a phonoabsorbent
 *
 * Doors and windows additionally carry the geometry geom needs — widthM,
 * heightM, onWall, offsetM, sillM. A phonoabsorbent carries `coverage`, a
 * fraction of its host surface, and no position at all: absorption depends on
 * area, not on placement, exactly as it does for an opening.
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
 * the coverage slider always has a denominator.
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

/** The area one object claims on its host surface. */
export function objectAreaM2(o, areaM2) {
  if (o.category === 'phonoabsorbent') return clamp01(o.coverage ?? 0) * areaM2;
  return o.widthM * o.heightM;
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
 * does not add area to the room. So each object is capped by what the objects
 * before it left, and the finish is capped by whatever they all left. Two 60%
 * sliders on one wall therefore become 60% + 40% here rather than a 422 from
 * the core.
 */
export function clampSurfaces(state, areas) {
  for (const surface of HOSTABLE_SURFACES) {
    let used = 0;
    for (const o of objectsOn(state, surface)) {
      if (o.category !== 'phonoabsorbent') continue;
      o.coverage = Math.min(clamp01(o.coverage ?? 0), Math.max(0, 1 - used));
      used += o.coverage;
    }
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
 */
export function surfacePatches(state, areas, surface) {
  const info = areas[surface];
  const areaM2 = info && info.exists ? info.areaM2 : 0;
  const out = [];
  if (areaM2 <= 0) return out;

  for (const o of objectsOn(state, surface)) {
    out.push({ key: `obj-${o.id}`, object: o, materialId: o.type || '', areaM2: objectAreaM2(o, areaM2) });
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

/**
 * A new door is 0.82 × 2.03 m on the first wall with room for it; a new window
 * 1.20 × 1.20 m, centred, sill (Lz − h)/2. Both are placed where they do not
 * intersect an opening already on that wall, because the core refuses overlaps.
 */
export function makeAperture(state, category) {
  const { room } = state;
  const isDoor = category === 'door';
  const widthM = isDoor ? Math.min(0.82, room.lx * 0.9, room.ly * 0.9) : Math.min(1.2, room.lx * 0.9, room.ly * 0.9);
  const heightM = isDoor ? Math.min(2.03, room.lz) : Math.min(1.2, room.lz);
  const sillM = isDoor ? 0 : Math.max(0, (room.lz - heightM) / 2);
  const shape = {
    id: newObjectId(), category, type: '',
    hostSurface: isDoor ? 'DOOR' : 'WINDOW',
    widthM, heightM, sillM,
  };

  for (const wall of WALLS) {
    const span = wallWidth(room, wall);
    if (span < widthM) continue;
    const offsetM = freeOffset(state, wall, widthM, heightM, sillM, span);
    if (offsetM !== null) return { ...shape, onWall: wall, offsetM };
  }
  // Nothing fits cleanly: place it centred on wall A and let the core say so.
  return { ...shape, onWall: 'WALL_A', offsetM: Math.max(0, (room.lx - widthM) / 2) };
}

/**
 * A new phonoabsorbent takes a quarter of the emptiest surface it can find. It
 * has no position, so there is nothing to place it against — only an area to
 * fit inside what that surface still has free.
 */
export function makeAbsorber(state, areas, materialId = '') {
  let best = 'WALL_A';
  let bestFree = -1;
  for (const surface of HOSTABLE_SURFACES) {
    const info = areas[surface];
    if (!info || !info.exists || info.areaM2 <= 0) continue;
    const free = (1 - objectFraction(state, areas, surface)) * info.areaM2;
    if (free > bestFree) { best = surface; bestFree = free; }
  }
  const info = areas[best];
  const freeFraction = info && info.areaM2 > 0 ? 1 - objectFraction(state, areas, best) : 0;
  return {
    id: newObjectId(), category: 'phonoabsorbent', type: materialId,
    hostSurface: best, coverage: Math.max(0, Math.min(0.25, freeFraction)),
  };
}

// freeOffset walks the wall in 1 cm steps looking for a slot the new opening
// can occupy without intersecting one already there. Touching along an edge is
// not an overlap — a door and a sidelight sharing a jamb is a real thing to
// draw — so the test is strict inequality on both axes, exactly as geom's is.
function freeOffset(state, wall, widthM, heightM, sillM, span) {
  const others = apertures(state).filter((a) => a.onWall === wall);
  const centred = Math.max(0, (span - widthM) / 2);
  const candidates = [centred];
  for (let x = 0; x <= span - widthM + 1e-9; x += 0.01) candidates.push(x);

  for (const offsetM of candidates) {
    if (offsetM < 0 || offsetM + widthM > span + 1e-9) continue;
    const clash = others.some((o) =>
      offsetM < o.offsetM + o.widthM - 1e-9 &&
      o.offsetM < offsetM + widthM - 1e-9 &&
      sillM < o.sillM + o.heightM - 1e-9 &&
      o.sillM < sillM + heightM - 1e-9);
    if (!clash) return Math.round(offsetM * 100) / 100;
  }
  return null;
}
