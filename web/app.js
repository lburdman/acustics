// Minimal client for the acoustics API (PRD §B8: "understandable, nothing more").
// No framework and no build step: this file is served as-is.

'use strict';

const $ = (id) => document.getElementById(id);

// The surfaces a user can treat, with the default finish each one keeps when
// left unassigned (PRD §B2 default table).
const SURFACES = [
  ['FLOOR', 'Floor', 'concrete_painted'],
  ['CEILING', 'Ceiling', 'concrete_painted'],
  ['WALL_A', 'Wall A (door)', 'concrete_painted'],
  ['WALL_B', 'Wall B (window)', 'concrete_painted'],
  ['WALL_C', 'Wall C', 'concrete_painted'],
  ['WALL_D', 'Wall D', 'concrete_painted'],
  ['DOOR', 'Door', 'door_wood'],
  ['WINDOW', 'Window', 'glass_single'],
];

let materials = [];
let lastAnalysis = null;
let selectedMode = null;

// --- API -------------------------------------------------------------------

// The API reports failures as {code, message}. Surfacing the server's own
// message beats inventing a generic one: it already names the offending
// surface, material or dimension.
async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => null);
  if (!res.ok) {
    const code = body && body.code ? body.code : `HTTP_${res.status}`;
    const message = body && body.message ? body.message : res.statusText;
    throw new Error(`${code}: ${message}`);
  }
  return body;
}

function showError(err) {
  const el = $('error');
  el.textContent = String(err.message || err);
  el.hidden = false;
}

function clearError() {
  $('error').hidden = true;
}

// --- form ------------------------------------------------------------------

function roomFromForm() {
  return {
    lx: parseFloat($('lx').value),
    ly: parseFloat($('ly').value),
    lz: parseFloat($('lz').value),
  };
}

function aperturesFromForm() {
  const out = [];
  if ($('has-door').checked) {
    out.push({ kind: 'DOOR', widthM: 0.62, heightM: 2.0, onWall: 'WALL_A' });
  }
  if ($('has-window').checked) {
    out.push({ kind: 'WINDOW', widthM: 1.82, heightM: 1.2, onWall: 'WALL_B' });
  }
  return out;
}

function assignmentsFromForm() {
  const out = [];
  for (const [id] of SURFACES) {
    const sel = $(`mat-${id}`);
    if (!sel || !sel.value) continue;
    const area = parseFloat($(`area-${id}`).value);
    const a = { surface: id, materialId: sel.value };
    // A blank area means the whole surface (ADR 0009); sending 0 would be a
    // no-op assignment instead, which is not what a blank field means.
    if (Number.isFinite(area) && area > 0) a.areaM2 = area;
    out.push(a);
  }
  return out;
}

function buildAssignmentTable() {
  const tbody = document.querySelector('#assignments tbody');
  tbody.replaceChildren();

  for (const [id, label, defaultMaterial] of SURFACES) {
    const tr = document.createElement('tr');

    const tdName = document.createElement('td');
    tdName.textContent = label;
    tr.appendChild(tdName);

    const tdMat = document.createElement('td');
    const sel = document.createElement('select');
    sel.id = `mat-${id}`;

    const none = document.createElement('option');
    const def = materials.find((m) => m.id === defaultMaterial);
    none.value = '';
    none.textContent = `— default (${def ? def.name : defaultMaterial}) —`;
    sel.appendChild(none);

    for (const m of materials) {
      const opt = document.createElement('option');
      opt.value = m.id;
      opt.textContent = m.name;
      sel.appendChild(opt);
    }
    tdMat.appendChild(sel);
    tr.appendChild(tdMat);

    const tdArea = document.createElement('td');
    const area = document.createElement('input');
    area.type = 'number';
    area.id = `area-${id}`;
    area.step = '0.01';
    area.min = '0';
    area.placeholder = 'all';
    tdArea.appendChild(area);
    tr.appendChild(tdArea);

    tbody.appendChild(tr);
  }
}

// --- rendering -------------------------------------------------------------

function num(x, digits = 2) {
  return Number(x).toFixed(digits);
}

function renderRT60(data) {
  const tbody = document.querySelector('#rt60 tbody');
  tbody.replaceChildren();

  for (const [name, values, mid] of [
    ['Sabine', data.rt60.sabine, data.rtMid.sabine],
    ['Eyring', data.rt60.eyring, data.rtMid.eyring],
  ]) {
    const tr = document.createElement('tr');
    const th = document.createElement('td');
    th.textContent = name;
    tr.appendChild(th);
    for (const v of values) {
      const td = document.createElement('td');
      td.textContent = num(v);
      tr.appendChild(td);
    }
    const tdMid = document.createElement('td');
    tdMid.innerHTML = `<b>${num(mid, 3)} s</b>`;
    tr.appendChild(tdMid);
    tbody.appendChild(tr);
  }

  $('summary').textContent =
    `V = ${num(data.volumeM3, 3)} m³, S = ${num(data.totalAreaM2, 3)} m², ` +
    `Schröder ${num(data.schroederHz, 1)} Hz — read modes below it, RT60 above it. ` +
    `Catalog ${data.catalogVersion}.`;
}

function renderProportion(data) {
  const p = data.proportion;
  const ratios = p.ratios.map((r) => num(r, 3)).join(' : ');
  // boltOk is a screen, not a certificate (ADR 0011); the wording says so.
  const bolt = p.boltOk
    ? 'inside the Bolt envelope'
    : 'OUTSIDE the Bolt envelope — the dimensions are too close to each other, so modes pile up';
  const bonello = p.bonelloOk
    ? 'modal count never decreases with frequency (Bonello satisfied)'
    : 'modal count DECREASES somewhere as frequency rises (Bonello violated) — a gap in the low-end response';
  $('proportion').textContent = `Ratios ${ratios} — ${bolt}. ${bonello}.`;
}

