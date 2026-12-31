// What web/js/state.js sends to /api/analyze.

import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import {
  APERTURE_OPEN, analyzePayload, assignmentsPayload, clampSurfaces, derivedSurfaces,
  initialState, surfacePatches,
} from '../../../web/js/state.js';
import {
  assertClose, door, emptyState, panel, windowOpening,
} from './helpers.mjs';

const payloadOf = (state) => assignmentsPayload(state, derivedSurfaces(state));
const onSurface = (state, surface) => payloadOf(state).filter((a) => a.surface === surface);
const sum = (entries) => entries.reduce((total, e) => total + e.areaM2, 0);

describe('derivedSurfaces', () => {
  test('a bare shell has six surfaces and no opening surfaces', () => {
    const areas = derivedSurfaces(emptyState());
    assertClose(areas.FLOOR.areaM2, 3.0 * 2.7);
    assertClose(areas.CEILING.areaM2, 3.0 * 2.7);
    for (const wall of ['WALL_A', 'WALL_C']) assertClose(areas[wall].areaM2, 3.0 * 2.63);
    for (const wall of ['WALL_B', 'WALL_D']) assertClose(areas[wall].areaM2, 2.7 * 2.63);
    assert.equal(areas.DOOR.exists, false);
    assert.equal(areas.WINDOW.exists, false);
  });

  test('openings move area out of their own wall and into DOOR or WINDOW', () => {
    const state = emptyState();
    state.objects.push(
      door({ widthM: 0.8, heightM: 2 }),
      door({ widthM: 0.5, heightM: 1, offsetM: 1 }),
      windowOpening({ onWall: 'WALL_B', widthM: 1.5, heightM: 1 }),
      panel({ hostSurface: 'WALL_C' }),
    );
    const areas = derivedSurfaces(state);
    assertClose(areas.WALL_A.areaM2, 3.0 * 2.63 - 2.1);
    assertClose(areas.WALL_A.cutM2, 2.1);
    assertClose(areas.WALL_B.areaM2, 2.7 * 2.63 - 1.5);
    assertClose(areas.WALL_C.areaM2, 3.0 * 2.63, 'a panel cuts nothing');
    assertClose(areas.DOOR.areaM2, 2.1);
    assertClose(areas.WINDOW.areaM2, 1.5);
  });

  test('how far a door stands open changes no area', () => {
    const state = emptyState();
    state.objects.push(door());
    const shut = derivedSurfaces(state);
    state.objects[0].openFraction = 0.7;
    assert.deepEqual(derivedSurfaces(state), shut);
  });
});

describe('assignmentsPayload', () => {
  test('nothing chosen sends nothing', () => {
    assert.deepEqual(payloadOf(initialState()), []);
  });

  test('a single patch over the whole surface omits areaM2', () => {
    const state = emptyState();
    state.assignments.FLOOR = { materialId: 'carpet', coverage: 1 };
    state.objects.push(door({ type: 'door_wood' }));
    assert.deepEqual(payloadOf(state), [
      { surface: 'FLOOR', materialId: 'carpet' },
      { surface: 'DOOR', materialId: 'door_wood' },
    ]);
  });

  test('a single partial patch carries its area rounded to 4 dp', () => {
    const state = emptyState();
    state.assignments.FLOOR = { materialId: 'carpet', coverage: 1 / 7 }; // 1.157142857… m²
    assert.deepEqual(payloadOf(state), [{ surface: 'FLOOR', materialId: 'carpet', areaM2: 1.1571 }]);
  });

  test('entries follow the canonical surface order', () => {
    const state = emptyState();
    state.objects.push(windowOpening({ type: 'glass', onWall: 'WALL_C' }), door({ type: 'wood' }));
    for (const surface of ['WALL_D', 'CEILING', 'WALL_A', 'FLOOR']) {
      state.assignments[surface] = { materialId: 'm', coverage: 1 };
    }
    assert.deepEqual(payloadOf(state).map((a) => a.surface),
      ['FLOOR', 'CEILING', 'WALL_A', 'WALL_D', 'DOOR', 'WINDOW']);
  });

  test('patches whose roundings would overflow the surface are clamped to it', () => {
    const state = emptyState(); // floor: 8.1 m²
    // They claim 8.09999 m² between them, but round to 2.7001 + 2.7001 + 2.6999
    // = 8.1001 m².
    state.objects.push(...[2.70006, 2.70006, 2.69987].map(
      (widthM) => panel({ hostSurface: 'FLOOR', widthM, heightM: 1 })));
    const entries = onSurface(state, 'FLOOR');
    assert.deepEqual(entries.slice(0, 2).map((e) => e.areaM2), [2.7001, 2.7001]);
    assertClose(entries[2].areaM2, 8.1 - 5.4002);
    assert.ok(sum(entries) <= derivedSurfaces(state).FLOOR.areaM2 + 1e-9, `sum ${sum(entries)}`);
  });

  test('a filled surface gives the last patch the exact remainder', () => {
    const state = emptyState();
    // Three 1.00004 m² doors: rounded one by one they would leave 0.00012 m²
    // of the DOOR surface to the server's default finish.
    state.objects.push(...['WALL_A', 'WALL_B', 'WALL_C'].map(
      (onWall) => door({ onWall, type: 'door_steel', widthM: 1.00004, heightM: 1 })));
    const area = derivedSurfaces(state).DOOR.areaM2;
    const entries = onSurface(state, 'DOOR');
    assert.deepEqual(entries.slice(0, 2).map((e) => e.areaM2), [1, 1]);
    assert.equal(entries[2].areaM2, area - 2);
    assert.equal(sum(entries), area);
  });

  test('a panel plus a finish over the rest fill the wall exactly', () => {
    const state = emptyState({ lx: 3.0007, lz: 2.6303 });
    state.objects.push(panel({ widthM: 1.23, heightM: 0.77 }));
    state.assignments.WALL_A = { materialId: 'plaster', coverage: 1 };
    const areas = derivedSurfaces(state);
    clampSurfaces(state, areas);
    const entries = assignmentsPayload(state, areas);
    assert.deepEqual(entries.map((e) => e.materialId), ['panel', 'plaster']);
    assert.equal(entries[0].areaM2, 0.9471);
    assert.equal(entries[1].areaM2, areas.WALL_A.areaM2 - 0.9471);
  });

  test('untyped openings produce no patch, and do not discard typed ones', () => {
    const state = emptyState();
    state.objects.push(door(), door({ onWall: 'WALL_B', type: 'door_steel', widthM: 0.9, heightM: 2 }));
    assert.deepEqual(payloadOf(state), [{ surface: 'DOOR', materialId: 'door_steel', areaM2: 1.8 }]);
    state.objects[1].type = '';
    assert.deepEqual(payloadOf(state), []);
  });

  test('an unplaced panel claims nothing', () => {
    const state = emptyState();
    state.objects.push(panel({ unplaced: true }));
    assert.deepEqual(payloadOf(state), []);
  });
});

