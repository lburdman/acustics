// A phonoabsorbent's Width and Height inputs in web/js/rail.js follow the model
// when the room shrinks the panel, without typing over the user.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { domBag, installDom } from './dom.mjs';
import { emptyState, panel } from './helpers.mjs';
import { derivedSurfaces } from '../../../web/js/state.js';

const document = installDom();
const { createRail } = await import('../../../web/js/rail.js');

/** A rail showing one 2.5 × 2 m panel on wall A. */
function setup() {
  const state = emptyState();
  const p = panel({ widthM: 2.5, heightM: 2 });
  state.objects.push(p);
  const dom = domBag();
  const rail = createRail(dom, { state, onChange() {}, onStructureChange() {} });
  const render = () => rail.render(derivedSurfaces(state));
  render();
  const input = (axis) => dom.surfaces.querySelector(`#abs-${p.id}-${axis}`);
  return { state, p, render, input };
}

test('the size inputs show what a shrunken room left of the panel', () => {
  const { state, p, render, input } = setup();
  const [width, height] = [input('u'), input('v')];
  assert.deepEqual([width.value, height.value], ['2.50', '2.00']);

  state.room.lx = 1.5;
  state.room.lz = 1.25;
  render();
  assert.deepEqual([p.widthM, p.heightM], [1.5, 1.25], 'the model clamped the panel');
  assert.equal(input('u'), width, 'the input is updated, not replaced');
  assert.deepEqual([width.value, height.value], ['1.50', '1.25']);
});

test('the input being typed into is left alone, and the other is not', () => {
  for (const [focused, other, typed, want] of [['u', 'v', '2.', '1.25'], ['v', 'u', '1.', '1.50']]) {
    const { state, render, input } = setup();
    input(focused).focus();
    input(focused).value = typed;
    state.room.lx = 1.5;
    state.room.lz = 1.25;
    render();
    assert.equal(input(focused).value, typed);
    assert.equal(input(other).value, want);
    assert.equal(document.activeElement, input(focused));

    // Committing snaps it to what the model took.
    input(focused).listeners.change[0]({ target: input(focused) });
    assert.equal(input(focused).value, focused === 'u' ? '1.50' : '1.25');
  }
});