function renderModes(data) {
  const tbody = document.querySelector('#modes tbody');
  tbody.replaceChildren();

  // A mode is highlighted if it takes part in any flagged overlap.
  const inOverlap = new Set();
  for (const o of data.overlaps) {
    inOverlap.add(`${o.a.nx},${o.a.ny},${o.a.nz}`);
    inOverlap.add(`${o.b.nx},${o.b.ny},${o.b.nz}`);
  }

  for (const m of data.modes) {
    const key = `${m.nx},${m.ny},${m.nz}`;
    const tr = document.createElement('tr');
    if (m.type === 'AXIAL') tr.classList.add('axial');
    if (inOverlap.has(key)) tr.classList.add('overlap');
    tr.dataset.mode = key;

    for (const v of [m.nx, m.ny, m.nz, num(m.freqHz), m.type, num(m.energyWeight)]) {
      const td = document.createElement('td');
      td.textContent = v;
      tr.appendChild(td);
    }
    tr.addEventListener('click', () => selectMode(m, tr));
    tbody.appendChild(tr);
  }

  if (data.modes.length > 0) {
    selectMode(data.modes[0], tbody.firstElementChild);
  }
}

function selectMode(mode, row) {
  selectedMode = mode;
  for (const tr of document.querySelectorAll('#modes tbody tr')) {
    tr.classList.toggle('selected', tr === row);
  }
  $('field-title').textContent =
    `— mode (${mode.nx}, ${mode.ny}, ${mode.nz}) at ${num(mode.freqHz)} Hz, ${mode.type.toLowerCase()}`;
  refreshField();
}

// --- pressure field --------------------------------------------------------

// Diverging blue → white → red on a FIXED [-1, 1] domain. The scale is never
// derived from the field's own range: a field that is flat zero because the cut
// plane is a node must render as flat neutral, not as invented contrast
// (ADR 0012).
function colourFor(p) {
  const t = Math.max(-1, Math.min(1, p));
  if (t >= 0) {
    return [247 + (178 - 247) * t, 247 + (24 - 247) * t, 247 + (43 - 247) * t];
  }
  const u = -t;
  return [247 + (33 - 247) * u, 247 + (102 - 247) * u, 247 + (172 - 247) * u];
}

async function refreshField() {
  if (!selectedMode) return;
  const room = roomFromForm();
  const plane = parseFloat($('plane').value);

  const params = new URLSearchParams({
    lx: room.lx, ly: room.ly, lz: room.lz,
    nx: selectedMode.nx, ny: selectedMode.ny, nz: selectedMode.nz,
    plane: plane,
    gridW: 64, gridH: 64,
  });

  let field;
  try {
    field = await api(`/api/mode-field?${params}`);
  } catch (err) {
    showError(err);
    return;
  }

  const canvas = $('field');
  canvas.width = field.gridW;
  canvas.height = field.gridH;
  const ctx = canvas.getContext('2d');
  const img = ctx.createImageData(field.gridW, field.gridH);

  for (let y = 0; y < field.gridH; y++) {
    for (let x = 0; x < field.gridW; x++) {
      const [r, g, b] = colourFor(field.values[y][x]);
      // Row 0 is y = 0; draw it at the bottom so the picture matches a plan
      // view with the origin at the lower-left corner.
      const i = ((field.gridH - 1 - y) * field.gridW + x) * 4;
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.putImageData(img, 0, 0);

  // A blank square is a correct answer here, so say why rather than letting it
  // read as a broken renderer.
  $('field-note').textContent = field.onNodalPlane
    ? `This cut plane (z = ${num(field.planeZM, 3)} m) lies on a node of this mode, so the ` +
      `pressure is zero across the whole plane. That is correct, not a rendering fault — ` +
      `move the slider to a different height to see the mode's structure.`
    : '';
}

// --- wiring ----------------------------------------------------------------

async function analyse() {
  clearError();
  $('status').textContent = 'computing…';
  $('analyze').disabled = true;

  try {
    const body = {
      room: roomFromForm(),
      apertures: aperturesFromForm(),
      assignments: assignmentsFromForm(),
      fMaxHz: parseFloat($('fmax').value),
    };
    const data = await api('/api/analyze', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });

    lastAnalysis = data;
    renderRT60(data);
    renderProportion(data);
    renderModes(data);
    $('results').hidden = false;
    $('status').textContent =
      `${data.modeCounts.total} modes below ${num(data.fMaxHz, 0)} Hz ` +
      `(${data.modeCounts.axial} axial, ${data.modeCounts.tangential} tangential, ` +
      `${data.modeCounts.oblique} oblique), ${data.overlaps.length} overlapping pairs.`;
  } catch (err) {
    showError(err);
    $('status').textContent = '';
  } finally {
    $('analyze').disabled = false;
  }
}

function syncPlaneSlider() {
  const lz = parseFloat($('lz').value);
  if (!Number.isFinite(lz) || lz <= 0) return;
  const slider = $('plane');
  slider.max = lz;
  if (parseFloat(slider.value) > lz) slider.value = lz / 2;
  $('plane-value').textContent = num(slider.value, 3);
}

async function init() {
  try {
    const cat = await api('/api/materials');
    materials = cat.materials;
  } catch (err) {
    showError(err);
    return;
  }
  buildAssignmentTable();

  $('analyze').addEventListener('click', analyse);
  $('lz').addEventListener('input', syncPlaneSlider);
  $('plane').addEventListener('input', () => {
    $('plane-value').textContent = num($('plane').value, 3);
    refreshField();
  });

  syncPlaneSlider();
  analyse();
}

init();
