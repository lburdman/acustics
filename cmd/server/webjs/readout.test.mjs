// The first resonance already on screen is withdrawn as soon as the room
// changes, without waiting for the debounce or the new analysis. That is a
// matter of main.js's wiring, so the real main.js is booted here.

import assert from 'node:assert/strict';
import { copyFileSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

import { installDom } from './dom.mjs';

const WITH_RESONANCE = 'No modes below 20 Hz. Raise the modal ceiling to see this '
  + 'room\'s first resonance at 57.20 Hz.';
const WITHOUT = 'No modes below 20 Hz. Raise the modal ceiling.';

// main.js cannot be imported in place: stage.js needs three through the page's
// import map, and WebGL. A copy of web/js with inert stand-ins for the stage and
// the curve runs everything else as it is.
const source = fileURLToPath(new URL('../../../web/js/', import.meta.url));
const copy = mkdtempSync(join(tmpdir(), 'web-js-'));
after(() => rmSync(copy, { recursive: true, force: true }));
for (const name of readdirSync(source)) copyFileSync(join(source, name), join(copy, name));
writeFileSync(join(copy, 'package.json'), '{"type":"module"}');
writeFileSync(join(copy, 'stage.js'), `
  export const createStage = () => ({
    views: [{ id: 'room', name: 'Room', label: '' }],
    view() { return { ...this.views[0], index: 0 }; },
    setScene() {}, setReducedMotion() {}, isPlaying: () => false,
  });
  export const fieldAt = () => 0;
  export const absorptionIntegral = () => null;
`);
writeFileSync(join(copy, 'curve.js'),
  'export const createCurve = () => ({ update() {}, setLoading() {} });');

const document = installDom();
const byId = new Map();
document.getElementById = (id) => {
  if (!byId.has(id)) byId.set(id, document.createElement('div'));
  return byId.get(id);
};
document.querySelector = (selector) => document.getElementById(selector);
globalThis.location = { hostname: 'example.test', hash: '' };

// The debounce is fired by hand.
let debounced = null;
window.setTimeout = (fn) => { debounced = fn; return 1; };
window.clearTimeout = () => { debounced = null; };

/** An analysis with no mode under the ceiling. */
const silent = () => ({
  catalogVersion: 'v', speedOfSoundMps: 343, fMaxHz: 20, schroederHz: 200,
  modes: [], modeDamping: [], overlaps: [], placements: [], surfaces: [],
  modeCounts: { total: 0, axial: 0, tangential: 0, oblique: 0 },
  rt60: { sabine: [1, 1, 1, 1, 1, 1], eyring: [1, 1, 1, 1, 1, 1] },
  rtMid: { sabine: 1, eyring: 1 }, volumeM3: 20, totalAreaM2: 45,
  proportion: { ratios: [1, 1.1, 1.3], boltOk: true, bonelloOk: true },
});

// The probe is the request whose ceiling is raised to 200 Hz. `answering` false
// leaves every request pending, as a slow core would.
let answering = true;
globalThis.fetch = (path, init) => {
  if (!answering) return new Promise(() => {});
  let body = { version: 'v', bandsHz: [125, 250, 500, 1000, 2000, 4000], materials: [] };
  if (path === '/api/analyze') {
    body = silent();
    if (JSON.parse(init.body).fMaxHz === 200) body.modes = [{ freqHz: 57.2 }];
  }
  return Promise.resolve({ ok: true, json: async () => body });
};

const settle = () => new Promise((resolve) => setImmediate(resolve));
const readout = () => document.getElementById('readout-mode').textContent;

/** Type into a dimension control, as the user would. */
function enter(id, value) {
  const input = document.getElementById(id);
  input.value = value;
  for (const listener of input.listeners.input) listener({ target: input });
}

/** Run the debounced analysis and let it, and any probe, answer. */
async function analyse() {
  answering = true;
  debounced();
  await settle();
}

await import(pathToFileURL(join(copy, 'main.js')).href);
await settle();
// Below the probe's ceiling, so that only the probe is told of a mode.
enter('in-fmax', '20');
await analyse();

test('a displayed resonance is withdrawn the moment the room changes', async () => {
  assert.equal(readout(), WITH_RESONANCE);

  for (const [id, value] of [['in-lx', '6'], ['rng-ly', '5'], ['in-lz', '3.1']]) {
    answering = false;
    enter(id, value);
    assert.equal(readout(), WITHOUT, `${id}: during the debounce`);
    debounced();
    await settle();
    assert.equal(readout(), WITHOUT, `${id}: while the analysis is pending`);

    enter(id, value);
    await analyse();
    assert.equal(readout(), WITH_RESONANCE, `${id}: once the new room has answered`);
  }
});

test('a change that leaves the dimensions alone keeps the resonance', () => {
  assert.equal(readout(), WITH_RESONANCE);
  answering = false;
  enter('in-fmax', '21');
  assert.equal(readout(), WITH_RESONANCE);
});
