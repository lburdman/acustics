// Wiring. Every control recomputes automatically, debounced 350 ms, cancelling
// any in-flight request — the page's whole argument is cause and effect, so
// there is no Analyse button to press.

import * as api from './api.js';
import { createStage, fieldAt, absorptionIntegral } from './stage.js';
import { createCurve } from './curve.js';
import { createRail } from './rail.js';
import { createReadings } from './readings.js';
import { createFirstResonanceProbe } from './probe.js';
import {
  initialState, derivedSurfaces, analyzePayload,
  HOSTABLE_SURFACES, DEFAULT_MATERIAL, APERTURE_OPEN,
  objectFraction, openFraction, clamp01,
} from './state.js';
import { fixed, ms, clock, bandLabel, modeIndex, modeType } from './format.js';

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
  btnViewPrev: $('btn-view-prev'),
  btnViewNext: $('btn-view-next'),
  viewName: $('view-name'),
  viewTicks: $('view-ticks'),
  viewNote: $('view-note'),
  viewStatus: $('view-status'),
  scrub: $('scrub'),
  scrubRange: $('scrub-range'),
  scrubReadout: $('scrub-readout'),
  legendPressure: $('legend-pressure'),
  legendNote: $('legend-note'),
  legendAbsorption: $('legend-absorption'),
  legendAbsorptionNote: $('legend-absorption-note'),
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
  objectPicker: $('object-picker'),
  objectsNotice: $('objects-notice'),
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
let devAbsorptionDone = false;
const firstResonance = createFirstResonanceProbe(api.analyze);

