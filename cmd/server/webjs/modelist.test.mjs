// The mode list in web/js/readings.js shows the latest analysis, including when
// a new room keeps the same modes in the same order.

import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import { domBag, installDom } from './dom.mjs';

const document = installDom();
const { createReadings } = await import('../../../web/js/readings.js');

const INDICES = [[1, 0, 0], [0, 1, 0], [0, 0, 1], [1, 1, 0]];
const triple = ([nx, ny, nz]) => ({ nx, ny, nz });

/**
 * An analysis of four modes, always in the same index order. `overlaps` is a
 * list of [modeA, modeB, deltaPct] by position in that order.
 */
function analysis({ freqs, overlaps = [], bandwidthHz = 1, tauS = 0.1 }) {
  const modes = INDICES.map((n, i) => ({
    ...triple(n), freqHz: freqs[i], type: i === 3 ? 'TANGENTIAL' : 'AXIAL', energyWeight: 1,
  }));
  const bands = [1, 1, 1, 1, 1, 1];
  return {
    modes,
    modeDamping: modes.map((m) => ({ freqHz: m.freqHz, bandwidthHz, tauS, rt60S: 1, band: 1 })),
    overlaps: overlaps.map(([a, b, deltaPct]) => ({ a: triple(INDICES[a]), b: triple(INDICES[b]), deltaPct })),
    modeCounts: { total: 4, axial: 3, tangential: 1, oblique: 0 },
    fMaxHz: 90,
    schroederHz: 700,
    rt60: { sabine: bands, eyring: bands },
    rtMid: { sabine: 1, eyring: 1 },
    volumeM3: 21,
    totalAreaM2: 46,
    proportion: { ratios: [1, 1.1, 1.14], boltOk: false, bonelloOk: true },
    catalogVersion: 'test',
    speedOfSoundMps: 343,
  };
}

function setup() {
  const dom = domBag();
  const readings = createReadings(dom, { onSelectMode() {} });
  const render = (data, selected = 0) => readings.render(data, data, selected);
  const items = () => dom.modelist.children;
  const rows = () => dom.modelist.querySelectorAll('.mode-row');
  const column = (name) => rows().map((r) => r.querySelector(`.${name}`).textContent);
  // Sorted: the order of class names on an element means nothing.
  const classes = () => items().map((li) => li.className.split(' ').sort().join(' '));
  return { dom, readings, render, items, rows, column, classes };
}

const BEFORE = { freqs: [57.2, 63.5, 65.2, 85.5], overlaps: [[1, 2, 2.68]] };

describe('the mode list after a dimension change that keeps the mode order', () => {
  test('shows the new frequencies, in the text and the accessible name', () => {
    const { render, rows, column } = setup();
    render(analysis(BEFORE));
    render(analysis({ freqs: [49, 55.25, 61, 74], overlaps: BEFORE.overlaps }));
    assert.deepEqual(column('col-hz'), ['49.00', '55.25', '61.00', '74.00']);
    assert.deepEqual(rows().map((r) => r.getAttribute('aria-label')), [
      'Mode 1 0 0, 49.00 hertz, axial',
      'Mode 0 1 0, 55.25 hertz, axial',
      'Mode 0 0 1, 61.00 hertz, axial',
      'Mode 1 1 0, 74.00 hertz, tangential',
    ]);
  });

  test('moves the overlap bracket, its label and the note to the new pairs', () => {
    const { dom, render, classes, items } = setup();
    render(analysis(BEFORE));
    assert.deepEqual(classes(), ['', 'is-pair-top is-worst', 'is-pair-bottom is-worst', 'overlap-label', '']);
    assert.match(dom.overlapNote.textContent, /flagged 1 such pairs/);

    render(analysis({ freqs: [57, 58, 75, 77], overlaps: [[0, 1, 1.75], [2, 3, 2.67], [0, 2, 4]] }));
    assert.deepEqual(classes(), [
      'is-pair-top is-worst', 'is-pair-bottom is-worst', 'overlap-label', 'is-pair-top', 'is-pair-bottom',
    ]);
    assert.equal(items()[2].textContent, 'Δ 1.8% → one peak');
    assert.equal(dom.overlapNote.hidden, false);
    assert.match(dom.overlapNote.textContent, /flagged 3 such pairs/);
  });

  test('updates the Δ% label when only the size of the gap changes', () => {
    const { render, items } = setup();
    render(analysis(BEFORE));
    render(analysis({ freqs: BEFORE.freqs, overlaps: [[1, 2, 0.4]] }));
    assert.equal(items()[3].textContent, 'Δ 0.4% → one peak');
  });

  test('removes the bracket, the label and the note when nothing overlaps any more', () => {
    const { dom, render, classes } = setup();
    render(analysis(BEFORE));
    render(analysis({ freqs: [40, 55, 70, 90] }));
    assert.deepEqual(classes(), ['', '', '', '']);
    assert.equal(dom.overlapNote.hidden, true);
  });

  test('quotes the latest overlap count even when the drawn pairs are unchanged', () => {
    const { dom, render } = setup();
    render(analysis(BEFORE));
    render(analysis({ freqs: BEFORE.freqs, overlaps: [[1, 2, 2.68], [0, 2, 4.9]] }));
    assert.match(dom.overlapNote.textContent, /flagged 2 such pairs/);
  });

  test('keeps the rows, so focus and the pressed row survive', () => {
    const { render, rows } = setup();
    render(analysis(BEFORE), 2);
    const before = rows();
    before[2].focus();
    render(analysis({ freqs: [49, 55, 61, 74] }), 2);
    rows().forEach((row, i) => assert.equal(row, before[i]));
    assert.equal(document.activeElement, before[2]);
    assert.deepEqual(rows().map((r) => r.getAttribute('aria-pressed')), ['false', 'false', 'true', 'false']);
  });
});

test('a treatment-only change updates Δf and ring time without replacing the rows', () => {
  const { render, rows, column, items } = setup();
  render(analysis(BEFORE), 1);
  const before = items().slice();
  rows()[1].focus();
  render(analysis({ ...BEFORE, bandwidthHz: 3.5, tauS: 0.042 }), 1);
  assert.deepEqual(column('col-df'), ['3.50', '3.50', '3.50', '3.50']);
  assert.deepEqual(column('col-ring'), ['42', '42', '42', '42']);
  assert.equal(document.activeElement, rows()[1]);
  // The overlap label carries no state, so only the rows' own items must survive.
  const rowItems = (list) => list.filter((li) => li.className !== 'overlap-label');
  rowItems(items()).forEach((li, i) => assert.equal(li, rowItems(before)[i]));
});

test('rows rebuilt for a new mode order carry the current selection', () => {
  const { readings, render, rows } = setup();
  render(analysis(BEFORE), 0);
  readings.setSelected(3);
  const swapped = analysis(BEFORE);
  swapped.modes.reverse();
  swapped.modeDamping.reverse();
  render(swapped, 3);
  assert.deepEqual(rows().map((r) => r.getAttribute('aria-pressed')), ['false', 'false', 'false', 'true']);
});
