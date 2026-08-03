// Wiring. Every control recomputes automatically, debounced 350 ms, cancelling
// any in-flight request — the page's whole argument is cause and effect, so
// there is no Analyse button to press.

import * as api from './api.js';
import { createStage, fieldAt } from './stage.js';
import { createCurve } from './curve.js';
import { createRail } from './rail.js';
import { createReadings } from './readings.js';
import { initialState, derivedSurfaces, analyzePayload } from './state.js';
import { fixed, ms, clock, modeIndex, modeType } from './format.js';

const DEBOUNCE_MS = 350;
const $ = (id) => document.getElementById(id);

const dom = {
  statusChip: $('status-chip'),
  canvas: $('stage-canvas'),
  stageFrame: document.querySelector('.stage-frame'),
  stageFallback: $('stage-fallback'),
  stageError: $('stage-error'),
  stageErrorTitle: $('stage-error-title'),
  stageErrorBody: $('stage-error-body'),
  stageErrorRetry: $('stage-error-retry'),
  readoutMode: $('readout-mode'),
  readoutDamping: $('readout-damping'),
  btnPlay: $('btn-play'),
  btnStrike: $('btn-strike'),
  btnResetView: $('btn-reset-view'),
  decayRuler: $('decay-ruler'),
  decayRulerSvg: $('decay-ruler-svg'),
  decayRulerCaption: $('decay-ruler-caption'),

  inLx: $('in-lx'), inLy: $('in-ly'), inLz: $('in-lz'), inFmax: $('in-fmax'),
  rngLx: $('rng-lx'), rngLy: $('rng-ly'), rngLz: $('rng-lz'),
  dimensionError: $('dimension-error'),
  objectsEmpty: $('objects-empty'),
  btnAddDoor: $('btn-add-door'),
  btnAddWindow: $('btn-add-window'),
  btnAddPhonoabsorbent: $('btn-add-phonoabsorbent'),
  apertureError: $('aperture-error'),
  absorptionEyebrow: $('absorption-eyebrow'),
  surfaces: $('surfaces'),
  catalogError: $('catalog-error'),
  catalogErrorBody: $('catalog-error-body'),
  btnCatalogRetry: $('btn-catalog-retry'),
  assignmentError: $('assignment-error'),

  modalEyebrow: $('modal-eyebrow'),
  census: $('census'),
  modelist: $('modelist'),
  modelistEmpty: $('modelist-empty'),
  overlapNote: $('overlap-note'),
  bandFootnote: $('band-footnote'),
  modalError: $('modal-error'),
  curve: $('curve'),
  ghostKey: $('ghost-key'),
  ghostKeyText: $('ghost-key-text'),

  schroeder: $('schroeder'),
  schroederValue: $('schroeder-value'),
  schroederTreated: $('schroeder-treated'),

  statsEyebrow: $('stats-eyebrow'),
  statsError: $('stats-error'),
  rtMidSabine: $('rtmid-sabine'),
  rtMidEyring: $('rtmid-eyring'),
  volume: $('volume'),
  area: $('area'),
  bandHead: $('bandtable-head'),
  bandBody: $('bandtable-body'),
  proportion: $('proportion'),
  zoneModal: $('zone-modal'),
  zoneStats: $('zone-stats'),
  footer: $('footer'),
};

const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
const isReduced = () => reduceMotion.matches;

const state = initialState();
let catalog = null;
let current = null;      // the latest analysis
let untreated = null;    // the baseline: the same shell on its default finishes
let coincident = false;  // true when the two payloads are byte-for-byte the same
let inFlight = null;     // AbortController
let debounceHandle = 0;
let devAssertionDone = false;
let firstResonanceHz = null;

const stage = createStage(dom.canvas, {
  onError: () => {
    dom.canvas.hidden = true;
    dom.stageFallback.hidden = false;
  },
});

const curve = createCurve(dom.curve, { reducedMotion: isReduced });

const readings = createReadings(dom, {
  onSelectMode: (index, keepFocus) => {
    state.selectedIndex = index;
    readings.setSelected(index);
    readings.scrollRowIntoView(index);
    if (keepFocus) readings.focusRow(index);
    applyMode();
  },
});

const rail = createRail(dom, {
  state,
  onChange: () => schedule(),
  onStructureChange: () => { renderRail(); schedule(); },
});

// ── Error surfaces ─────────────────────────────────────────────────────────

