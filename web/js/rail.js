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
  WALLS, SURFACE_ORDER, HOSTABLE_SURFACES, DEFAULT_MATERIAL, MIN_PANEL_M,
  wallWidth, areaFormula, clampAperture, clampSurfaces, clamp01,
  makeAperture, makeAbsorber, hostCandidates, objectsOn, objectAreaM2, objectFraction,
  surfaceKind, treatedFraction, openFraction, openAreaM2,
  surfaceSpans, moveAbsorber, resizeAbsorber, rehostAbsorber, coverageFraction,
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

  // ── Choosing the surface ─────────────────────────────────────────────────
  //
  // Adding an object is two steps, not one: say what, then say WHERE. The app
  // used to decide the where on its own — the first wall a door fitted on, the
  // emptiest surface for a panel — which is a fine default and a terrible
  // answer to "put the window on wall C". So the Add button now opens a picker
  // of the surfaces that category can live on, and the object is created only
  // once one is chosen.
  //
  // Every candidate surface is listed even when it cannot take the object,
  // disabled and carrying the reason. A surface that vanishes from the list is
  // a surface the user goes looking for; one that says "no clear span left"
  // tells them what to fix.

  const ADD_BUTTONS = [
    ['door', dom.btnAddDoor],
    ['window', dom.btnAddWindow],
    ['phonoabsorbent', dom.btnAddPhonoabsorbent],
  ];
  let picking = null;   // the category whose picker is open, or null

  for (const [category, button] of ADD_BUTTONS) {
    if (!button) continue;
    button.setAttribute('aria-expanded', 'false');
    button.addEventListener('click', () => {
      // The same button closes what it opened, so it behaves like the
      // disclosure it now is.
      if (picking === category) closePicker({ focusButton: true });
      else openPicker(category);
    });
  }

  function openPicker(category) {
    if (!dom.objectPicker) {
      // No picker markup to draw into: fall back to the old one-click add
      // rather than leaving the button dead.
      placeObject(category, null);
      return;
    }
    picking = category;
    notice('');
    const noun = CATEGORY_NOUN[category].toLowerCase();
    const candidates = hostCandidates(state, lastAreas || {}, category);

    dom.objectPicker.replaceChildren(h('div', { class: 'picker' }, [
      h('p', { class: 'picker-title', id: 'object-picker-title', text: `Where does the ${noun} go?` }),
      h('div', { class: 'picker-options' }, candidates.map((c) => h('button', {
        type: 'button', class: 'picker-option', disabled: !c.ok || null,
        onclick: () => placeObject(category, c.surface),
      }, [
        h('span', { class: 'picker-option-name', text: surfaceName(c.surface) }),
        h('span', { class: 'picker-option-hint mono', text: c.hint }),
      ]))),
      h('button', {
        type: 'button', class: 'text-button', text: 'Cancel',
        onclick: () => closePicker({ focusButton: true }),
      }),
    ]));
    dom.objectPicker.hidden = false;
    syncAddButtons();

    const first = dom.objectPicker.querySelector('.picker-option:not([disabled])');
    if (first) first.focus();
  }

  function closePicker({ focusButton = false } = {}) {
    const was = picking;
    picking = null;
    if (dom.objectPicker) {
      dom.objectPicker.replaceChildren();
      dom.objectPicker.hidden = true;
    }
    syncAddButtons();
    if (!focusButton || !was) return;
    const entry = ADD_BUTTONS.find(([c]) => c === was);
    if (entry && entry[1]) entry[1].focus();
  }

  function syncAddButtons() {
    for (const [category, button] of ADD_BUTTONS) {
      if (button) button.setAttribute('aria-expanded', picking === category ? 'true' : 'false');
    }
  }

  // Escape leaves the picker the way it leaves every other transient thing.
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && picking) closePicker({ focusButton: true });
  });

  /**
   * Build the object on the surface that was chosen and attach it. `surface` is
   * null only when there is no picker to choose with, in which case the
   * factories fall back to picking a host themselves.
   */
  function placeObject(category, surface) {
    const areas = lastAreas || {};
    let made;
    if (category === 'phonoabsorbent') {
      const first = materialsFor('phonoabsorbent', null)[0];
      made = makeAbsorber(state, areas, first ? first.id : '', surface);
    } else {
      made = makeAperture(state, category, surface);
    }

    // A refusal is only reachable when the picker is stale — the room changed
    // under it — but it stays a real outcome, and saying so beats adding an
    // object that turns up shrunk to nothing or overlapping a door.
    if (!made) {
      const noun = CATEGORY_NOUN[category].toLowerCase();
      notice(surface
        ? `${surfaceName(surface)} has no room for a ${noun} any more. `
          + 'Move or resize what is on it, or pick another surface.'
        : `Nowhere left to put a ${noun}. Move or resize something, or make the `
          + 'room bigger, first.');
      return;
    }
    notice('');
    closePicker();
    addObject(made);
  }

  /** The one line under the Add buttons that says why a click did nothing. */
  function notice(text) {
    if (!dom.objectsNotice) return;
    dom.objectsNotice.textContent = text;
    dom.objectsNotice.hidden = !text;
  }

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

  /**
   * A surface's own finish is anything but a door leaf, a window leaf, or the
   * hole where one of them is not. `aperture` is excluded for a stronger reason
   * than the other two: a wall finished in free space is not a finish at all,
   * and offering it here would let a user delete a wall from a dropdown.
   */
  function finishMaterials(kind) {
    if (!catalog) return [];
    const list = catalog.materials.filter((m) => {
      const category = m.category || 'structural';
      return category !== 'door' && category !== 'window' && category !== 'aperture'
        && fitsSurface(m, kind);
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

  /**
   * How far an opening is standing open, 0 to 100%.
   *
   * A fraction rather than a toggle, because a door is routinely ajar and the
   * physics is linear in area: half a door open is half the door's area at
   * α = 1 and half of it still a leaf. A toggle would force that case to be
   * modelled as a second, smaller door, which is a worse lie than a slider.
   *
   * The readout is the open **area**, not just the percentage, because area is
   * what the calculation actually consumes: 50% of a 1.24 m² door is the same
   * 0.62 m² of free field however it was arrived at.
   */
  function openRow(o) {
    const rangeId = `open-obj-${o.id}`;
    const out = h('span', { class: 'value' });
    const range = h('input', {
      type: 'range', id: rangeId, min: '0', max: '100', step: '1',
      value: String(Math.round(openFraction(o) * 100)),
      oninput: (e) => {
        let pct = parseFloat(e.target.value);
        // Same snapping as every other fraction in this rail: shut, ajar, half,
        // wide open are the positions people actually mean.
        if (!shiftHeld) {
          for (const s of SNAP) if (Math.abs(pct - s) <= 6) { pct = s; break; }
        }
        e.target.value = String(pct);
        o.openFraction = pct / 100;
        updateOpenReadout(o, e.target.closest('[data-object]'));
        updateSurfaceValues(lastAreas);
        onChange({});
      },
    });
    return h('div', { class: 'coverage-row' }, [
      h('label', { for: rangeId, text: 'Open' }), range, out,
    ]);
  }

  /** The open slider's value, its accessible text, and the area it comes to. */
  function updateOpenReadout(o, root) {
    if (!root) return;
    const range = root.querySelector(`#open-obj-${o.id}`);
    if (!range) return;
    const pct = Math.round(openFraction(o) * 100);
    const open = openAreaM2(o);
    range.value = String(pct);
    range.setAttribute('aria-valuetext',
      pct === 0 ? 'shut' : `${pct} per cent open, ${fixed(open, 2)} square metres`);
    const out = range.parentNode.querySelector('.value');
    if (out) out.textContent = pct === 0 ? 'Shut' : `${pct}%  ${fixed(open, 2)} m² open`;
  }

  /**
   * What the two position controls are called on a given surface.
   *
   * A wall borrows the aperture's words, because it is the aperture's convention
   * exactly: offsetM from the left edge, sillM up from the floor. A floor or a
   * ceiling has neither a left edge in that sense nor a floor to measure from, so
   * the two numbers are named after the axes they run along and the wall they
   * start at — offsetM along Lx from the wall-B edge, sillM along Ly from the
   * wall-A edge. Calling either of them a "sill" on a floor would be nonsense.
   */
  function positionLabels(surface) {
    if (surface === 'FLOOR' || surface === 'CEILING') {
      return {
        u: 'Along Lx, from wall B', uText: 'metres from the wall B edge',
        v: 'Along Ly, from wall A', vText: 'metres from the wall A edge',
      };
    }
    return {
      u: 'From the left', uText: 'metres from the left edge',
      v: 'Height above the floor', vText: 'metres above the floor',
    };
  }

  /** How far a panel can travel on one axis: the surface, less its own size. */
  function travel(o, axis) {
    const { spanU, spanV } = surfaceSpans(state.room, o.hostSurface);
    return axis === 'u'
      ? Math.max(0, spanU - o.widthM)
      : Math.max(0, spanV - o.heightM);
  }

  /**
   * Every panel's inputs, sliders and readouts, rewritten from state — the twin
   * of updateApertureValues, and for the same reason: the range a position may
   * take depends on the panel's own size and on the room, so both maxima have to
   * be recomputed whenever either changes. The size itself can change under the
   * user too, when a smaller room clamps the panel, so the width and height
   * inputs are resynced — except the focused one, which may be mid-typing and is
   * snapped by its own onchange on commit.
   */
  function updateAbsorberValues() {
    for (const o of state.objects) {
      if (o.category !== 'phonoabsorbent') continue;
      const root = dom.surfaces.querySelector(`[data-object="${o.id}"]`);
      if (!root) continue;
      for (const [axis, dim] of [['u', 'widthM'], ['v', 'heightM']]) {
        const input = root.querySelector(`#abs-${o.id}-${axis}`);
        if (input && input !== document.activeElement) input.value = o[dim].toFixed(2);
      }
      const labels = positionLabels(o.hostSurface);
      for (const [axis, pos, text] of [['u', 'offsetM', labels.uText], ['v', 'sillM', labels.vText]]) {
        const range = root.querySelector(`#abs-${o.id}-${axis}-pos`);
        if (!range) continue;
        const max = travel(o, axis);
        range.max = String(Math.max(0.01, max));
        // A panel that fills its surface on one axis has nowhere to go on it.
        range.disabled = max <= 1e-6 || !!o.unplaced;
        range.value = String(o[pos]);
        range.setAttribute('aria-valuetext', `${fixed(o[pos], 2)} ${text}`);
        const out = range.parentNode.querySelector('.value');
        if (out) out.textContent = `${fixed(o[pos], 2)} m`;
      }
    }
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

    // Taking an object away is as ordinary as adding one, so it gets a real
    // button on the patch's header row rather than a text link buried under
    // three sliders. It reads "Delete" beside the thing it deletes, and its
    // accessible name says which one — "Delete" alone, repeated once per
    // object, tells a screen-reader user nothing.
    const remove = h('button', {
      type: 'button', class: 'patch-delete', text: 'Delete',
      'aria-label': `Delete this ${noun.toLowerCase()}`,
      onclick: () => {
        state.objects = state.objects.filter((x) => x.id !== o.id);
        if (picking) closePicker();
        notice('');
        onStructureChange();
      },
    });

    const head = h('div', { class: 'patch-head' }, [title, remove]);

    if (o.category === 'phonoabsorbent') {
      const absId = `abs-${o.id}`;
      const hostSelect = h('select', {
        id: `host-${idBase}`,
        oninput: (e) => {
          const to = e.target.value;
          if (to === o.hostSurface) return;
          if (!rehostAbsorber(state, o, to)) {
            // The panel is unchanged, so the select has to be put back: it is
            // showing a surface the panel is not on.
            e.target.value = o.hostSurface;
            notice(`${surfaceName(to)} has no room for a panel that size. `
              + 'Make it smaller, or free some of that surface first.');
            return;
          }
          notice('');
          expanded.add(o.hostSurface);
          onStructureChange();
          revealSurface(o.hostSurface);
        },
      }, HOSTABLE_SURFACES.map((s) => h('option', {
        value: s, selected: s === o.hostSurface, text: surfaceName(s),
      })));

      // The panel's own size, in the same metres a door is measured in — this is
      // what replaced the coverage slider. Coverage is still shown, under the
      // title, but as a read-out derived from w · h and the host's area.
      const panelSize = (axis, dim, label) => h('input', {
        type: 'number', id: `${absId}-${axis}`, step: '0.01', min: String(MIN_PANEL_M),
        value: o[dim].toFixed(2), inputmode: 'decimal',
        oninput: (e) => {
          const v = parseFloat(e.target.value);
          if (!Number.isFinite(v) || v <= 0) return;
          // Resizing re-clamps the position in the same call: a panel grown
          // against the far edge slides back rather than hanging off it, and one
          // grown into a door stops at the casing.
          resizeAbsorber(state, o, axis, v);
          updateAbsorberValues();
          updateSurfaceValues(lastAreas);
          onChange({});
        },
        // The box is left alone WHILE it is being typed into — rewriting on every
        // keystroke turns "1." into "1.00" under the cursor — but on commit it is
        // snapped back to what the model actually took. Ask for a 99 m panel and
        // the box has to end up saying the width the wall could give you, not the
        // one you asked for.
        onchange: (e) => { e.target.value = o[dim].toFixed(2); },
        'aria-label': label,
      });

      const labels = positionLabels(o.hostSurface);
      const posSlider = (axis, dim, pos, label, valueText) => {
        const out = h('span', { class: 'value', text: `${fixed(o[pos], 2)} m` });
        const range = h('input', {
          type: 'range', id: `${absId}-${axis}-pos`, min: '0', step: '0.01',
          max: String(Math.max(0.01, travel(o, axis))),
          value: String(o[pos]),
          'aria-valuetext': `${fixed(o[pos], 2)} ${valueText}`,
          oninput: (e) => {
            // The slider proposes; moveAbsorber decides. Its own width and
            // height are what the clamp is against, so the far edge stops at the
            // surface edge or at whatever is in the way.
            moveAbsorber(state, o, axis, parseFloat(e.target.value));
            updateAbsorberValues();
            onChange({});
          },
        });
        return h('div', { class: 'aperture-slider' }, [
          h('label', { for: `${absId}-${axis}-pos`, text: label }),
          h('div', { class: 'slider-row' }, [range, out]),
        ]);
      };

      return h('div', { class: 'patch', 'data-patch': idBase, 'data-object': String(o.id) }, [
        head,
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `host-${idBase}`, text: 'On' }), hostSelect,
        ]),
        h('div', { class: 'aperture-cell' }, [
          h('label', { for: `mat-${idBase}`, text: 'Type' }), typeSelect,
        ]),
        // Where a panel sits is the one thing on this page that looks like it
        // ought to matter and does not. Said here, beside the controls that move
        // it, rather than only in the note at the top of the section.
        h('p', {
          class: 'remainder',
          text: 'Area is what is modelled — not where the panel sits. Real rooms '
            + 'reward corner placement; this model cannot show that.',
        }),
        h('div', { class: 'aperture-grid' }, [
          h('div', { class: 'aperture-cell' }, [
            h('label', { for: `${absId}-u`, text: 'Width (m)' }),
            panelSize('u', 'widthM', 'Panel width in metres'),
          ]),
          h('div', { class: 'aperture-cell' }, [
            h('label', { for: `${absId}-v`, text: 'Height (m)' }),
            panelSize('v', 'heightM', 'Panel height in metres'),
          ]),
        ]),
        posSlider('u', 'widthM', 'offsetM', labels.u, labels.uText),
        posSlider('v', 'heightM', 'sillM', labels.v, labels.vText),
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
      head,
      h('div', { class: 'aperture-cell' }, [
        h('label', { for: `mat-${idBase}`, text: 'Type' }), typeSelect,
      ]),
      openRow(o),
      // The honest limits of what the two controls above actually do. Position
      // is drawn and not modelled, and neither is which way a leaf swings or
      // where it ends up once it has swung: only the open area reaches the
      // calculation, where it counts as free field, α = 1 in every band.
      h('p', {
        class: 'remainder',
        text: 'Open area is what is modelled — not the swing, not the position.',
      }),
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
      // The open area is a fraction of w·h, so resizing the opening moves it.
      updateOpenReadout(o, root);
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
          // Coverage lives here now: a percentage of the host surface, computed
          // from the panel's size rather than stored as the size. Same number the
          // slider used to set, arrived at from the other direction.
          const pct = Math.round(coverageFraction(o, areaM2) * 100);
          node.querySelector('.patch-title').textContent = o.unplaced
            ? `Phonoabsorbent · ${fixed(o.widthM, 2)} × ${fixed(o.heightM, 2)} m · nowhere to put it`
            : `Phonoabsorbent · ${fixed(o.widthM, 2)} × ${fixed(o.heightM, 2)} m · ${fixed(own, 2)} m² · ${pct}% of the surface`;
        } else {
          node.querySelector('.patch-title').textContent =
            `${CATEGORY_NOUN[o.category]} · ${fixed(o.widthM, 2)} × ${fixed(o.heightM, 2)} m · ${fixed(own, 2)} m²`;
          updateOpenReadout(o, node);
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
      updateAbsorberValues();
    },
    syncDimensionInputs() {
      dom.inLx.value = state.room.lx.toFixed(2);
      dom.inLy.value = state.room.ly.toFixed(2);
      dom.inLz.value = state.room.lz.toFixed(2);
      dom.inFmax.value = String(state.fMaxHz);
    },
  };
}