describe('open and ajar openings', () => {
  const ajar = (openFraction, type = 'door_wood') => {
    const state = emptyState();
    state.objects.push(door({ widthM: 0.8, heightM: 2, type, openFraction }));
    return state;
  };
  const patches = (state) => surfacePatches(state, derivedSurfaces(state), 'DOOR')
    .map(({ materialId, areaM2 }) => ({ materialId, areaM2 }));

  test('a shut door is one patch of leaf', () => {
    assert.deepEqual(patches(ajar(0)), [{ materialId: 'door_wood', areaM2: 1.6 }]);
  });

  test('an ajar door is split into leaf and aperture_open', () => {
    assert.equal(APERTURE_OPEN, 'aperture_open');
    assert.deepEqual(payloadOf(ajar(0.25)), [
      { surface: 'DOOR', materialId: 'door_wood', areaM2: 1.2 },
      { surface: 'DOOR', materialId: 'aperture_open', areaM2: 1.6 - 1.2 }, // the remainder
    ]);
  });

  test('a fully open door is free space over the whole surface', () => {
    assert.deepEqual(payloadOf(ajar(1)), [{ surface: 'DOOR', materialId: 'aperture_open' }]);
    assert.deepEqual(payloadOf(ajar(7)), [{ surface: 'DOOR', materialId: 'aperture_open' }],
      'openFraction is clamped to 1');
  });

  test('an untyped ajar door still sends its open part', () => {
    assert.deepEqual(payloadOf(ajar(0.25, '')), [{ surface: 'DOOR', materialId: 'aperture_open', areaM2: 0.4 }]);
  });

  test('awkward open fractions still fill the surface exactly', () => {
    const state = emptyState();
    state.objects.push(
      door({ type: 'door_wood', openFraction: 1 / 3 }),
      door({ type: 'door_wood', onWall: 'WALL_B', widthM: 0.73, openFraction: 2 / 7 }),
    );
    const area = derivedSurfaces(state).DOOR.areaM2;
    const entries = onSurface(state, 'DOOR');
    assert.equal(entries.length, 4);
    assert.equal(sum(entries.slice(0, 3)) + entries[3].areaM2, area);
    assert.equal(entries[3].areaM2, area - sum(entries.slice(0, 3)));
  });
});

describe('analyzePayload', () => {
  const treatedState = () => {
    const state = initialState();
    state.objects[0].type = 'door_wood';
    state.objects.push(panel({ hostSurface: 'CEILING' }));
    state.assignments.FLOOR = { materialId: 'carpet', coverage: 1 };
    return state;
  };

  test('sends the room, explicit aperture positions, assignments and ceiling', () => {
    const state = treatedState();
    const areas = derivedSurfaces(state);
    assert.deepEqual(analyzePayload(state, areas), {
      room: { lx: 3.0, ly: 2.7, lz: 2.63 },
      apertures: [
        { kind: 'DOOR', widthM: 0.62, heightM: 2.0, onWall: 'WALL_A', offsetM: 1.19, sillM: 0 },
        { kind: 'WINDOW', widthM: 1.82, heightM: 1.2, onWall: 'WALL_B', offsetM: 0.44, sillM: 0.715 },
      ],
      assignments: assignmentsPayload(state, areas),
      fMaxHz: 300,
    });
    assert.deepEqual(assignmentsPayload(state, areas).map((a) => a.surface), ['FLOOR', 'CEILING', 'DOOR']);
  });

  test('untreated differs only by sending assignments: []', () => {
    const state = treatedState();
    const areas = derivedSurfaces(state);
    const treated = analyzePayload(state, areas);
    assert.deepEqual(analyzePayload(state, areas, { untreated: true }), { ...treated, assignments: [] });
  });
});