const ERROR_FIELDS = {
  INVALID_DIMENSION: dom.dimensionError,
  INVALID_FMAX: dom.dimensionError,
  ANALYSIS_TOO_LARGE: dom.dimensionError,
  APERTURE_EXCEEDS_WALL: dom.apertureError,
  APERTURE_OVERLAP: dom.apertureError,
  INVALID_APERTURE: dom.apertureError,
  UNKNOWN_MATERIAL: dom.assignmentError,
  UNKNOWN_SURFACE: dom.assignmentError,
  SURFACE_OVERFLOW: dom.assignmentError,
  INVALID_ASSIGNMENT: dom.assignmentError,
  NO_ABSORPTION: dom.statsError,
};

const ALL_ERROR_CARDS = [
  dom.dimensionError, dom.apertureError, dom.assignmentError,
  dom.modalError, dom.statsError, dom.stageError,
];

function clearErrors() {
  for (const card of ALL_ERROR_CARDS) card.hidden = true;
  readings.setStale(false);
}

/**
 * The body of every error card is the API's own message: it already names the
 * offending surface, material or dimension. Never "Oops", never an apology.
 */
function friendlyMessage(err) {
  const d = err.detail || {};
  switch (err.code) {
    case 'APERTURE_OVERLAP':
      return `Two openings overlap on Wall ${String(d.wall || '').slice(-1)}. `
        + `Two openings can't occupy the same part of a wall. ${err.message}`;
    case 'APERTURE_EXCEEDS_WALL':
      if (d.dimension === 'offsetM' || d.dimension === 'sillM') {
        return `This opening runs past the edge of Wall ${String(d.wall || '').slice(-1)}. `
          + `Slide it back or make it smaller. ${err.message}`;
      }
      return err.message;
    case 'INVALID_DIMENSION':
      return 'A room dimension must be greater than zero. Enter a length in metres.';
    // The core's own message already names what it enumerated, the count and
    // the limit, and says to lower the ceiling. Adding to it only repeats it.
    case 'ANALYSIS_TOO_LARGE':
      return err.message;
    case 'NO_ABSORPTION':
      return 'Every surface in this room absorbs nothing at 125 Hz, so there is no '
        + 'decay time to compute. Give at least one surface a material.';
    default:
      return err.message;
  }
}

function showError(err) {
  const card = ERROR_FIELDS[err.code] || dom.modalError;
  card.replaceChildren();
  const title = document.createElement('h3');
  title.textContent = "Can't compute this room";
  const body = document.createElement('p');
  body.textContent = friendlyMessage(err);
  const retry = document.createElement('button');
  retry.type = 'button';
  retry.className = 'text-button';
  retry.textContent = 'Try again';
  retry.addEventListener('click', () => run());
  card.append(title, body, retry);
  card.hidden = false;

  // The stage keeps its shell and its last field, with a card over the lower
  // third saying why the picture no longer matches the controls.
  dom.stageErrorTitle.textContent = "Can't compute this room";
  dom.stageErrorBody.textContent = card === dom.modalError
    ? friendlyMessage(err)
    : 'See the message beside the control that caused it.';
  dom.stageError.hidden = false;

  // The readings on the page describe the previous run, not this one. They are
  // visibly invalidated rather than left sitting under a red card looking live.
  readings.setStale(true);
  setStatus('failed');
}

// ── Status chip ────────────────────────────────────────────────────────────

function setStatus(kind) {
  dom.statusChip.classList.toggle('is-computing', kind === 'computing');
  dom.statusChip.classList.toggle('is-failed', kind === 'failed');
  if (kind === 'computing') {
    dom.statusChip.textContent = 'Computing…';
  } else if (kind === 'failed') {
    dom.statusChip.textContent = "Couldn't compute — see below";
  } else if (current) {
    dom.statusChip.textContent =
      `catalog ${current.catalogVersion} · c ${fixed(current.speedOfSoundMps, 1)} m/s · updated ${clock()}`;
  }
}

// ── The analysis pair ──────────────────────────────────────────────────────

/**
 * The baseline every comparison on this page is against: the same shell, the
 * same openings in the same positions, the same modal ceiling, every surface on
 * its server-side default finish and every phonoabsorbent gone. Apertures are
 * never stripped — a baseline without the doors would be a different room, and
 * the ghost would then be measuring the wrong thing.
 */
function baselinePayload(state, areas) {
  return analyzePayload(state, areas, { untreated: true });
}

/**
 * Whether the two payloads describe the same request. Both are built by
 * analyzePayload, so their keys are emitted in the same order and a string
 * comparison is a deep comparison. This is the only thing the second request is
 * ever skipped on: skipping it because "nothing looks treated" is what used to
 * alias the ghost onto the live curve and draw it invisibly underneath.
 */
