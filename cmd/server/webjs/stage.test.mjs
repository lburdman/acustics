// The physics web/js/stage.js evaluates in the browser: the standing-wave field
// (internal/modal/field.go) and the Absorption view's damping integral
// (internal/damping/placement.go).

import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

// stage.js gets three through the page's import map, so it cannot be imported in
// place. Nothing tested here touches three: the copy has its two imports
// replaced by inert stand-ins and is otherwise the file the page serves.
const source = fileURLToPath(new URL('../../../web/js/stage.js', import.meta.url));
const copy = mkdtempSync(join(tmpdir(), 'web-js-'));
after(() => rmSync(copy, { recursive: true, force: true }));
let code = readFileSync(source, 'utf8');
for (const [line, stub] of [
  ["import * as THREE from 'three';", 'const THREE = {};'],
  ["import { OrbitControls } from 'three/addons/controls/OrbitControls.js';",
    'const OrbitControls = class {};'],
]) {
  assert.ok(code.includes(line), `stage.js no longer has: ${line}`);
  code = code.replace(line, stub);
}
writeFileSync(join(copy, 'stage.mjs'), code);
const { SURFACE_SHEET, absorptionIntegral, fieldAt } = await import(
  pathToFileURL(join(copy, 'stage.mjs')).href);

const room = { lx: 5, ly: 4, lz: 2.8 };
const C = 343;

const close = (got, want, tolerance, message) => assert.ok(
  Math.abs(got - want) <= tolerance,
  `${message ?? 'value'}: got ${got}, want ${want} ± ${tolerance}`);

const MODES = [
  { nx: 1, ny: 0, nz: 0 },
  { nx: 0, ny: 2, nz: 0 },
  { nx: 2, ny: 1, nz: 0 },
  { nx: 1, ny: 1, nz: 1 },
  { nx: 3, ny: 2, nz: 1 },
];

const name = (m) => `(${m.nx},${m.ny},${m.nz})`;

test('every corner of the room is a pressure antinode of every mode', () => {
  for (const mode of MODES) {
    for (const x of [0, room.lx]) {
      for (const y of [0, room.ly]) {
        for (const z of [0, room.lz]) {
          close(Math.abs(fieldAt(room, mode, x, y, z)), 1, 1e-12,
            `${name(mode)} at ${x},${y},${z}`);
        }
      }
    }
  }
});

test('the field is zero on the nodal planes', () => {
  for (const mode of MODES) {
    for (const [axis, n, length] of [
      [0, mode.nx, room.lx], [1, mode.ny, room.ly], [2, mode.nz, room.lz]]) {
      for (let k = 0; k < n; k++) {
        // Off the other two axes' own zeros, so only this plane can be at work.
        const at = [0.13, 0.17, 0.19];
        at[axis] = (length * (2 * k + 1)) / (2 * n);
        close(fieldAt(room, mode, ...at), 0, 1e-12, `${name(mode)} on plane ${k} of axis ${axis}`);
      }
    }
  }
});

test('the field is the product of cosines the core samples', () => {
  const points = [[0.3, 0.7, 1.1], [2.5, 1.0, 0.4], [4.9, 3.9, 2.7], [1.7, 2.2, 1.4]];
  for (const mode of MODES) {
    for (const [x, y, z] of points) {
      const want = Math.cos((mode.nx * Math.PI * x) / room.lx)
        * Math.cos((mode.ny * Math.PI * y) / room.ly)
        * Math.cos((mode.nz * Math.PI * z) / room.lz);
      close(fieldAt(room, mode, x, y, z), want, 1e-12, `${name(mode)} at ${x},${y},${z}`);
    }
  }
  // Signed values worked by hand: cos(π/3), and cos(π) · cos(π/4).
  close(fieldAt(room, { nx: 1, ny: 0, nz: 0 }, room.lx / 3, 1, 1), 0.5, 1e-12);
  close(fieldAt(room, { nx: 1, ny: 1, nz: 0 }, room.lx, room.ly / 4, 1), -Math.SQRT1_2, 1e-12);
});

/** Every surface at one α, as main.js hands it over. */
const uniform = (alpha) => ({
  surfaces: Object.fromEntries(
    Object.keys(SURFACE_SHEET).map((s) => [s, { alpha, patches: [] }])),
});

// Exact in the Float32 α map, and the midpoint rule is exact for cos² over a
// whole axis, so only rounding separates the integral from the closed form.
const ALPHA = 0.25;
const volume = room.lx * room.ly * room.lz;
const area = 2 * (room.lx * room.ly + room.lx * room.lz + room.ly * room.lz);
const sabine = (C * ALPHA * area) / (8 * volume);

/**
 * placement.go for uniform α. A mode's mean square over an axis of length L
 * integrates to L/e, with e = 1 for a zero index and 2 otherwise. The two faces
 * across an axis then give 2·α·e/L of surface over volume integral, so
 * δ = (c/16)·Σ 2·α·e/L.
 */
const closedForm = (mode) => (C * ALPHA / 8) * (
  (mode.nx ? 2 : 1) / room.lx + (mode.ny ? 2 : 1) / room.ly + (mode.nz ? 2 : 1) / room.lz);

const delta = (mode, absorption) => absorptionIntegral(room, mode, absorption, C).deltaN;

test('a uniformly treated room damps an oblique mode at the Sabine pressure decay', () => {
  for (const mode of [{ nx: 1, ny: 1, nz: 1 }, { nx: 3, ny: 2, nz: 1 }]) {
    close(delta(mode, uniform(ALPHA)), sabine, 1e-9 * sabine, name(mode));
  }
  // The same figure as 3·ln(10)/RT60 with Sabine's RT60, to the rounding of the
  // conventional 0.161.
  const rt60 = (0.161 * volume) / (ALPHA * area);
  close(delta({ nx: 1, ny: 1, nz: 1 }, uniform(ALPHA)), (3 * Math.LN10) / rt60, 0.002 * sabine);
});

test('axial and tangential modes graze some surfaces and are damped less', () => {
  const oblique = delta({ nx: 1, ny: 1, nz: 1 }, uniform(ALPHA));
  for (const [kind, mode] of [
    ['axial', { nx: 1, ny: 0, nz: 0 }],
    ['tangential', { nx: 1, ny: 1, nz: 0 }],
  ]) {
    const got = delta(mode, uniform(ALPHA));
    close(got, closedForm(mode), 1e-9 * sabine, kind);
    assert.ok(got < oblique, `${kind}: ${got} is not below the oblique ${oblique}`);
  }
  assert.ok(delta({ nx: 1, ny: 0, nz: 0 }, uniform(ALPHA))
    < delta({ nx: 1, ny: 1, nz: 0 }, uniform(ALPHA)), 'axial below tangential');
});

test('a patch at an antinode damps more than the same patch on a nodal plane', () => {
  // (2,0,0) has an antinode across the middle of the room and a nodal plane a
  // quarter of the way along it.
  const mode = { nx: 2, ny: 0, nz: 0 };
  const withPatch = (centreX) => ({
    surfaces: {
      FLOOR: {
        alpha: 0,
        patches: [{ offsetM: centreX - 0.2, sillM: 1, widthM: 0.4, heightM: 1, alpha: 1 }],
      },
    },
  });
  const antinode = delta(mode, withPatch(room.lx / 2));
  const node = delta(mode, withPatch(room.lx / 4));
  assert.ok(node >= 0, `node: ${node}`);
  assert.ok(antinode > 10 * node, `antinode ${antinode} against node ${node}`);
});
