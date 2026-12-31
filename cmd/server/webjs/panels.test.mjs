// Phonoabsorbent placement in web/js/state.js: a panel never overlaps an opening
// or another panel, and never leaves its surface.

import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import {
  HOSTABLE_SURFACES, MIN_PANEL_M, derivedSurfaces, makeAbsorber, moveAbsorber,
  objectAreaM2, placeAbsorbers, rehostAbsorber, resizeAbsorber, surfaceSpans,
} from '../../../web/js/state.js';
import {
  assertClose, assertPanelsValid, door, emptyState, panel, windowOpening,
} from './helpers.mjs';

/** A wall with a door in the middle of it, u from 1.1 to 1.92, v up to 2.03. */
function wallWithDoor(...panels) {
  const state = emptyState();
  state.objects.push(door({ offsetM: 1.1 }), ...panels);
  return state;
}

describe('placeAbsorbers', () => {
  test('a legal panel is left exactly where it is, butted against the door', () => {
    const p = panel({ offsetM: 0.5, sillM: 0.3 });
    const state = wallWithDoor(p);
    placeAbsorbers(state, 'WALL_A');
    assert.deepEqual([p.offsetM, p.sillM, p.widthM, p.heightM, p.unplaced], [0.5, 0.3, 0.6, 0.6, false]);
  });

  test('a panel over an opening moves off it', () => {
    const p = panel({ offsetM: 1.2, sillM: 0.3 });
    const state = wallWithDoor(p);
    placeAbsorbers(state, 'WALL_A');
    assertPanelsValid(state, 'WALL_A');
    assert.equal(p.unplaced, false);
    assert.deepEqual([p.widthM, p.heightM], [0.6, 0.6], 'moved, not shrunk');
  });

  test('the older of two overlapping panels stays put', () => {
    const older = panel({ offsetM: 0.2, sillM: 0.2 });
    const newer = panel({ offsetM: 0.4, sillM: 0.4 });
    const state = wallWithDoor(older, newer);
    placeAbsorbers(state, 'WALL_A');
    assert.deepEqual([older.offsetM, older.sillM], [0.2, 0.2]);
    assertPanelsValid(state, 'WALL_A');
    assert.equal(newer.unplaced, false);
  });

  test('a panel larger than the surface, or outside it, is brought inside', () => {
    const p = panel({ widthM: 9, heightM: 9, offsetM: -1, sillM: 5 });
    const state = emptyState();
    state.objects.push(p);
    placeAbsorbers(state, 'WALL_A');
    assert.deepEqual([p.widthM, p.heightM, p.offsetM, p.sillM], [3.0, 2.63, 0, 0]);
    assertPanelsValid(state, 'WALL_A');
  });

  test('with no room left a panel is unplaced, and is placed again once there is', () => {
    const full = panel({ widthM: 3, heightM: 2.63 });
    const extra = panel();
    const state = emptyState();
    state.objects.push(full, extra);
    placeAbsorbers(state, 'WALL_A');
    assert.equal(extra.unplaced, true);
    assert.equal(objectAreaM2(extra, 7.89), 0);
    assertPanelsValid(state, 'WALL_A');

    full.widthM = 1;
    placeAbsorbers(state, 'WALL_A');
    assert.equal(extra.unplaced, false);
    assertPanelsValid(state, 'WALL_A');
  });

  test('shrinks a panel that no longer fits anywhere at its size', () => {
    const p = panel({ widthM: 2, heightM: 2 });
    const state = wallWithDoor(p);
    placeAbsorbers(state, 'WALL_A');
    assert.equal(p.unplaced, false);
    assert.ok(p.widthM < 2 && p.heightM < 2, `${p.widthM} × ${p.heightM}`);
    assertPanelsValid(state, 'WALL_A');
  });
});

describe('makeAbsorber', () => {
  test('keeps clear of openings and earlier panels until the wall is full', () => {
    const state = emptyState();
    state.objects.push(door(), windowOpening({ offsetM: 1.5 }));
    let made = 0;
    for (; made < 200; made++) {
      const p = makeAbsorber(state, derivedSurfaces(state), 'panel', 'WALL_A');
      if (!p) break;
      state.objects.push(p);
      assertPanelsValid(state, 'WALL_A', `panel ${made}`);
    }
    assert.ok(made > 3, `only ${made} panels fitted`);
  });

  test('returns null when the named surface has no free rectangle', () => {
    const state = emptyState();
    state.objects.push(panel({ widthM: 3, heightM: 2.63 }));
    assert.equal(makeAbsorber(state, derivedSurfaces(state), 'panel', 'WALL_A'), null);
  });
});