function samePayload(a, b) {
  return JSON.stringify(a) === JSON.stringify(b);
}

function schedule() {
  window.clearTimeout(debounceHandle);
  debounceHandle = window.setTimeout(run, DEBOUNCE_MS);
}

async function run() {
  if (inFlight) inFlight.abort();
  const controller = new AbortController();
  inFlight = controller;

  setStatus('computing');
  dom.stageFrame.classList.add('is-loading');
  curve.setLoading(true);

  const areas = derivedSurfaces(state);
  rail.pruneAssignments(areas);

  const payload = analyzePayload(state, areas, {});
  const basePayload = baselinePayload(state, areas);
  // When the request is already the baseline the two answers are the same
  // answer, so the second call is skipped and the curves genuinely coincide.
  // The legend says so rather than implying a comparison that is not there.
  const same = samePayload(payload, basePayload);

  try {
    // Two requests in parallel. The baseline run is what supplies the ghost
    // curve and the "was 723 Hz untreated" value; /api/compare cannot, because
    // its response is a table of reverberation times and carries neither
    // modeDamping nor schroederHz.
    const [a, b] = await Promise.all([
      api.analyze(payload, controller.signal),
      same ? Promise.resolve(null) : api.analyze(basePayload, controller.signal),
    ]);
    if (controller.signal.aborted) return;

    current = a;
    untreated = same ? a : b;
    coincident = same;
    clearErrors();
    afterAnalysis();
  } catch (err) {
    if (err && err.name === 'AbortError') return;
    if (err instanceof api.ApiError) showError(err);
    else showError(new api.ApiError('UNKNOWN', String(err && err.message ? err.message : err)));
  } finally {
    if (inFlight === controller) inFlight = null;
    dom.stageFrame.classList.remove('is-loading');
    curve.setLoading(false);
  }
}

function afterAnalysis() {
  // modeDamping is parallel to modes and echoes freqHz so the pairing can be
  // checked rather than assumed.
  assertDampingPairing(current);

  if (state.selectedIndex >= (current.modes || []).length) state.selectedIndex = 0;

  readings.render(current, untreated, state.selectedIndex);
  // The ghost is always handed over and always drawn. It is never left
  // undefined for the curve to substitute the live series for.
  curve.update({
    modes: current.modes,
    damping: current.modeDamping,
    ghostModes: untreated.modes,
    ghostDamping: untreated.modeDamping,
    fMaxHz: current.fMaxHz,
    schroederHz: current.schroederHz,
  });
  updateGhostKey();

  // Areas come from the response once it exists: they are what the core
  // actually computed, not what the client re-derived.
  renderRail(current.surfaces);
  applyMode({ reframe: false });
  setStatus('idle');

  if (!(current.modes || []).length) probeFirstResonance();
  runDevFieldAssertion();
}

/**
 * The curve legend says which of three things the chart is actually showing.
 *
 *   nothing drawn  the ceiling is below the room's first mode, so the curve
 *                  early-returns with a message and there is no key to give
 *   coincident     the request is already the baseline, so the two curves are
 *                  the same curve — stated plainly, not dressed as a comparison
 *   otherwise      a real comparison, which is the line this page is for
 */
function updateGhostKey() {
  const drawn = !!(current && (current.modes || []).length);
  dom.ghostKey.hidden = !drawn;
  if (!drawn) return;
  dom.ghostKeyText.textContent = coincident
    ? 'Nothing is applied yet, so the untreated room and this one are the same '
      + 'curve — the grey line is exactly under the black one.'
    : 'Untreated, for comparison.';
}

function assertDampingPairing(data) {
  const modes = data.modes || [];
  const damping = data.modeDamping || [];
  if (modes.length !== damping.length) {
    console.error('modeDamping is not parallel to modes', modes.length, damping.length);
    return;
  }
  for (let i = 0; i < modes.length; i++) {
    if (Math.abs(modes[i].freqHz - damping[i].freqHz) > 1e-9) {
      console.error('modeDamping[%d] does not describe modes[%d]', i, i);
      return;
    }
  }
}

function renderRail(serverSurfaces) {
  const areas = derivedSurfaces(state);
  if (serverSurfaces) {
    for (const s of serverSurfaces) {
      if (areas[s.surface]) {
        areas[s.surface].areaM2 = s.areaM2;
        areas[s.surface].exists = s.areaM2 > 0;
      }
    }
  }
  rail.render(areas);
}