const stage = createStage(dom.canvas, {
  onError: () => {
    dom.canvas.hidden = true;
    dom.stageFallback.hidden = false;
  },
  // Only the labels. Nothing is rebuilt for a view change — the still views draw
  // geometry the scene already carries — and calling applyMode here would recur
  // through setScene, which strikes, which restores the Room view.
  onViewChange: () => syncView(),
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
  // Every change to the room comes through here. A resonance quoted for the old
  // dimensions is withdrawn now, not when the new analysis answers.
  if (firstResonance.retarget(state.room) && current && !(current.modes || []).length) {
    writeNoModesReadout();
  }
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
  if (!devAbsorptionDone && catalog) { devAbsorptionDone = true; runDevAbsorptionCheck(); }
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

/**
 * The phonoabsorbents the stage draws: a rectangle on a host surface, in that
 * surface's own (u, v) frame. Size and position are handed over unchanged, so
 * the panel in the room is the panel in the rail and the area it covers is the
 * same w · h the assignment patch charges absorption for — no re-derivation
 * against a host area that the client and the core might round differently.
 *
 * A panel the surface has no room for claims nothing and is not drawn.
 */
function absorberPatches() {
  const out = [];
  for (const o of state.objects) {
    if (o.category !== 'phonoabsorbent' || o.unplaced) continue;
    if (!(o.widthM > 0 && o.heightM > 0)) continue;
    out.push({
      id: o.id, surface: o.hostSurface,
      widthM: o.widthM, heightM: o.heightM,
      offsetM: o.offsetM, sillM: o.sillM,
      areaM2: o.widthM * o.heightM,
    });
  }
  return out;
}

/** One material's absorption coefficient in one octave band, or null. */
function alphaOf(materialId, band) {
  if (!catalog || !materialId) return null;
  const m = (catalog.materials || []).find((x) => x.id === materialId);
  const a = m && Array.isArray(m.alpha) ? m.alpha[band] : null;
  return Number.isFinite(a) ? a : null;
}

/**
 * The α map the Absorption view shades: for every hostable surface, the
 * coefficient of its bare finish plus one rectangle per thing laid over it, all
 * in that surface's own (u, v) frame.
 *
 * THE BAND IS NOT DERIVED HERE. `band` is modeDamping[i].band, straight off the
 * wire — the core has already decided which octave contains this mode's
 * frequency, and re-deciding it in the browser is exactly how a client and a
 * server come to disagree about a boundary case. The same index addresses
 * catalog.bandsHz and every material's alpha[].
 *
 * Three kinds of area, and one rule each:
 *
 *   the bare surface   `coverage` is a fraction with no rectangle: the model
 *                      says how much of a wall carries the chosen finish and
 *                      never where, and the core's remainder hands what is left
 *                      to the surface default. So the bare region gets the
 *                      area-weighted blend of the two. Inventing a position for
 *                      it would be drawing a decision nobody made.
 *   a phonoabsorbent   its own material, or the surface default when it is
 *                      untyped — which is precisely what the core's remainder
 *                      gives that same area.
 *   an opening         the blend of its leaf and free space, weighted by how far
 *                      it is open. A shut door is its leaf; a fully open one is
 *                      α = 1.0 in every band by definition (ADR 0020) and is the
 *                      brightest thing this view can draw.
 */
function absorptionScene(band) {
  if (!catalog || !Number.isInteger(band)) return null;
  const areas = derivedSurfaces(state);
  const surfaces = {};

  for (const surface of HOSTABLE_SURFACES) {
    const fallback = alphaOf(DEFAULT_MATERIAL[surface], band) ?? 0;
    const base = state.assignments[surface];
    const chosen = base && base.materialId ? alphaOf(base.materialId, band) : null;
    const free = Math.max(0, 1 - objectFraction(state, areas, surface));
    const cov = base ? Math.min(clamp01(base.coverage ?? 1), free) : 0;
    const alpha = chosen === null || free <= 0
      ? fallback
      : (cov * chosen + (free - cov) * fallback) / free;
    surfaces[surface] = { alpha, patches: [] };
  }

  for (const o of state.objects) {
    if (!(o.widthM > 0 && o.heightM > 0)) continue;
    const rect = {
      offsetM: o.offsetM, sillM: o.sillM, widthM: o.widthM, heightM: o.heightM,
    };
    if (o.category === 'phonoabsorbent') {
      if (o.unplaced) continue;
      const host = surfaces[o.hostSurface];
      if (!host) continue;
      const alpha = (o.type ? alphaOf(o.type, band) : null)
        ?? alphaOf(DEFAULT_MATERIAL[o.hostSurface], band) ?? 0;
      host.patches.push({ ...rect, alpha });
      continue;
    }
    const host = surfaces[o.onWall];
    if (!host) continue;
    const leaf = (o.type ? alphaOf(o.type, band) : null)
      ?? alphaOf(DEFAULT_MATERIAL[o.hostSurface], band) ?? 0;
    const open = openFraction(o);
    const openAlpha = alphaOf(APERTURE_OPEN, band) ?? 1;
    host.patches.push({ ...rect, alpha: open * openAlpha + (1 - open) * leaf });
  }

  const bandsHz = catalog.bandsHz || [];
  return { band, bandHz: bandsHz[band] ?? null, surfaces };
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
    absorbers: absorberPatches(),
    reframe,
    // The two extra views. Both are computed entirely client-side from data the
    // page already holds: the α map from the catalog and the model, the sum from
    // every mode's frequency, weight and τ as the core returned them.
    absorption: damping ? absorptionScene(damping.band) : null,
    modes,
    damping: current.modeDamping || [],
  });

  if (!mode) {
    writeNoModesReadout();
    dom.readoutDamping.textContent = '';
    canvasLabel =
      `Room ${fixed(state.room.lx, 2)} by ${fixed(state.room.ly, 2)} by ${fixed(state.room.lz, 2)} metres, `
      + 'with no modes below the current ceiling and therefore no lattice.';
    syncView();
    dom.decayRuler.hidden = true;
    return;
  }

  const dagger = damping && damping.outOfBandRange ? ' †' : '';
  dom.readoutMode.textContent =
    `MODE ${modeIndex(mode)} · ${fixed(mode.freqHz, 2)} Hz · ${modeType(mode)}`;
  dom.readoutDamping.textContent = damping
    ? `Rings for ${fixed(damping.rt60S, 2)} s · τ ${ms(damping.tauS)} ms · Δf ${fixed(damping.bandwidthHz, 2)} Hz${dagger}`
    : '';

  canvasLabel =
    `Room ${fixed(state.room.lx, 2)} by ${fixed(state.room.ly, 2)} by ${fixed(state.room.lz, 2)} metres. `
    + `Mode ${modeIndex(mode)} at ${fixed(mode.freqHz, 2)} hertz, ${modeType(mode)}. `
    + (damping
      ? `Pressure decaying with a reverberation time of ${fixed(damping.rt60S, 2)} seconds.`
      : '');
  syncView();

  drawDecayRuler(mode, damping);
}

