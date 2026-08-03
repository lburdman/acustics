// The right rail: dimensions, the objects the room carries, and one accordion
// per surface.
//
// Area is a readout and never an input. The user cannot type an area,
// therefore cannot type an impossible one — the single most important fix to
// the UI this replaces. Every area follows geom: floor and ceiling Lx·Ly,
// walls A and C Lx·Lz, walls B and D Ly·Lz, each wall less exactly the
// openings placed on it.
//
// One surface, one accordion, collapsed until asked for. Inside it is
// everything that decides what that surface absorbs: its own finish, every
// object attached to it with its own type and area, and what is left untreated.
// The header keeps saying what is applied while it is closed, because a
// collapsed row that says nothing is worse than no accordion at all.

import { fixed, surfaceName } from './format.js';
import {
  WALLS, SURFACE_ORDER, HOSTABLE_SURFACES, DEFAULT_MATERIAL,
  wallWidth, areaFormula, clampAperture, clampSurfaces, clamp01,
  makeAperture, makeAbsorber, objectsOn, objectAreaM2, objectFraction,
  surfaceKind, treatedFraction,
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

/** The noun the UI uses for each category. */
const CATEGORY_NOUN = { door: 'Door', window: 'Window', phonoabsorbent: 'Phonoabsorbent' };

export function createRail(dom, { state, onChange, onStructureChange }) {
  let catalog = null;         // {version, bandsHz, materials[]}
  let catalogFailed = false;
  let surfaceKey = '';
  let lastAreas = null;
  // Which accordions the user has opened. Surfaces start closed; this survives
  // the rebuilds that adding or removing an object forces.
  const expanded = new Set();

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
    for (const o of state.objects) {
      if (o.category !== 'phonoabsorbent') clampAperture(state.room, o);
    }
  }

  // ── Objects ──────────────────────────────────────────────────────────────
  //
  // All three add the same way, and all three land in the accordion of the
  // surface they belong to. That accordion is opened and scrolled to, because
  // a button whose only effect is inside a collapsed panel reads as broken.

  function addObject(o) {
    state.objects.push(o);
    expanded.add(o.hostSurface);
    onStructureChange();
    revealSurface(o.hostSurface);
  }

  dom.btnAddDoor.addEventListener('click', () => addObject(makeAperture(state, 'door')));
  dom.btnAddWindow.addEventListener('click', () => addObject(makeAperture(state, 'window')));
  dom.btnAddPhonoabsorbent.addEventListener('click', () => {
    const areas = lastAreas || {};
    const first = materialsFor('phonoabsorbent', null)[0];
    addObject(makeAbsorber(state, areas, first ? first.id : ''));
  });

  function revealSurface(surface) {
    const root = dom.surfaces.querySelector(`.surface[data-surface="${surface}"]`);
    if (!root) return;
    const summary = root.querySelector('summary');
    root.scrollIntoView({ block: 'nearest' });
    if (summary) summary.focus();
  }

  // ── The catalog ──────────────────────────────────────────────────────────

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

  function fitsSurface(m, kind) {
    if (!kind) return true;
    const applies = m.appliesTo || 'all';
    return applies === 'all' || applies === kind;
  }

  /**
   * The materials a control may offer: the right category, and applicable to
   * the surface it would sit on — so carpet never appears for a ceiling and a
   * suspended tile never appears for a floor.
   *
   * Both fields are new to /api/materials. A catalog that predates them has
   * neither, which reads as category "structural" and appliesTo "all"; the
   * fallbacks below then keep every control populated rather than empty, so the
   * page still works if the two changes land out of order.
   */
  function materialsFor(category, kind) {
    if (!catalog) return [];
    const byKind = catalog.materials.filter((m) => fitsSurface(m, kind));
    const byBoth = byKind.filter((m) => (m.category || 'structural') === category);
    if (byBoth.length) return byBoth;
    return byKind.length ? byKind : catalog.materials;
  }

  /** A surface's own finish is anything but a door or a window leaf. */
  function finishMaterials(kind) {
    if (!catalog) return [];
    const list = catalog.materials.filter((m) => {
      const category = m.category || 'structural';
      return category !== 'door' && category !== 'window' && fitsSurface(m, kind);
    });
    return list.length ? list : catalog.materials;
  }

  function materialOption(m, selectedId) {
    // α₁₂₅ is shown in the label, not hidden in a tooltip: that band governs
    // everything the lattice and the mode list show, and it is the difference
    // between a material that changes the picture and one that only changes
    // RT_mid.
    return h('option', {
      value: m.id, selected: m.id === selectedId,
      title: alphaTitle(m),
      text: `${m.name} · α₁₂₅ ${m.alpha[0].toFixed(2)}`,
    });
  }

  // ── Surfaces ─────────────────────────────────────────────────────────────

  function renderSurfaces(areas) {
    clampSurfaces(state, areas);
    const present = SURFACE_ORDER.filter((s) => areas[s] && areas[s].exists && areas[s].areaM2 > 0);
    // The key has to carry the patch shape, not just which surfaces exist:
    // adding or removing an object changes the DOM a surface needs, and a key
    // that ignored it left the new patch unrendered.
    const key = [
      present.join(','),
      catalog ? catalog.version : 'none',
      catalogFailed,
      state.objects.map((o) => `${o.id}:${o.category}@${o.hostSurface}`).join('~'),
    ].join('|');
    if (key === surfaceKey) { updateSurfaceValues(areas); return; }
    surfaceKey = key;

    dom.surfaces.replaceChildren();
    for (const surface of present) dom.surfaces.appendChild(surfacePanel(surface, areas));
    updateSurfaceValues(areas);
  }

  /**
   * One <details> per surface. Native disclosure rather than buttons and ARIA:
   * summary is focusable, Enter and Space toggle it, and the open state is one
   * attribute rather than three that have to be kept in step.
   */
  function surfacePanel(surface, areas) {
    const kind = surfaceKind(surface);
    const body = h('div', { class: 'surface-body' }, [
      ...objectsOn(state, surface).map((o) => objectPatch(o, surface)),
      kind ? finishPatch(surface) : null,
      h('p', { class: 'remainder' }),
    ]);

    return h('details', {
      class: 'surface', 'data-surface': surface,
      open: expanded.has(surface) || false,
      ontoggle: (e) => {
        if (e.target.open) expanded.add(surface);
        else expanded.delete(surface);
      },
    }, [
      h('summary', { class: 'surface-head' }, [
        h('span', { class: 'surface-head-row' }, [
          h('span', { class: 'surface-marker', 'aria-hidden': 'true' }),
          h('span', { class: 'surface-title' }, [
            h('span', { class: 'surface-name', text: surfaceName(surface) }),
            h('span', { class: 'surface-summary mono' }),
          ]),
          h('span', { class: 'surface-area' }, [
            h('span', { class: 'formula-chip' }),
            h('span', { class: 'area-value' }),
          ]),
        ]),
      ]),
      body,
    ]);
  }

  /** The surface's own finish: the material it is made of, and how much of it. */
  function finishPatch(surface) {
    const kind = surfaceKind(surface);
    const current = state.assignments[surface] || { materialId: '', coverage: 1 };
    const selectId = `mat-${surface}-base`;
    const rangeId = `cov-${surface}-base`;

    const select = h('select', {
      id: selectId,
      disabled: !catalog,
      oninput: (e) => {
        const next = state.assignments[surface] || { materialId: '', coverage: 1 };
        next.materialId = e.target.value;
        // The default option means "leave this surface alone", so coverage has
        // no meaning: pin it to what the objects leave and disable the slider.
        if (!next.materialId) next.coverage = 1;
        state.assignments[surface] = next;
        updateSurfaceValues(lastAreas);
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
      for (const m of finishMaterials(kind)) select.appendChild(materialOption(m, current.materialId));
    }

    return h('div', { class: 'patch', 'data-patch': 'base' }, [
      h('p', { class: 'patch-title', text: 'Finish' }),
      select,
      coverageRow(rangeId, (pct) => {
        const next = state.assignments[surface] || { materialId: '', coverage: 1 };
        next.coverage = pct / 100;
        state.assignments[surface] = next;
      }, () => Math.max(0, 1 - objectFraction(state, lastAreas || {}, surface))),
    ]);
  }

  /**
   * A coverage slider that cannot over-subscribe its surface: `freeFraction`
   * says how much of the surface this patch may claim, and the thumb stops
   * there. The user never has to decode a SURFACE_OVERFLOW to find out that
   * two sliders came to 120%.
   */
  function coverageRow(rangeId, commit, freeFraction) {
    const out = h('span', { class: 'value' });
    const range = h('input', {
      type: 'range', id: rangeId, min: '0', max: '100', step: '1',
      oninput: (e) => {
        let pct = parseFloat(e.target.value);
        if (!shiftHeld) {
          for (const s of SNAP) if (Math.abs(pct - s) <= 6) { pct = s; break; }
        }
        pct = Math.min(pct, Math.floor(freeFraction() * 100 + 1e-9));
        pct = Math.max(0, pct);
        e.target.value = String(pct);
        commit(pct);
        updateSurfaceValues(lastAreas);
        onChange({});
      },
    });
    return h('div', { class: 'coverage-row' }, [
      h('label', { for: rangeId, text: 'Coverage' }), range, out,
    ]);
  }

  /** One object attached to this surface, with its type, its size and Remove. */
  function objectPatch(o, surface) {
    const idBase = `obj-${o.id}`;
    const noun = CATEGORY_NOUN[o.category];
    const title = h('p', { class: 'patch-title' });

    const typeSelect = h('select', {
      id: `mat-${idBase}`,
      disabled: !catalog,
      oninput: (e) => {
        o.type = e.target.value;
        updateSurfaceValues(lastAreas);
        onChange({});
      },
    });
    if (!catalog) {
      typeSelect.appendChild(h('option', { value: '', text: 'Loading materials…' }));
    } else {
      // An opening may keep the surface default; a phonoabsorbent may not,
      // because "no material" would silently mean the surface's own default
      // rather than the finish underneath it, which is not what an absorber is.
      if (o.category !== 'phonoabsorbent') {
        typeSelect.appendChild(h('option', {
          value: '', selected: !o.type,
          text: `Keep the default (${materialName(DEFAULT_MATERIAL[surface])})`,
        }));
      }
      for (const m of materialsFor(o.category, surfaceKind(o.hostSurface))) {
        typeSelect.appendChild(materialOption(m, o.type));
      }
    }

    const remove = h('button', {
      type: 'button', class: 'text-button', text: 'Remove',
      onclick: () => {
        state.objects = state.objects.filter((x) => x.id !== o.id);
        onStructureChange();
      },
    });

    if (o.category === 'phonoabsorbent') {
      const hostSelect = h('select', {
        id: `host-${idBase}`,
        oninput: (e) => {
          o.hostSurface = e.target.value;
          o.coverage = Math.min(clamp01(o.coverage), Math.max(0, 1 - objectFraction(state, lastAreas || {}, o.hostSurface, o.id)));
          expanded.add(o.hostSurface);
          onStructureChange();
          revealSurface(o.hostSurface);
        },
      }, HOSTABLE_SURFACES.map((s) => h('option', {
        value: s, selected: s === o.hostSurface, text: surfaceName(s),
      })));

      return h('div', { class: 'patch', 'data-patch': idBase, 'data-object': String(o.id) }, [
        title,
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `host-${idBase}`, text: 'On' }), hostSelect,
        ]),
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `mat-${idBase}`, text: 'Type' }), typeSelect,
        ]),
        // The finish underneath yields to the panel, so what limits this slider
        // is only the other objects already on the same surface.
        coverageRow(`cov-${idBase}`, (pct) => { o.coverage = pct / 100; },
          () => Math.max(0, 1 - objectFraction(state, lastAreas || {}, o.hostSurface, o.id))),
        remove,
      ]);
    }

    // Doors and windows keep the geometry editor they have always had; it now
    // lives beside the type that decides what that opening is made of.
    const apId = `ap-${o.id}`;
    const retitle = () => {
      title.textContent = `${noun} · ${fixed(o.widthM, 2)} × ${fixed(o.heightM, 2)} m`;
    };
    retitle();

    const wallSelect = h('select', {
      id: `${apId}-wall`,
      oninput: (e) => {
        o.onWall = e.target.value;
        clampAperture(state.room, o);
        onStructureChange();
      },
    }, WALLS.map((w) => h('option', {
      value: w,
      selected: w === o.onWall,
      text: `${w.slice(-1)} — spans the ${fixed(wallWidth(state.room, w), 2)} m side`,
    })));

    const sizeInput = (axis, id, label) => h('input', {
      type: 'number', id, step: '0.01', min: '0.05',
      value: o[axis].toFixed(2), inputmode: 'decimal',
      oninput: (e) => {
        const v = parseFloat(e.target.value);
        if (!Number.isFinite(v) || v <= 0) return;
        o[axis] = v;
        clampAperture(state.room, o);
        retitle();
        updateApertureValues();
        onChange({ geometry: true });
      },
      'aria-label': label,
    });

    const offsetOut = h('span', { class: 'value', text: `${fixed(o.offsetM, 2)} m` });
    const offsetRange = h('input', {
      type: 'range', id: `${apId}-offset`, min: '0', step: '0.01',
      max: String(Math.max(0.01, wallWidth(state.room, o.onWall) - o.widthM)),
      value: String(o.offsetM),
      'aria-valuetext': `${fixed(o.offsetM, 2)} metres from the left edge`,
      oninput: (e) => {
        o.offsetM = parseFloat(e.target.value);
        offsetOut.textContent = `${fixed(o.offsetM, 2)} m`;
        e.target.setAttribute('aria-valuetext', `${fixed(o.offsetM, 2)} metres from the left edge`);
        onChange({ geometry: true });
      },
    });

    const sillOut = h('span', { class: 'value', text: `${fixed(o.sillM, 2)} m` });
    const sillRange = h('input', {
      type: 'range', id: `${apId}-sill`, min: '0', step: '0.01',
      max: String(Math.max(0.01, state.room.lz - o.heightM)),
      value: String(o.sillM),
      'aria-valuetext': `${fixed(o.sillM, 2)} metres above the floor`,
      oninput: (e) => {
        o.sillM = parseFloat(e.target.value);
        sillOut.textContent = `${fixed(o.sillM, 2)} m`;
        e.target.setAttribute('aria-valuetext', `${fixed(o.sillM, 2)} metres above the floor`);
        onChange({ geometry: true });
      },
    });

    return h('div', { class: 'patch', 'data-patch': idBase, 'data-object': String(o.id) }, [
      title,
      h('div', { class: 'aperture-cell' }, [
        h('label', { for: `mat-${idBase}`, text: 'Type' }), typeSelect,
      ]),
      h('div', { class: 'aperture-grid' }, [
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `${apId}-wall`, text: 'Wall' }), wallSelect,
        ]),
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `${apId}-w`, text: 'Width (m)' }), sizeInput('widthM', `${apId}-w`, 'Width in metres'),
        ]),
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `${apId}-h`, text: 'Height (m)' }), sizeInput('heightM', `${apId}-h`, 'Height in metres'),
        ]),
      ]),
      h('div', { class: 'aperture-slider' }, [
        h('label', { for: `${apId}-offset`, text: 'From the left' }),
        h('div', { class: 'slider-row' }, [offsetRange, offsetOut]),
      ]),
      h('div', { class: 'aperture-slider' }, [
        h('label', { for: `${apId}-sill`, text: 'Sill height' }),
        h('div', { class: 'slider-row' }, [sillRange, sillOut]),
      ]),
      remove,
    ]);
  }

  // Slider ranges are recomputed whenever the wall or a size changes, and the
  // value is clamped into range at that moment, so an out-of-range position
  // cannot be submitted at all.
  function updateApertureValues() {
    for (const o of state.objects) {
      if (o.category === 'phonoabsorbent') continue;
      const root = dom.surfaces.querySelector(`[data-object="${o.id}"]`);
      if (!root) continue;
      clampAperture(state.room, o);
      const span = wallWidth(state.room, o.onWall);
      const offset = root.querySelector(`#ap-${o.id}-offset`);
      const sill = root.querySelector(`#ap-${o.id}-sill`);
      if (!offset || !sill) continue;
      offset.max = String(Math.max(0.01, span - o.widthM));
      offset.value = String(o.offsetM);
      offset.setAttribute('aria-valuetext', `${fixed(o.offsetM, 2)} metres from the left edge`);
      offset.nextElementSibling.textContent = `${fixed(o.offsetM, 2)} m`;
      sill.max = String(Math.max(0.01, state.room.lz - o.heightM));
      sill.value = String(o.sillM);
      sill.setAttribute('aria-valuetext', `${fixed(o.sillM, 2)} metres above the floor`);
      sill.nextElementSibling.textContent = `${fixed(o.sillM, 2)} m`;
      for (const opt of root.querySelectorAll(`#ap-${o.id}-wall option`)) {
        opt.textContent = `${opt.value.slice(-1)} — spans the ${fixed(wallWidth(state.room, opt.value), 2)} m side`;
      }
    }
  }

  /**
   * Every readout in every accordion, rewritten from state. Each patch is
   * addressed through its own `[data-patch]` node — a single querySelector per
   * surface would only ever reach the first of them once a surface carries more
   * than one.
   */
  function updateSurfaceValues(areas) {
    if (!areas) return;
    lastAreas = areas;
    clampSurfaces(state, areas);

    for (const root of dom.surfaces.querySelectorAll('.surface[data-surface]')) {
      const surface = root.dataset.surface;
      const info = areas[surface];
      if (!info) continue;
      const areaM2 = info.areaM2;
      const defaultName = materialName(DEFAULT_MATERIAL[surface]).toLowerCase();

      root.querySelector(':scope > summary .formula-chip').textContent = areaFormula(surface, info.cutM2);
      root.querySelector(':scope > summary .area-value').textContent = `${fixed(areaM2, 2)} m²`;

      const objects = objectsOn(state, surface);
      const claimed = objectFraction(state, areas, surface);

      for (const node of root.querySelectorAll(':scope > .surface-body > [data-patch]')) {
        const patch = node.dataset.patch;
        const range = node.querySelector('input[type="range"][id^="cov-"]');
        const valueOut = node.querySelector('.coverage-row .value');

        if (patch === 'base') {
          const a = state.assignments[surface] || { materialId: '', coverage: 1 };
          const pct = Math.round(clamp01(a.coverage ?? 1) * 100);
          const treated = (pct / 100) * areaM2;
          range.disabled = !a.materialId || claimed >= 1 - 1e-9;
          range.value = String(pct);
          range.setAttribute('aria-valuetext', `${fixed(treated, 2)} square metres of ${fixed(areaM2, 2)}`);
          valueOut.textContent = a.materialId ? `${pct}%  ${fixed(treated, 2)} m² treated` : '—';
          continue;
        }

        const o = objects.find((x) => `obj-${x.id}` === patch);
        if (!o) continue;
        const own = objectAreaM2(o, areaM2);
        if (o.category === 'phonoabsorbent') {
          const pct = Math.round(clamp01(o.coverage ?? 0) * 100);
          range.value = String(pct);
          range.setAttribute('aria-valuetext', `${fixed(own, 2)} square metres of ${fixed(areaM2, 2)}`);
          valueOut.textContent = `${pct}%  ${fixed(own, 2)} m²`;
          node.querySelector('.patch-title').textContent =
            `Phonoabsorbent · ${fixed(own, 2)} m²`;
        } else {
          node.querySelector('.patch-title').textContent =
            `${CATEGORY_NOUN[o.category]} · ${fixed(o.widthM, 2)} × ${fixed(o.heightM, 2)} m · ${fixed(own, 2)} m²`;
        }
      }

      const treated = treatedFraction(state, areas, surface);
      const untreatedM2 = Math.max(0, (1 - treated) * areaM2);
      const freeM2 = Math.max(0, (1 - claimed) * areaM2);

      const remainder = root.querySelector(':scope > .surface-body > .remainder');
      const parts = [];
      if (untreatedM2 > 1e-4) parts.push(`${fixed(untreatedM2, 2)} m² stays ${defaultName}.`);
      // The free figure is the objects' budget, so it is only worth stating
      // once there is an object competing for it. On a bare surface it would
      // read as a contradiction of the line above, which counts the finish.
      if (surfaceKind(surface) && objects.length) {
        parts.push(freeM2 > 1e-4
          ? `${fixed(freeM2, 2)} m² free for another object.`
          : 'Every square metre is claimed — free some before adding another object.');
      }
      remainder.textContent = parts.join(' ');

      const summary = root.querySelector(':scope > summary .surface-summary');
      const count = objects.length;
      const bits = [];
      if (count) bits.push(`${count} object${count === 1 ? '' : 's'}`);
      bits.push(treated > 1e-6 ? `${Math.round(treated * 100)}% treated` : 'untreated');
      summary.textContent = bits.join(' · ');
    }
  }

  return {
    setCatalog(next, failed) {
      catalog = next;
      catalogFailed = !!failed;
      surfaceKey = '';
      dom.catalogError.hidden = !failed;
      // A phonoabsorbent has no meaning without a material to be made of.
      dom.btnAddPhonoabsorbent.disabled = !catalog;
      if (catalog) {
        dom.absorptionEyebrow.textContent =
          `ABSORPTION · catalog ${catalog.version} · ${catalog.materials.length} materials`;
      }
    },
    /** Drop anything whose surface no longer exists on this room. */
    pruneAssignments(areas) {
      const gone = (surface) => !areas[surface] || !areas[surface].exists || areas[surface].areaM2 <= 0;
      for (const surface of Object.keys(state.assignments)) {
        if (gone(surface)) delete state.assignments[surface];
      }
      // Openings define DOOR and WINDOW, so their host always exists; a
      // phonoabsorbent's host is part of the shell and cannot vanish either.
      // The filter is here so a future surface that can disappear cannot leave
      // an object stranded on it.
      state.objects = state.objects.filter(
        (o) => o.category !== 'phonoabsorbent' || !gone(o.hostSurface));
      clampSurfaces(state, areas);
    },
    render(areas) {
      dom.objectsEmpty.hidden = state.objects.length > 0;
      renderSurfaces(areas);
      updateApertureValues();
    },
    syncDimensionInputs() {
      dom.inLx.value = state.room.lx.toFixed(2);
      dom.inLy.value = state.room.ly.toFixed(2);
      dom.inLz.value = state.room.lz.toFixed(2);
      dom.inFmax.value = String(state.fMaxHz);
    },
  };
}