// ── The selected mode ──────────────────────────────────────────────────────

function partnerOf(index) {
  if (!current) return null;
  const modes = current.modes || [];
  const m = modes[index];
  if (!m) return null;
  const key = (x) => `${x.nx},${x.ny},${x.nz}`;
  for (const o of current.overlaps || []) {
    if (key(o.a) === key(m)) return o.b;
    if (key(o.b) === key(m)) return o.a;
  }
  return null;
}

function applyMode({ reframe = false } = {}) {
  if (!current || !stage) return;
  const modes = current.modes || [];
  const mode = modes[state.selectedIndex] || null;
  const damping = (current.modeDamping || [])[state.selectedIndex] || null;

  stage.setScene({
    room: state.room,
    placements: current.placements || [],
    mode,
    tauS: damping ? damping.tauS : null,
    partner: mode ? partnerOf(state.selectedIndex) : null,
    reframe,
  });

  if (!mode) {
    dom.readoutMode.textContent = firstResonanceHz
      ? `No modes below ${fixed(current.fMaxHz, 0)} Hz. Raise the modal ceiling to see this room's first resonance at ${fixed(firstResonanceHz, 2)} Hz.`
      : `No modes below ${fixed(current.fMaxHz, 0)} Hz. Raise the modal ceiling.`;
    dom.readoutDamping.textContent = '';
    dom.canvas.setAttribute('aria-label',
      `Room ${fixed(state.room.lx, 2)} by ${fixed(state.room.ly, 2)} by ${fixed(state.room.lz, 2)} metres, `
      + 'with no modes below the current ceiling and therefore no lattice.');
    dom.decayRuler.hidden = true;
    return;
  }

  const dagger = damping && damping.outOfBandRange ? ' †' : '';
  dom.readoutMode.textContent =
    `MODE ${modeIndex(mode)} · ${fixed(mode.freqHz, 2)} Hz · ${modeType(mode)}`;
  dom.readoutDamping.textContent = damping
    ? `Rings for ${fixed(damping.rt60S, 2)} s · τ ${ms(damping.tauS)} ms · Δf ${fixed(damping.bandwidthHz, 2)} Hz${dagger}`
    : '';

  dom.canvas.setAttribute('aria-label',
    `Room ${fixed(state.room.lx, 2)} by ${fixed(state.room.ly, 2)} by ${fixed(state.room.lz, 2)} metres. `
    + `Mode ${modeIndex(mode)} at ${fixed(mode.freqHz, 2)} hertz, ${modeType(mode)}. `
    + (damping
      ? `Pressure decaying with a reverberation time of ${fixed(damping.rt60S, 2)} seconds.`
      : ''));

  drawDecayRuler(mode, damping);
}

/**
 * Under reduced motion the lattice holds one static frame, so the decay it
 * would have shown is drawn instead: the pressure envelope for this mode, with
 * the untreated room's ghosted behind it.
 */
function drawDecayRuler(mode, damping) {
  if (!isReduced() || !damping) { dom.decayRuler.hidden = true; return; }
  dom.decayRuler.hidden = false;

  // The baseline's damping for this same mode, or nothing. It is never the live
  // damping standing in for itself: a ghost aliased onto the live curve draws
  // an invisible line and reads as "no difference" when there may be one.
  const untreatedDamping = (untreated.modeDamping || [])[state.selectedIndex] || null;
  const span = Math.max(damping.rt60S, untreatedDamping ? untreatedDamping.rt60S : 0, 1e-3);
  const W = 200;
  const H = 44;

  // Pressure, not energy: the envelope is e^(−t/2τ) (ADR 0017).
  const pathFor = (tau) => {
    let d = '';
    for (let i = 0; i <= 60; i++) {
      const t = (span * i) / 60;
      const x = (W * i) / 60;
      const y = H - 2 - (H - 4) * Math.exp(-t / (2 * tau));
      d += `${i === 0 ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)} `;
    }
    return d.trim();
  };

  const ns = 'http://www.w3.org/2000/svg';
  const svg = dom.decayRulerSvg;
  svg.replaceChildren();
  if (untreatedDamping) {
    const ghost = document.createElementNS(ns, 'path');
    ghost.setAttribute('d', pathFor(untreatedDamping.tauS));
    ghost.setAttribute('fill', 'none');
    ghost.setAttribute('stroke', 'rgba(23,29,30,.24)');
    svg.appendChild(ghost);
  }
  const now = document.createElementNS(ns, 'path');
  now.setAttribute('d', pathFor(damping.tauS));
  now.setAttribute('fill', 'none');
  now.setAttribute('stroke', '#171D1E');
  now.setAttribute('stroke-width', '1.5');
  svg.appendChild(now);

  const tail = !untreatedDamping ? ''
    : coincident
      ? ' · untreated: the same room'
      : ` · untreated ${fixed(untreatedDamping.rt60S, 2)} s`;
  dom.decayRulerCaption.textContent =
    `Rings ${fixed(damping.rt60S, 2)} s at ${fixed(mode.freqHz, 2)} Hz — `
    + `${Math.round(mode.freqHz * damping.rt60S)} cycles to silence${tail}`;
}

