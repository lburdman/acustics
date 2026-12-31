// The first resonance kept by web/js/probe.js belongs to the current room or is
// absent.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { createFirstResonanceProbe } from '../../../web/js/probe.js';

const SMALL = { lx: 3, ly: 2.7, lz: 2.63 };
const BIG = { lx: 6, ly: 5, lz: 3 };

/** A probe whose requests are answered by hand, in any order. */
function setup() {
  const calls = [];
  const probe = createFirstResonanceProbe((payload, signal) => new Promise((resolve, reject) => {
    calls.push({
      payload, signal, reject,
      answer: (...freqs) => resolve({ modes: freqs.map((freqHz) => ({ freqHz })) }),
    });
  }));
  const ask = (room) => probe.probe({ room: { ...room }, fMaxHz: 200 });
  return { probe, calls, ask };
}

test('there is no value until the probe answers, then it is that room\'s', async () => {
  const { probe, calls, ask } = setup();
  assert.equal(probe.valueFor(SMALL), null);
  const done = ask(SMALL);
  assert.equal(probe.valueFor(SMALL), null);
  calls[0].answer(57.2, 63.5);
  assert.equal(await done, true);
  assert.equal(probe.valueFor({ ...SMALL }), 57.2);
});

test('the value is absent for any other room, along every dimension', async () => {
  const { probe, calls, ask } = setup();
  const done = ask(SMALL);
  calls[0].answer(57.2);
  await done;
  for (const axis of ['lx', 'ly', 'lz']) {
    assert.equal(probe.valueFor({ ...SMALL, [axis]: SMALL[axis] + 0.01 }), null, axis);
  }
});

test('a new room that yields no mode does not inherit the previous value', async () => {
  const { probe, calls, ask } = setup();
  let done = ask(SMALL);
  calls[0].answer(57.2);
  await done;
  done = ask(BIG);
  calls[1].answer();
  assert.equal(await done, false);
  assert.equal(probe.valueFor(BIG), null);
});

test('an older probe that resolves late does not overwrite a newer one', async () => {
  const { probe, calls, ask } = setup();
  const older = ask(SMALL);
  const newer = ask(BIG);
  assert.equal(calls[0].signal.aborted, true, 'the older request is cancelled');
  assert.equal(calls[1].signal.aborted, false);
  calls[1].answer(28.6);
  assert.equal(await newer, true);
  calls[0].answer(57.2);
  assert.equal(await older, false);
  assert.equal(probe.valueFor(BIG), 28.6);
  assert.equal(probe.valueFor(SMALL), null);
});

test('retargeting to another room cancels the probe in flight and drops its answer', async () => {
  const { probe, calls, ask } = setup();
  const done = ask(SMALL);
  probe.retarget(BIG);
  assert.equal(calls[0].signal.aborted, true);
  calls[0].answer(57.2);
  assert.equal(await done, false);
  assert.equal(probe.valueFor(SMALL), null);
  assert.equal(probe.valueFor(BIG), null);
});

test('retargeting to the same room keeps the value and the request', async () => {
  const { probe, calls, ask } = setup();
  let done = ask(SMALL);
  probe.retarget({ ...SMALL });
  assert.equal(calls[0].signal.aborted, false);
  calls[0].answer(57.2);
  await done;
  probe.retarget({ ...SMALL });
  assert.equal(probe.valueFor(SMALL), 57.2);

  // A lower ceiling finding nothing says nothing against what is known.
  done = ask(SMALL);
  calls[1].answer();
  assert.equal(await done, false);
  assert.equal(probe.valueFor(SMALL), 57.2);
});

test('retarget says whether the room changed', () => {
  const { probe } = setup();
  assert.equal(probe.retarget(SMALL), true);
  assert.equal(probe.retarget({ ...SMALL }), false);
  assert.equal(probe.retarget(BIG), true);
});

test('a failed probe is quiet and leaves no value', async () => {
  const { probe, calls, ask } = setup();
  const done = ask(SMALL);
  calls[0].reject(new Error('offline'));
  assert.equal(await done, false);
  assert.equal(probe.valueFor(SMALL), null);
});
