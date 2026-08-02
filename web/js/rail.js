// The right rail: dimensions, openings, surfaces and materials.
//
// Area is a readout and never an input. The user cannot type an area,
// therefore cannot type an impossible one — the single most important fix to
// the UI this replaces. Every area follows geom: floor and ceiling Lx·Ly,
// walls A and C Lx·Lz, walls B and D Ly·Lz, each wall less exactly the
// openings placed on it.

import { fixed, surfaceName } from './format.js';
import {
  WALLS, SURFACE_ORDER, DEFAULT_MATERIAL,
  wallWidth, areaFormula, clampAperture, makeAperture,
} from './state.js';

const SNAP = [0, 25, 50, 75, 100];
let shiftHeld = false;
window.addEventListener('keydown', (e) => { if (e.key === 'Shift') shiftHeld = true; });
window.addEventListener('keyup', (e) => { if (e.key === 'Shift') shiftHeld = false; });
window.addEventListener('blur', () => { shiftHeld = false; });

function h(tag, attrs, children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'class') node.className = v;
    else if (k === 'text') node.textContent = v;
    else if (k.startsWith('on')) node.addEventListener(k.slice(2), v);
    else if (v !== null && v !== undefined && v !== false) node.setAttribute(k, v);
  }
  for (const c of children || []) if (c) node.appendChild(c);
  return node;
}

