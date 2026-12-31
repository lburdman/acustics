// Fixtures and invariants shared by the web/js/state.js tests.

import assert from 'node:assert/strict';

import {
  apertures, objectRect, objectsOn, rectsOverlap, surfaceSpans,
} from '../../../web/js/state.js';

/** The tolerance geometry is compared at, in geom and in state.js. */
export const EPS = 1e-9;

/** A state with nothing in the room: the PRD reference shell unless told otherwise. */
export function emptyState(room = {}) {
  return {
    room: { lx: 3.0, ly: 2.7, lz: 2.63, ...room },
    fMaxHz: 300,
    objects: [],
    assignments: {},
    selectedIndex: 0,
  };
}

// Ids of hand-built objects count down, so they never collide with the ids
// state.js mints for the objects it builds itself.
let nextId = -1;

function opening(category, props) {
  return {
    id: nextId--, category, type: '',
    hostSurface: category === 'door' ? 'DOOR' : 'WINDOW',
    widthM: 0.82, heightM: 2.03, onWall: 'WALL_A', offsetM: 0, sillM: 0,
    openFraction: 0,
    ...props,
  };
}

export const door = (props = {}) => opening('door', props);
export const windowOpening = (props = {}) => opening('window', { widthM: 1.2, heightM: 1.2, sillM: 0.7, ...props });

export function panel(props = {}) {
  return {
    id: nextId--, category: 'phonoabsorbent', type: 'panel', hostSurface: 'WALL_A',
    widthM: 0.6, heightM: 0.6, offsetM: 0, sillM: 0,
    ...props,
  };
}

/** floats that should be equal up to arithmetic noise */
export function assertClose(actual, expected, message) {
  assert.ok(Math.abs(actual - expected) <= EPS, message ?? `got ${actual}, want ${expected}`);
}

/**
 * The drawing's invariant on one surface: every placed panel lies inside it and
 * overlaps neither an opening nor another placed panel.
 */
export function assertPanelsValid(state, surface, context = '') {
  const { spanU, spanV } = surfaceSpans(state.room, surface);
  const taken = apertures(state).filter((a) => a.onWall === surface).map(objectRect);
  for (const o of objectsOn(state, surface)) {
    if (o.category !== 'phonoabsorbent' || o.unplaced) continue;
    const rect = objectRect(o);
    const where = `${context} ${surface} panel ${JSON.stringify(rect)}`;
    assert.ok(rect.u0 >= -EPS && rect.u1 <= spanU + EPS, `${where} leaves the surface along u (${spanU})`);
    assert.ok(rect.v0 >= -EPS && rect.v1 <= spanV + EPS, `${where} leaves the surface along v (${spanV})`);
    for (const other of taken) {
      assert.ok(!rectsOverlap(rect, other), `${where} overlaps ${JSON.stringify(other)}`);
    }
    taken.push(rect);
  }
}
