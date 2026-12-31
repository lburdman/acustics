// The modal response curve of web/js/curve.js, read back from the paths it draws.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installDom } from './dom.mjs';

const document = installDom();
// There is no layout here, so the chart keeps its default size.
globalThis.ResizeObserver = class { observe() {} };

const { createCurve } = await import('../../../web/js/curve.js');

const FMAX = 300;

/** Draw one analysis against its untreated baseline on a fresh chart. */
function draw(treated, untreated, fMaxHz = FMAX) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  createCurve(svg, { reducedMotion: () => true }).update({
    modes: treated.map(({ freqHz, energyWeight }) => ({ freqHz, energyWeight })),
    damping: treated.map(({ bandwidthHz }) => ({ bandwidthHz })),
    ghostModes: untreated.map(({ freqHz, energyWeight }) => ({ freqHz, energyWeight })),
    ghostDamping: untreated.map(({ bandwidthHz }) => ({ bandwidthHz })),
    fMaxHz,
    schroederHz: 200,
  });
  return svg;
}

/** The y of every point on a path. SVG y grows downwards: smaller is louder. */
function ys(svg, cls) {
  const path = svg.querySelector(`.${cls}`);
  assert.ok(path, `no ${cls} path was drawn`);
  const out = path.getAttribute('d').split(' ')
    .filter((_, i) => i % 2 === 1).map(Number);
  assert.ok(out.length > 100 && out.every(Number.isFinite), `unreadable ${cls} path`);
  return out;
}

/** Pixels per decibel, from the chart's own horizontal gridlines, 6 dB apart. */
function pxPerDb(svg) {
  const rows = svg.querySelectorAll('line')
    .filter((n) => ['grid', 'zero'].includes(n.getAttribute('class'))
      && n.getAttribute('y1') === n.getAttribute('y2'))
    .map((n) => Number(n.getAttribute('y1')))
    .sort((a, b) => a - b);
  assert.ok(rows.length > 2, 'no dB gridlines');
  return (rows[1] - rows[0]) / 6;
}

const mode = (freqHz, bandwidthHz, energyWeight = 1) => ({ freqHz, bandwidthHz, energyWeight });

// Close neighbours as well as isolated modes: overlap is what once made treating
// a room raise the drawn curve.
const ROOM = [
  mode(34.3, 1.1), mode(42.9, 1.0), mode(54.9, 1.3, 0.5), mode(61.3, 1.2),
  mode(68.6, 1.4), mode(70.3, 1.2, 0.5), mode(81.0, 1.5, 0.25), mode(118.0, 1.6, 0.5),
  mode(120.1, 1.8, 0.25), mode(210.0, 2.0, 0.25),
];

test('damping the modes never draws the treated curve above the untreated one', () => {
  const treatments = {
    'every mode a little': ROOM.map((m) => ({ ...m, bandwidthHz: m.bandwidthHz * 1.2 })),
    'every mode heavily': ROOM.map((m) => ({ ...m, bandwidthHz: m.bandwidthHz * 12 })),
    'every other mode': ROOM.map((m, i) => ({ ...m, bandwidthHz: m.bandwidthHz * (i % 2 ? 6 : 1) })),
  };
  for (const [label, treated] of Object.entries(treatments)) {
    const svg = draw(treated, ROOM);
    const now = ys(svg, 'path-now');
    const ghost = ys(svg, 'path-ghost');
    assert.equal(now.length, ghost.length);
    const above = now.findIndex((y, i) => y < ghost[i]);
    assert.equal(above, -1, `${label}: treated above untreated at sample ${above}`);
    assert.ok(now.some((y, i) => y > ghost[i]), `${label}: the treatment changed nothing`);
  }
});

test('the untreated curve peaks on the 0 dB gridline', () => {
  const treated = ROOM.map((m) => ({ ...m, bandwidthHz: m.bandwidthHz * 4 }));
  for (const [label, untreated] of [
    ['a narrow-banded room', ROOM],
    ['a broad-banded room', ROOM.map((m) => ({ ...m, bandwidthHz: m.bandwidthHz * 3 }))],
  ]) {
    const svg = draw(treated, untreated);
    const zero = svg.querySelector('.zero');
    assert.ok(zero, 'no 0 dB gridline');
    // Path coordinates are written to two decimals.
    const off = Math.min(...ys(svg, 'path-ghost')) - Number(zero.getAttribute('y1'));
    assert.ok(Math.abs(off) <= 0.005, `${label}: highest point is ${off} px off 0 dB`);
  }
});

test('doubling an isolated mode\'s bandwidth lowers its peak by about 6 dB', () => {
  // On one of the chart's own log-spaced samples, so the peak is not missed
  // between two of them.
  const onSample = 20 * (FMAX / 20) ** (285 / 479);
  const svg = draw([mode(onSample, 4)], [mode(onSample, 2)]);
  const drop = (Math.min(...ys(svg, 'path-now')) - Math.min(...ys(svg, 'path-ghost')))
    / pxPerDb(svg);
  assert.ok(Math.abs(drop - 20 * Math.log10(2)) < 0.05, `peak fell ${drop} dB`);
});

test('with no modes the chart says so and draws no curve', () => {
  const svg = draw([], [], 30);
  const texts = svg.querySelectorAll('text').map((n) => n.textContent);
  assert.ok(texts.includes('No modes to plot below 30 Hz.'), texts.join(' | '));
  assert.equal(svg.querySelector('.path-now'), null);
  assert.equal(svg.querySelector('.path-ghost'), null);
});