export function createRail(dom, { state, onChange, onStructureChange }) {
  let catalog = null;         // {version, bandsHz, materials[]}
  let catalogFailed = false;
  let apertureKey = '';
  let surfaceKey = '';

  // ── Dimensions ───────────────────────────────────────────────────────────

  const dims = [
    ['lx', dom.inLx, dom.rngLx, 'Length'],
    ['ly', dom.inLy, dom.rngLy, 'Width'],
    ['lz', dom.inLz, dom.rngLz, 'Height'],
  ];

  for (const [axis, number, range, label] of dims) {
    number.addEventListener('input', () => {
      const v = parseFloat(number.value);
      if (!Number.isFinite(v) || v <= 0) return;
      state.room[axis] = v;
      range.value = String(Math.min(12, Math.max(0.5, v)));
      range.setAttribute('aria-valuetext', `${fixed(v, 2)} metres`);
      reclampApertures();
      onChange({ geometry: true });
    });
    range.addEventListener('input', () => {
      const v = parseFloat(range.value);
      state.room[axis] = v;
      number.value = v.toFixed(2);
      range.setAttribute('aria-valuetext', `${fixed(v, 2)} metres`);
      reclampApertures();
      onChange({ geometry: true });
    });
    range.setAttribute('aria-label', `${label} in metres, coarse`);
  }

  dom.inFmax.addEventListener('input', () => {
    const v = parseFloat(dom.inFmax.value);
    if (!Number.isFinite(v) || v <= 0) return;
    state.fMaxHz = v;
    onChange({});
  });

  function reclampApertures() {
    for (const a of state.apertures) clampAperture(state.room, a);
  }

  // ── Openings ─────────────────────────────────────────────────────────────

  dom.btnAddDoor.addEventListener('click', () => {
    state.apertures.push(makeAperture(state, 'DOOR'));
    onStructureChange();
  });
  dom.btnAddWindow.addEventListener('click', () => {
    state.apertures.push(makeAperture(state, 'WINDOW'));
    onStructureChange();
  });

  function renderApertures() {
    const key = state.apertures.map((a) => a.id).join(',');
    if (key === apertureKey) { updateApertureValues(); return; }
    apertureKey = key;

    dom.apertures.replaceChildren();
    dom.aperturesEmpty.hidden = state.apertures.length > 0;

    state.apertures.forEach((a) => {
      const span = wallWidth(state.room, a.onWall);
      const maxOffset = Math.max(0, span - a.widthM);
      const maxSill = Math.max(0, state.room.lz - a.heightM);
      const noun = a.kind === 'DOOR' ? 'Door' : 'Window';
      const idBase = `ap-${a.id}`;

      const title = h('p', { class: 'aperture-title', text: `${noun} · ${fixed(a.widthM, 2)} × ${fixed(a.heightM, 2)} m` });

      const wallSelect = h('select', {
        id: `${idBase}-wall`,
        oninput: (e) => {
          a.onWall = e.target.value;
          clampAperture(state.room, a);
          onStructureChange();
        },
      }, WALLS.map((w) => h('option', {
        value: w,
        selected: w === a.onWall,
        text: `${w.slice(-1)} — spans the ${fixed(wallWidth(state.room, w), 2)} m side`,
      })));

      const widthInput = h('input', {
        type: 'number', id: `${idBase}-w`, step: '0.01', min: '0.05',
        value: a.widthM.toFixed(2), inputmode: 'decimal',
        oninput: (e) => {
          const v = parseFloat(e.target.value);
          if (!Number.isFinite(v) || v <= 0) return;
          a.widthM = v;
          clampAperture(state.room, a);
          title.textContent = `${noun} · ${fixed(a.widthM, 2)} × ${fixed(a.heightM, 2)} m`;
          updateApertureValues();
          onChange({ geometry: true });
        },
      });

      const heightInput = h('input', {
        type: 'number', id: `${idBase}-h`, step: '0.01', min: '0.05',
        value: a.heightM.toFixed(2), inputmode: 'decimal',
        oninput: (e) => {
          const v = parseFloat(e.target.value);
          if (!Number.isFinite(v) || v <= 0) return;
          a.heightM = v;
          clampAperture(state.room, a);
          title.textContent = `${noun} · ${fixed(a.widthM, 2)} × ${fixed(a.heightM, 2)} m`;
          updateApertureValues();
          onChange({ geometry: true });
        },
      });

      const offsetOut = h('span', { class: 'value', text: `${fixed(a.offsetM, 2)} m` });
      const offsetRange = h('input', {
        type: 'range', id: `${idBase}-offset`, min: '0', max: String(maxOffset || 0.01), step: '0.01',
        value: String(a.offsetM),
        'aria-valuetext': `${fixed(a.offsetM, 2)} metres from the left edge`,
        oninput: (e) => {
          a.offsetM = parseFloat(e.target.value);
          offsetOut.textContent = `${fixed(a.offsetM, 2)} m`;
          e.target.setAttribute('aria-valuetext', `${fixed(a.offsetM, 2)} metres from the left edge`);
          onChange({ geometry: true });
        },
      });

      const sillOut = h('span', { class: 'value', text: `${fixed(a.sillM, 2)} m` });
      const sillRange = h('input', {
        type: 'range', id: `${idBase}-sill`, min: '0', max: String(maxSill || 0.01), step: '0.01',
        value: String(a.sillM),
        'aria-valuetext': `${fixed(a.sillM, 2)} metres above the floor`,
        oninput: (e) => {
          a.sillM = parseFloat(e.target.value);
          sillOut.textContent = `${fixed(a.sillM, 2)} m`;
          e.target.setAttribute('aria-valuetext', `${fixed(a.sillM, 2)} metres above the floor`);
          onChange({ geometry: true });
        },
      });

      const block = h('div', { class: 'aperture', 'data-aperture': String(a.id) }, [
        title,
        h('div', { class: 'aperture-grid' }, [
          h('div', { class: 'aperture-cell' }, [
            h('label', { for: `${idBase}-wall`, text: 'Wall' }), wallSelect,
          ]),
          h('div', { class: 'aperture-cell' }, [
            h('label', { for: `${idBase}-w`, text: 'Width (m)' }), widthInput,
          ]),
          h('div', { class: 'aperture-cell' }, [
            h('label', { for: `${idBase}-h`, text: 'Height (m)' }), heightInput,
          ]),
        ]),
        h('div', { class: 'aperture-slider' }, [
          h('label', { for: `${idBase}-offset`, text: 'From the left' }),
          h('div', { class: 'slider-row' }, [offsetRange, offsetOut]),
        ]),
        h('div', { class: 'aperture-slider' }, [
          h('label', { for: `${idBase}-sill`, text: 'Sill height' }),
          h('div', { class: 'slider-row' }, [sillRange, sillOut]),
        ]),
        h('button', {
          type: 'button', class: 'text-button', text: 'Remove',
          onclick: () => {
            state.apertures = state.apertures.filter((x) => x.id !== a.id);
            onStructureChange();
          },
        }),
      ]);
      dom.apertures.appendChild(block);
    });
  }

  // Slider ranges are recomputed whenever the wall or a size changes, and the
  // value is clamped into range at that moment, so an out-of-range position
  // cannot be submitted at all.
  function updateApertureValues() {
    for (const a of state.apertures) {
      const root = dom.apertures.querySelector(`[data-aperture="${a.id}"]`);
      if (!root) continue;
      clampAperture(state.room, a);
      const span = wallWidth(state.room, a.onWall);
      const offset = root.querySelector(`#ap-${a.id}-offset`);
      const sill = root.querySelector(`#ap-${a.id}-sill`);
      offset.max = String(Math.max(0.01, span - a.widthM));
      offset.value = String(a.offsetM);
      offset.setAttribute('aria-valuetext', `${fixed(a.offsetM, 2)} metres from the left edge`);
      offset.nextElementSibling.textContent = `${fixed(a.offsetM, 2)} m`;
      sill.max = String(Math.max(0.01, state.room.lz - a.heightM));
      sill.value = String(a.sillM);
      sill.setAttribute('aria-valuetext', `${fixed(a.sillM, 2)} metres above the floor`);
      sill.nextElementSibling.textContent = `${fixed(a.sillM, 2)} m`;
      for (const opt of root.querySelectorAll('select option')) {
        opt.textContent = `${opt.value.slice(-1)} — spans the ${fixed(wallWidth(state.room, opt.value), 2)} m side`;
      }
    }
  }

  // ── Surfaces ─────────────────────────────────────────────────────────────

  function materialName(id) {
    const m = catalog && catalog.materials.find((x) => x.id === id);
    return m ? m.name : id;
  }

  function alphaTitle(m) {
    if (!catalog) return '';
    return catalog.bandsHz
      .map((hz, i) => `${hz >= 1000 ? `${hz / 1000}k` : hz} Hz α ${m.alpha[i].toFixed(2)}`)
      .join(' · ');
  }

  function renderSurfaces(areas) {
    const present = SURFACE_ORDER.filter((s) => areas[s] && areas[s].exists && areas[s].areaM2 > 0);
    const key = `${present.join(',')}|${catalog ? catalog.version : 'none'}|${catalogFailed}`;
    if (key === surfaceKey) { updateSurfaceValues(areas); return; }
    surfaceKey = key;

    dom.surfaces.replaceChildren();
    for (const surface of present) {
      dom.surfaces.appendChild(surfaceRow(surface, areas));
    }
    updateSurfaceValues(areas);
  }

  function surfaceRow(surface, areas) {
    const current = state.assignments[surface] || { materialId: '', coverage: 1 };
    const selectId = `mat-${surface}`;
    const rangeId = `cov-${surface}`;

    const areaOut = h('span', { class: 'area-value' });
    const formulaChip = h('span', { class: 'formula-chip' });

    const select = h('select', {
      id: selectId,
      disabled: !catalog,
      oninput: (e) => {
        const next = state.assignments[surface] || { materialId: '', coverage: 1 };
        next.materialId = e.target.value;
        // The default option means "leave this surface alone", so coverage has
        // no meaning: pin it to 100% and disable the slider.
        if (!next.materialId) next.coverage = 1;
        state.assignments[surface] = next;
        updateSurfaceValues(lastAreas || areas);
        onChange({});
      },
    });

    if (!catalog) {
      select.appendChild(h('option', { value: '', text: 'Loading materials…' }));
    } else {
      select.appendChild(h('option', {
        value: '', selected: !current.materialId,
        text: `Keep the default (${materialName(DEFAULT_MATERIAL[surface])})`,
      }));
      for (const m of catalog.materials) {
        // α₁₂₅ is shown in the label, not hidden in a tooltip: that band governs
        // everything the lattice and the mode list show, and it is the
        // difference between a material that changes the picture and one that
        // only changes RT_mid.
        select.appendChild(h('option', {
          value: m.id, selected: m.id === current.materialId,
          title: alphaTitle(m),
          text: `${m.name} · α₁₂₅ ${m.alpha[0].toFixed(2)}`,
        }));
      }
    }

    const coverageOut = h('span', { class: 'value' });
    const coverage = h('input', {
      type: 'range', id: rangeId, min: '0', max: '100', step: '1',
      value: String(Math.round((current.coverage ?? 1) * 100)),
      oninput: (e) => {
        let pct = parseFloat(e.target.value);
        if (!shiftHeld) {
          for (const s of SNAP) if (Math.abs(pct - s) <= 6) { pct = s; break; }
        }
        e.target.value = String(pct);
        const next = state.assignments[surface] || { materialId: '', coverage: 1 };
        next.coverage = pct / 100;
        state.assignments[surface] = next;
        updateSurfaceValues(lastAreas || areas);
        onChange({});
      },
    });

    const remainder = h('p', { class: 'remainder' });

    return h('div', { class: 'surface', 'data-surface': surface }, [
      h('div', { class: 'surface-head' }, [
        h('span', { class: 'surface-name', text: surfaceName(surface) }),
        h('span', { class: 'surface-area' }, [formulaChip, areaOut]),
      ]),
      select,
      h('div', { class: 'coverage-row' }, [
        h('label', { for: rangeId, text: 'Coverage' }), coverage, coverageOut,
      ]),
      remainder,
    ]);
  }

  let lastAreas = null;

  function updateSurfaceValues(areas) {
    lastAreas = areas;
    for (const root of dom.surfaces.querySelectorAll('[data-surface]')) {
      const surface = root.dataset.surface;
      const info = areas[surface];
      if (!info) continue;
      const a = state.assignments[surface] || { materialId: '', coverage: 1 };
      const coveragePct = Math.round((a.coverage ?? 1) * 100);
      const treated = (coveragePct / 100) * info.areaM2;

      root.querySelector('.formula-chip').textContent = areaFormula(surface, info.cutM2);
      root.querySelector('.area-value').textContent = `${fixed(info.areaM2, 2)} m²`;

      const range = root.querySelector('input[type="range"]');
      range.disabled = !a.materialId;
      range.value = String(coveragePct);
      range.setAttribute('aria-valuetext', `${fixed(treated, 2)} square metres of ${fixed(info.areaM2, 2)}`);
      root.querySelector('.coverage-row .value').textContent =
        a.materialId ? `${coveragePct}%  ${fixed(treated, 2)} m² treated` : '—';

      const remainder = root.querySelector('.remainder');
      const defaultName = materialName(DEFAULT_MATERIAL[surface]).toLowerCase();
      if (!a.materialId) {
        remainder.textContent = `Untreated — stays ${defaultName}.`;
      } else if (coveragePct <= 0) {
        remainder.textContent = `Untreated — stays ${defaultName}.`;
      } else if (coveragePct >= 100) {
        remainder.textContent = '';
      } else {
        remainder.textContent = `${fixed(info.areaM2 - treated, 2)} m² stays ${defaultName}.`;
      }
    }
  }

  return {
    setCatalog(next, failed) {
      catalog = next;
      catalogFailed = !!failed;
      surfaceKey = '';
      dom.catalogError.hidden = !failed;
      if (catalog) {
        dom.absorptionEyebrow.textContent =
          `ABSORPTION · catalog ${catalog.version} · ${catalog.materials.length} materials`;
      }
    },
    /** Drop any assignment whose surface no longer exists on this room. */
    pruneAssignments(areas) {
      for (const surface of Object.keys(state.assignments)) {
        if (!areas[surface] || !areas[surface].exists || areas[surface].areaM2 <= 0) {
          delete state.assignments[surface];
        }
      }
    },
    render(areas) {
      renderApertures();
      renderSurfaces(areas);
    },
    syncDimensionInputs() {
      dom.inLx.value = state.room.lx.toFixed(2);
      dom.inLy.value = state.room.ly.toFixed(2);
      dom.inLz.value = state.room.lz.toFixed(2);
      dom.inFmax.value = String(state.fMaxHz);
    },
  };
}
