// Door and window placement in web/js/state.js. The server refuses openings that
// overlap or overhang their wall, so a slot the page offers must do neither.

import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import {
  apertureSlot, makeAperture, objectRect, rectsOverlap, wallWidth,
} from '../../../web/js/state.js';
import {
  EPS, assertClose, door, emptyState, windowOpening,
} from './helpers.mjs';

/** The slot must be inside [0, span − width] and clear of the wall's openings. */
function assertSlotValid(state, wall, slot, context = '') {
  const span = wallWidth(state.room, wall);
  const where = `${context} offsetM=${slot.offsetM} width=${slot.widthM} span=${span}`;
  // No tolerance on the bounds: EPS is slack for touching a neighbour only.
  assert.ok(slot.offsetM >= 0 && slot.offsetM <= span - slot.widthM, `${where}: off the wall`);
  for (const other of state.objects.filter((o) => o.onWall === wall)) {
    assert.ok(!rectsOverlap(objectRect(slot), objectRect(other)),
      `${where}: overlaps [${other.offsetM}, ${other.offsetM + other.widthM}]`);
  }
}

/** A room whose wall A is `span` wide, with a door over [0, takenM] of it. */
function takenFromLeft(span, takenM) {
  const state = emptyState({ lx: span });
  state.objects.push(door({ widthM: takenM }));
  return state;
}

describe('apertureSlot', () => {
  test('a door is 0.82 × 2.03 at the floor, centred on a clear wall', () => {
    assert.deepEqual(apertureSlot(emptyState(), 'door', 'WALL_A'),
      { widthM: 0.82, heightM: 2.03, sillM: 0, offsetM: 1.09 });
  });

  test('a window is 1.20 × 1.20, centred both ways', () => {
    const slot = apertureSlot(emptyState(), 'window', 'WALL_B');
    assert.deepEqual([slot.widthM, slot.heightM, slot.offsetM], [1.2, 1.2, 0.75]);
    assertClose(slot.sillM, (2.63 - 1.2) / 2);
  });

  test('with the centre taken it takes the first centimetre from the left', () => {
    const state = emptyState({ lx: 4 });
    state.objects.push(door({ offsetM: 1.59 }));
    assert.equal(apertureSlot(state, 'door', 'WALL_A').offsetM, 0);
    state.objects.push(door({ widthM: 0.31 }));
    assert.equal(apertureSlot(state, 'door', 'WALL_A').offsetM, 0.31);
  });

  test('openings at another height or on another wall are no obstacle', () => {
    const state = emptyState();
    state.objects.push(
      windowOpening({ offsetM: 1, heightM: 0.4, sillM: 2.1 }),
      door({ onWall: 'WALL_C', offsetM: 1.09 }),
    );
    assert.equal(apertureSlot(state, 'door', 'WALL_A').offsetM, 1.09);
  });

  test('is null on a full wall, and mutates nothing', () => {
    const state = takenFromLeft(3, 2.5);
    const before = structuredClone(state);
    assert.equal(apertureSlot(state, 'door', 'WALL_A'), null);
    assert.notEqual(apertureSlot(state, 'door', 'WALL_B'), null);
    assert.deepEqual(state, before);
  });

  test('rounding to the centimetre never moves a slot onto a neighbour', () => {
    // The centred candidate, 1.0025, is clear; 1.00 is not.
    const state = takenFromLeft(2.825, 1.0025);
    const slot = apertureSlot(state, 'door', 'WALL_A');
    assert.notEqual(slot, null);
    assertSlotValid(state, 'WALL_A', slot);
    assertClose(slot.offsetM, (2.825 - 0.82) / 2);
  });

  test('finds a gap that exists only flush with the far edge', () => {
    // [2.175, 2.998] is free: only 2.175 … 2.178 can start the door, between
    // the grid's 2.17 and 2.18.
    const state = takenFromLeft(2.998, 2.175);
    const slot = apertureSlot(state, 'door', 'WALL_A');
    assert.notEqual(slot, null, 'no slot offered');
    assertSlotValid(state, 'WALL_A', slot);
    assertClose(slot.offsetM, 2.998 - 0.82);
  });

  test('rounding to the centimetre never passes the far edge, even by a hair', () => {
    // The wall ends just short of 2.18 + 0.82: by half a nanometre, and by the
    // float noise in 3 − 0.82, which is 2.1799999999999997.
    for (const span of [2.9999999995, 3]) {
      const state = takenFromLeft(span, 2.175);
      const slot = apertureSlot(state, 'door', 'WALL_A');
      assert.notEqual(slot, null, 'no slot offered');
      assertSlotValid(state, 'WALL_A', slot);
      assertClose(slot.offsetM, span - 0.82);
    }
  });

  test('every offered slot is clear, and every gap that fits is offered', () => {
    // Millimetre walls and neighbours, so that neither the centre, the far edge
    // nor the gap need fall on the centimetre grid.
    for (let spanMm = 2000; spanMm <= 3000; spanMm += 7) {
      for (let takenMm = 100; takenMm < spanMm; takenMm += 11) {
        const state = takenFromLeft(spanMm / 1000, takenMm / 1000);
        const slot = apertureSlot(state, 'door', 'WALL_A');
        const context = `span ${spanMm} mm, taken ${takenMm} mm:`;
        assert.equal(slot !== null, spanMm - takenMm >= 820, `${context} slot ${JSON.stringify(slot)}`);
        if (slot) assertSlotValid(state, 'WALL_A', slot, context);
      }
    }
  });
});

describe('makeAperture', () => {
  test('builds a shut, untyped opening on the named wall', () => {
    const { id, ...made } = makeAperture(emptyState(), 'door', 'WALL_B');
    assert.equal(typeof id, 'number');
    assert.deepEqual(made, {
      category: 'door', type: '', hostSurface: 'DOOR', onWall: 'WALL_B',
      widthM: 0.82, heightM: 2.03, offsetM: 0.94, sillM: 0, openFraction: 0,
    });
    assert.equal(makeAperture(emptyState(), 'window', 'WALL_A').hostSurface, 'WINDOW');
  });

  test('successive openings on one wall never overlap, and then it refuses', () => {
    const state = emptyState({ lx: 5 });
    let made = 0;
    for (; made < 20; made++) {
      const slot = makeAperture(state, 'door', 'WALL_A');
      if (!slot) break;
      assertSlotValid(state, 'WALL_A', slot, `door ${made}`);
      state.objects.push(slot);
    }
    assert.ok(made >= 4 && made <= 6, `${made} doors on 5 m`);
  });

  test('with no wall named it takes the first wall with room', () => {
    assert.equal(makeAperture(takenFromLeft(3, 2.5), 'door').onWall, 'WALL_B');
  });

  test('with no room anywhere and no wall named it centres on wall A', () => {
    const state = emptyState();
    for (const onWall of ['WALL_A', 'WALL_B', 'WALL_C', 'WALL_D']) {
      state.objects.push(door({ onWall, widthM: 2.7, heightM: 2.63 }));
    }
    state.objects[0].widthM = 3;
    state.objects[2].widthM = 3;
    const made = makeAperture(state, 'door');
    assert.equal(made.onWall, 'WALL_A');
    assertClose(made.offsetM, 1.09);
    assert.equal(makeAperture(state, 'door', 'WALL_A'), null);
  });
});