/**
 * When the ceiling is below the room's first mode there is nothing to select.
 * The first resonance is asked of the core rather than derived here.
 */
async function probeFirstResonance() {
  try {
    const areas = derivedSurfaces(state);
    const probe = analyzePayload(state, areas, { untreated: true });
    probe.fMaxHz = Math.min(20000, Math.max(200, state.fMaxHz * 6));
    const res = await api.analyze(probe);
    if (res.modes && res.modes.length) {
      firstResonanceHz = res.modes[0].freqHz;
      applyMode();
    }
  } catch {
    // A failed probe just leaves the shorter sentence in place.
  }
}

/**
 * Development-time check that the field evaluated in the browser is the field
 * the core computes. If it ever fails, the client is wrong and the server is
 * right (§4.3).
 */
async function runDevFieldAssertion() {
  if (devAssertionDone) return;
  const local = ['localhost', '127.0.0.1', '::1', ''].includes(location.hostname);
  if (!local || !current || !(current.modes || []).length) return;
  devAssertionDone = true;

  const mode = current.modes[0];
  const { lx, ly, lz } = state.room;
  try {
    const res = await api.modeField({
      lx, ly, lz, nx: mode.nx, ny: mode.ny, nz: mode.nz,
      plane: lz / 2, gridW: 64, gridH: 64,
    });
    let worst = 0;
    for (let yi = 0; yi < res.gridH; yi++) {
      const y = (ly * yi) / (res.gridH - 1);
      for (let xi = 0; xi < res.gridW; xi++) {
        const x = (lx * xi) / (res.gridW - 1);
        worst = Math.max(worst, Math.abs(res.values[yi][xi] - fieldAt(state.room, mode, x, y, lz / 2)));
      }
    }
    const verdict = worst < 1e-12 ? 'matches' : 'DOES NOT MATCH';
    console.info(
      `[dev] client field ${verdict} /api/mode-field for mode ${modeIndex(mode)}; max |Δ| = ${worst.toExponential(2)}`);
  } catch {
    // The assertion is a development aid; its absence must not break the page.
  }
}

// ── Stage controls ─────────────────────────────────────────────────────────

function syncPlayButton() {
  if (!stage) return;
  // The label names the action the button performs, which is what a screen
  // reader announces; an aria-pressed toggle on top of that would say the
  // opposite of the label half the time.
  dom.btnPlay.textContent = isReduced() ? 'Play once' : (stage.isPlaying() ? 'Pause' : 'Play');
}

dom.btnPlay.addEventListener('click', () => {
  if (!stage) return;
  // A Pause control is always present regardless of motion preference; under
  // reduced motion it becomes Play once, because user-initiated motion is
  // allowed where ambient motion is not.
  if (isReduced()) stage.playOnce();
  else stage.setPlaying(!stage.isPlaying());
  syncPlayButton();
});
dom.btnStrike.addEventListener('click', () => stage && stage.strike());
dom.btnResetView.addEventListener('click', () => stage && stage.resetView());
dom.stageErrorRetry.addEventListener('click', () => run());

reduceMotion.addEventListener('change', () => {
  if (stage) stage.setReducedMotion(isReduced());
  syncPlayButton();
  applyMode();
});

// ── Boot ───────────────────────────────────────────────────────────────────

async function loadCatalog() {
  try {
    catalog = await api.materials();
    rail.setCatalog(catalog, false);
  } catch (err) {
    // Dimensions, modes and the lattice still work: geometry does not depend on
    // the catalog.
    catalog = null;
    dom.catalogErrorBody.textContent = err.message;
    rail.setCatalog(null, true);
  }
  renderRail();
}

dom.btnCatalogRetry.addEventListener('click', () => { loadCatalog(); });

async function boot() {
  if (stage) stage.setReducedMotion(isReduced());
  syncPlayButton();
  rail.syncDimensionInputs();
  renderRail();
  await loadCatalog();
  await run();
}

boot();