/** The readout when the current analysis has no mode under its ceiling. */
function writeNoModesReadout() {
  const firstResonanceHz = firstResonance.valueFor(state.room);
  dom.readoutMode.textContent = firstResonanceHz
    ? `No modes below ${fixed(current.fMaxHz, 0)} Hz. Raise the modal ceiling to see this room's first resonance at ${fixed(firstResonanceHz, 2)} Hz.`
    : `No modes below ${fixed(current.fMaxHz, 0)} Hz. Raise the modal ceiling.`;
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
    // The count is the room's own, in room time: the stage plays the decay
    // slowed down and stops at the point the lattice goes dark, so it never
    // shows all of these rings. Saying "in the room" keeps the number from
    // reading as a caption of the animation.
    + `${Math.round(mode.freqHz * damping.rt60S)} cycles in the room before silence${tail}`;
}

/**
 * When the ceiling is below the room's first mode there is nothing to select.
 * The first resonance is asked of the core rather than derived here.
 */
async function probeFirstResonance() {
  const areas = derivedSurfaces(state);
  const payload = analyzePayload(state, areas, { untreated: true });
  payload.fMaxHz = Math.min(20000, Math.max(200, state.fMaxHz * 6));
  if (await firstResonance.probe(payload)) applyMode();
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

/**
 * Development-time check on the Absorption view's arithmetic. The view draws an
 * integrand; this integrates it and holds the result against the core.
 *
 * For each of the first modes it reports
 *
 *   ∫_S α|ψ|² dS   the midpoint-rule sum over exactly the texels drawn
 *   ∫_V |ψ|² dV    V / 2^(non-zero indices), exact for a rigid box
 *   δₙ             (c/16)·S/V, in reciprocal seconds
 *   δₙ / Δf        against modeDamping[].bandwidthHz
 *
 * The last column is NOT expected to be constant. The core computes damping per
 * mode from position when an assignment carries `position` (ADR 0021), but this
 * page sends none, so for its requests Δf is the band figure — 2.2/RT60 from the
 * Eyring value of the octave band (ADR 0017). That knows the band's total
 * absorption and nothing about where it sits, while this integral is
 * position-dependent by construction, so the ratio moves with the mode's type and
 * placement. For scale: a δ and a Δf describing the same decay stand in the
 * ratio 3·ln(10)/2.2 ≈ π.
 */
function runDevAbsorptionCheck() {
  const local = ['localhost', '127.0.0.1', '::1', ''].includes(location.hostname);
  if (!local || !current || !catalog || !(current.modes || []).length) return;
  const damping = current.modeDamping || [];
  const rows = [];
  for (let i = 0; i < current.modes.length && rows.length < 16; i++) {
    const mode = current.modes[i];
    const d = damping[i];
    if (!d) continue;
    const scene = absorptionScene(d.band);
    if (!scene) continue;
    const r = absorptionIntegral(state.room, mode, scene, current.speedOfSoundMps);
    if (!r) continue;
    rows.push({
      mode: modeIndex(mode),
      'f (Hz)': Number(mode.freqHz.toFixed(2)),
      band: d.bandHz,
      'S = ∫αψ²dS (m²)': Number(r.surfaceIntegral.toFixed(5)),
      'V = ∫ψ²dV (m³)': Number(r.volumeIntegral.toFixed(5)),
      'S/V (1/m)': Number((r.surfaceIntegral / r.volumeIntegral).toFixed(5)),
      'δ (1/s)': Number(r.deltaN.toFixed(4)),
      'Δf core (Hz)': Number(d.bandwidthHz.toFixed(4)),
      'δ/Δf': Number((r.deltaN / d.bandwidthHz).toFixed(4)),
    });
  }
  if (!rows.length) return;
  const cols = Object.keys(rows[0]);
  const text = [
    '[dev] absorption integrand self-check — δ = (c/16)·∫α|ψ|²dS / ∫|ψ|²dV',
    cols.join('\t'),
    ...rows.map((r) => cols.map((c) => r[c]).join('\t')),
  ].join('\n');
  console.info(text);
  console.table(rows);
  return text;
}
// Reachable from a one-shot headless run, which cannot click anything.
window.__absorptionCheck = runDevAbsorptionCheck;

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

// ── The view rotator ───────────────────────────────────────────────────────

// Four of the five views need a word to be read. The Room view is what the page
// has always shown and explains itself, so it gets none rather than a caption
// saying "this is the room".
const VIEW_NOTES = {
  field: 'Held still. The sheets are where this mode’s pressure is zero.',
  plan: 'One layer of the lattice at mid height, looking down.',
  absorption: 'Ink is power leaving the room. A panel on a nodal plane absorbs '
    + 'nothing; a corner is an antinode of every mode.',
  sum: 'Every mode at once, not one. Scrub forward: the high ones die first.',
};

// The canvas describes the room and the mode; the view adds what is being done
// with them. Kept apart so a view change never has to rebuild the mode's half of
// the sentence, and a mode change never has to know which view is up.
let canvasLabel = 'The room, waiting for its first analysis.';

function syncView() {
  if (!stage) return;
  const views = stage.views;
  const view = stage.view();
  const prev = views[(view.index - 1 + views.length) % views.length];
  const next = views[(view.index + 1) % views.length];

  dom.viewName.textContent = view.name;
  dom.viewTicks.replaceChildren(...views.map((_, i) => {
    const tick = document.createElement('i');
    if (i === view.index) tick.className = 'is-on';
    return tick;
  }));

  const note = VIEW_NOTES[view.id] || '';
  dom.viewNote.textContent = note;
  dom.viewNote.hidden = !note;

  // The arrows name where they go, not which way they point: "Next view" alone
  // makes a reader press it to find out what is there.
  dom.btnViewPrev.setAttribute('aria-label', `Previous view: ${prev.name}`);
  dom.btnViewNext.setAttribute('aria-label', `Next view: ${next.name}`);

  // Two quantities, two keys. The pressure key would be a lie over the
  // absorption sheets — bronze and ultramarine are not on them — so the two
  // swap rather than sharing a band.
  const absorbing = view.id === 'absorption';
  dom.legendPressure.hidden = absorbing;
  dom.legendAbsorption.hidden = !absorbing;
  if (absorbing) {
    const band = current && (current.modeDamping || [])[state.selectedIndex];
    dom.legendAbsorptionNote.textContent = band && band.bandHz
      ? `absolute scale · α from the ${bandLabel(band.bandHz)} Hz band`
      : 'absolute scale — never rescaled to the room';
  }
  // The sum is normalised where the single-mode views are not, so it says so
  // rather than leaving the reader to assume the ±1 they know from the others.
  // Both numbers it is scaled by are named: what ±1 means, and by how much the
  // strike itself overshoots it.
  const sum = view.id === 'sum' && stage ? stage.scrub() : null;
  dom.legendNote.textContent = sum && sum.total
    ? `±1 is the peak at t = 0, held for the whole scrub · exposed ${fixed(sum.gain, 1)}× for the `
      + 'ring, so the strike clips'
    : 'fixed scale — never rescaled to the field';

  syncScrub(view);

  dom.viewStatus.textContent =
    `${view.name} view, ${view.index + 1} of ${views.length}. ${view.label}`;
  dom.canvas.setAttribute('aria-label', `${view.name} view. ${canvasLabel} ${view.label}`);
}

/**
 * The Sum view's scrub, and the one line that says what scrubbing has done. The
 * count of surviving modes and the top frequency among them are the argument
 * this view exists to make, in numbers the picture cannot state: scrub forward
 * and both fall, the top one fastest. That is why bass is the part worth
 * treating.
 */
function syncScrub(view) {
  const showing = view.id === 'sum';
  dom.scrub.hidden = !showing;
  if (!showing || !stage) return;
  const info = stage.scrub();
  dom.scrubRange.value = String(Math.round(info.fraction * 1000));
  if (!info.total) {
    dom.scrubReadout.textContent = 'No modes to sum.';
    dom.scrubRange.setAttribute('aria-valuetext', 'No modes to sum.');
    return;
  }
  const ms = Math.round(info.tS * 1000);
  // Short on screen, where it shares a row with the track; said in full to a
  // screen reader, which has the room and cannot see the picture it describes.
  dom.scrubReadout.textContent =
    `t ${ms} ms · peak ${Math.round(info.peak * 100)}%`
    + ` · ${info.alive} of ${info.total} modes ≥ 10%`
    + (info.alive ? ` · top ${fixed(info.topHz, 0)} Hz` : '');
  dom.scrubRange.setAttribute('aria-valuetext',
    `${ms} milliseconds after the strike. `
    + `The loudest point in the room is ${Math.round(info.peak * 100)} per cent of the strike. `
    + (info.alive
      ? `${info.alive} of ${info.total} modes are still above a tenth of their starting `
        + `pressure, the highest of them at ${fixed(info.topHz, 0)} hertz.`
      : `All ${info.total} modes have fallen below a tenth of their starting pressure.`));
}

dom.scrubRange.addEventListener('input', () => {
  if (!stage) return;
  stage.setScrub(Number(dom.scrubRange.value) / 1000);
  syncScrub(stage.view());
});

function cycleView(step) {
  if (!stage) return;
  // The new view is rendered synchronously inside the stage, so this drops the
  // canvas first and lets it come back up — the arrival, not a cross-fade of two
  // frames, which would cost a second render of a scene nobody sees twice.
  if (!isReduced()) {
    dom.canvas.classList.add('is-viewshift');
    requestAnimationFrame(() => requestAnimationFrame(() => {
      dom.canvas.classList.remove('is-viewshift');
    }));
  }
  if (step > 0) stage.nextView(); else stage.prevView();
}

dom.btnViewPrev.addEventListener('click', () => cycleView(-1));
dom.btnViewNext.addEventListener('click', () => cycleView(1));

// Arrow keys while the stage has focus. The listener is on the frame so it
// catches the canvas and both arrows, whichever of them was tabbed to.
dom.stageFrame.addEventListener('keydown', (event) => {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
  if (event.altKey || event.ctrlKey || event.metaKey) return;
  event.preventDefault();
  cycleView(event.key === 'ArrowRight' ? 1 : -1);
});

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

/**
 * Development aid, localhost only: a one-shot headless run cannot click the
 * rotator, so the hash may name a view, a mode and a scrub position —
 * `#view=absorption&mode=7`, `#view=sum&t=0.4`. Read once, after the first
 * analysis, and never written back; the rotator remains the only way a reader
 * changes a view. Same gate and same purpose as runDevFieldAssertion above.
 */
function applyDevHash() {
  const local = ['localhost', '127.0.0.1', '::1', ''].includes(location.hostname);
  if (!local || !stage || !current || !location.hash) return;
  const q = new URLSearchParams(location.hash.slice(1));
  const pick = Number(q.get('mode'));
  if (Number.isInteger(pick) && pick >= 0 && pick < (current.modes || []).length) {
    state.selectedIndex = pick;
    readings.setSelected(pick);
    applyMode();
  }
  const want = q.get('view');
  if (want) {
    const i = stage.views.findIndex((v) => v.id === want);
    if (i >= 0) stage.setView(i);
  }
  const t = Number(q.get('t'));
  if (Number.isFinite(t)) {
    stage.setScrub(t);
    syncScrub(stage.view());
  }
  // `#view=sum&bench=1` times what one scrub position actually costs. The Sum
  // view's whole design rests on that number being small enough for a discrete
  // update and far too large for a 60 fps loop, so it is measurable rather than
  // asserted — and it has to be re-measured by anyone who changes the sum.
  if (q.get('bench') && stage.view().id === 'sum') {
    const cost = [];
    const peak = [];
    for (let k = 0; k <= 10; k++) {
      stage.setScrub(k / 10);
      const s = stage.scrub();
      cost.push(s.costMs);
      peak.push(s.peak);
    }
    stage.setScrub(Number.isFinite(t) ? t : 0);
    syncScrub(stage.view());
    const info = stage.scrub();
    console.info(
      `[dev] sum over ${info.total} modes, t = 0 … ${info.tMaxS.toFixed(3)} s\n`
      + `  recompute ms: ${cost.map((v) => v.toFixed(2)).join(', ')}\n`
      + `  peak |p|:     ${peak.map((v) => v.toFixed(4)).join(', ')}`);
  }
}

async function boot() {
  if (stage) stage.setReducedMotion(isReduced());
  syncPlayButton();
  syncView();
  rail.syncDimensionInputs();
  renderRail();
  await loadCatalog();
  await run();
  applyDevHash();
}

boot();