describe('moveAbsorber', () => {
  test('stops against an opening', () => {
    const p = panel({ offsetM: 0.1, sillM: 0.3 });
    const state = wallWithDoor(p);
    moveAbsorber(state, p, 'u', 2.5);
    assertClose(p.offsetM, 1.1 - 0.6);
    assertPanelsValid(state, 'WALL_A');
  });

  test('stops against another panel, from either side', () => {
    const left = panel({ offsetM: 0 });
    const right = panel({ offsetM: 2 });
    const state = emptyState();
    state.objects.push(left, right);
    moveAbsorber(state, left, 'u', 9);
    assertClose(left.offsetM, 1.4);
    moveAbsorber(state, right, 'u', -9);
    assertClose(right.offsetM, 2.0);
    assertPanelsValid(state, 'WALL_A');
  });

  test('never leaves the surface, on either axis, whatever it is asked for', () => {
    const p = panel({ offsetM: 1, sillM: 1 });
    const state = emptyState();
    state.objects.push(p);
    for (const [axis, value, key, want] of [
      ['u', 99, 'offsetM', 2.4], ['u', -99, 'offsetM', 0], ['v', 99, 'sillM', 2.03],
      ['v', -99, 'sillM', 0], ['u', NaN, 'offsetM', 0],
    ]) {
      moveAbsorber(state, p, axis, value);
      assertClose(p[key], want, `${axis}=${value} gave ${p[key]}`);
    }
  });
});

describe('resizeAbsorber', () => {
  test('grows only as far as the neighbouring opening', () => {
    const p = panel({ offsetM: 0.2, sillM: 0.3 });
    const state = wallWithDoor(p);
    resizeAbsorber(state, p, 'u', 9);
    assertClose(p.widthM, 1.1);
    assertClose(p.offsetM, 0);
    assertPanelsValid(state, 'WALL_A');
  });

  test('pulls the near edge back when grown at the far edge', () => {
    const p = panel({ offsetM: 2.4, sillM: 2 });
    const state = emptyState();
    state.objects.push(p);
    resizeAbsorber(state, p, 'u', 1.5);
    assertClose(p.widthM, 1.5);
    assertClose(p.offsetM, 1.5);
    resizeAbsorber(state, p, 'v', 9);
    assertClose(p.heightM, 2.63);
    assertClose(p.sillM, 0);
    assertPanelsValid(state, 'WALL_A');
  });

  test('never shrinks below the minimum panel', () => {
    const p = panel();
    const state = emptyState();
    state.objects.push(p);
    resizeAbsorber(state, p, 'u', -1);
    assert.equal(p.widthM, MIN_PANEL_M);
  });
});

describe('rehostAbsorber', () => {
  test('moves to a free slot on the new surface, clear of its openings', () => {
    const p = panel({ hostSurface: 'FLOOR' });
    const state = emptyState();
    state.objects.push(door({ onWall: 'WALL_B' }), panel({ hostSurface: 'WALL_B', offsetM: 1.5, sillM: 2 }), p);
    assert.equal(rehostAbsorber(state, p, 'WALL_B'), true);
    assert.equal(p.hostSurface, 'WALL_B');
    assertPanelsValid(state, 'WALL_B');
  });

  test('is capped at the new surface', () => {
    const p = panel({ hostSurface: 'FLOOR', widthM: 2.9, heightM: 2.69 });
    const state = emptyState();
    state.objects.push(p);
    assert.equal(rehostAbsorber(state, p, 'WALL_B'), true);
    assert.deepEqual([p.widthM, p.heightM], [2.7, 2.63]);
    assertPanelsValid(state, 'WALL_B');
  });

  test('refuses, changing nothing, when the new surface has no room', () => {
    const p = panel({ hostSurface: 'FLOOR', offsetM: 0.3, sillM: 0.4 });
    const state = emptyState();
    state.objects.push(panel({ hostSurface: 'CEILING', widthM: 3, heightM: 2.7 }), p);
    const before = { ...p };
    assert.equal(rehostAbsorber(state, p, 'CEILING'), false);
    assert.equal(rehostAbsorber(state, p, 'DOOR'), false);
    assert.deepEqual(p, before);
  });
});

test('any sequence of add, move, resize and rehost keeps every panel legal', () => {
  // A fixed-seed generator, so a failure reproduces.
  let seed = 12345;
  const random = () => {
    seed = (seed * 48271) % 2147483647;
    return seed / 2147483647;
  };
  const pick = (list) => list[Math.floor(random() * list.length)];

  const state = emptyState();
  state.objects.push(door({ offsetM: 0.4 }), windowOpening({ onWall: 'WALL_B', offsetM: 0.7 }));
  const panels = () => state.objects.filter((o) => o.category === 'phonoabsorbent');

  for (let step = 0; step < 600; step++) {
    const roll = random();
    const all = panels();
    let action = 'add';
    if (all.length < 3 || (roll < 0.1 && all.length < 14)) {
      const p = makeAbsorber(state, derivedSurfaces(state), 'panel', pick(HOSTABLE_SURFACES));
      if (p) state.objects.push(p);
    } else {
      const p = pick(all);
      const axis = pick(['u', 'v']);
      const { spanU, spanV } = surfaceSpans(state.room, p.hostSurface);
      const value = (random() * 1.4 - 0.2) * (axis === 'u' ? spanU : spanV);
      if (roll < 0.45) {
        action = 'move';
        moveAbsorber(state, p, axis, value);
      } else if (roll < 0.85) {
        action = 'resize';
        resizeAbsorber(state, p, axis, value);
      } else {
        action = 'rehost';
        rehostAbsorber(state, p, pick(HOSTABLE_SURFACES));
      }
    }
    for (const surface of HOSTABLE_SURFACES) assertPanelsValid(state, surface, `step ${step} (${action})`);
  }
});
