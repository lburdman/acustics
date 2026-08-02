// The editable model of the room, and the request it turns into.
//
// Geometry only. Every acoustic quantity is read back off the API response.

/** Walls A and C span Lx; walls B and D span Ly. This is geom's convention. */
export const WALLS = ['WALL_A', 'WALL_B', 'WALL_C', 'WALL_D'];

/** Canonical surface order, matching geom.AllSurfaceIDs(). */
export const SURFACE_ORDER = [
  'FLOOR', 'CEILING', 'WALL_A', 'WALL_B', 'WALL_C', 'WALL_D', 'DOOR', 'WINDOW',
];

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

let nextApertureId = 1;

/** The reference room of PRD §B2, which every golden figure is stated against. */
export function initialState() {
  return {
    room: { lx: 3.0, ly: 2.7, lz: 2.63 },
    fMaxHz: 300,
    apertures: [
      { id: nextApertureId++, kind: 'DOOR', widthM: 0.62, heightM: 2.0, onWall: 'WALL_A', offsetM: 1.19, sillM: 0 },
      { id: nextApertureId++, kind: 'WINDOW', widthM: 1.82, heightM: 1.2, onWall: 'WALL_B', offsetM: 0.44, sillM: 0.715 },
    ],
    // surface id -> { materialId: '' | id, coverage: 0..1 }
    assignments: {},
    selectedIndex: 0,
  };
}

export function newApertureId() {
  return nextApertureId++;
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
 * adds any.
 *
 * The response's own `surfaces` array is authoritative once it arrives — this
 * exists so the rail can render its readouts before the first answer, and so
 * the coverage slider always has a denominator.
 */
export function derivedSurfaces(state) {
  const { room, apertures } = state;
  const cut = { WALL_A: 0, WALL_B: 0, WALL_C: 0, WALL_D: 0 };
  let doorArea = 0;
  let windowArea = 0;

  for (const a of apertures) {
    const area = a.widthM * a.heightM;
    if (cut[a.onWall] !== undefined) cut[a.onWall] += area;
    if (a.kind === 'DOOR') doorArea += area;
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
 * Coverage -> areaM2, per ADR 0009 and the design plan §7.5.
 *
 *   100%  send {surface, materialId} with no areaM2 — blank means the whole
 *         surface, and sending the number instead invites float noise.
 *   0%    send nothing at all for that surface.
 *   else  send min(round(fraction × area, 4), area). The clamp is what keeps
 *         float noise from ever producing SURFACE_OVERFLOW; the core tolerates
 *         1e-9 but relying on that would be relying on a tolerance.
 */
export function assignmentsPayload(state, areas) {
  const out = [];
  for (const surface of SURFACE_ORDER) {
    const a = state.assignments[surface];
    if (!a || !a.materialId) continue;
    const info = areas[surface];
    if (!info || !info.exists || info.areaM2 <= 0) continue;

    const coverage = Math.min(1, Math.max(0, a.coverage ?? 1));
    if (coverage <= 0) continue;
    if (coverage >= 1) {
      out.push({ surface, materialId: a.materialId });
      continue;
    }
    const areaM2 = Math.min(Math.round(coverage * info.areaM2 * 1e4) / 1e4, info.areaM2);
    out.push({ surface, materialId: a.materialId, areaM2 });
  }
  return out;
}

/** True when nothing has been treated, so the treated and untreated runs agree. */
export function isUntreated(state, areas) {
  return assignmentsPayload(state, areas).length === 0;
}

/**
 * The /api/analyze body. Aperture positions are always explicit: two apertures
 * on one wall with no positions given both centre and therefore collide, and
 * the core is right to refuse that (ADR 0017).
 */
export function analyzePayload(state, areas, { untreated = false } = {}) {
  return {
    room: { lx: state.room.lx, ly: state.room.ly, lz: state.room.lz },
    apertures: state.apertures.map((a) => ({
      kind: a.kind,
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
export function makeAperture(state, kind) {
  const { room } = state;
  const widthM = kind === 'DOOR' ? Math.min(0.82, room.lx * 0.9, room.ly * 0.9) : Math.min(1.2, room.lx * 0.9, room.ly * 0.9);
  const heightM = kind === 'DOOR' ? Math.min(2.03, room.lz) : Math.min(1.2, room.lz);
  const sillM = kind === 'DOOR' ? 0 : Math.max(0, (room.lz - heightM) / 2);

  for (const wall of WALLS) {
    const span = wallWidth(room, wall);
    if (span < widthM) continue;
    const offsetM = freeOffset(state, wall, widthM, heightM, sillM, span);
    if (offsetM !== null) {
      return { id: newApertureId(), kind, widthM, heightM, onWall: wall, offsetM, sillM };
    }
  }
  // Nothing fits cleanly: place it centred on wall A and let the core say so.
  return {
    id: newApertureId(), kind, widthM, heightM, onWall: 'WALL_A',
    offsetM: Math.max(0, (room.lx - widthM) / 2), sillM,
  };
}

// freeOffset walks the wall in 1 cm steps looking for a slot the new opening
// can occupy without intersecting one already there. Touching along an edge is
// not an overlap — a door and a sidelight sharing a jamb is a real thing to
// draw — so the test is strict inequality on both axes, exactly as geom's is.
function freeOffset(state, wall, widthM, heightM, sillM, span) {
  const others = state.apertures.filter((a) => a.onWall === wall);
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
