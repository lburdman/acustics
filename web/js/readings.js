// The two readings below the workbench: what resonates (modal, low frequency)
// and how long it rings (statistical, high frequency), separated by the
// Schroeder band. The two are different physical models and are never blended.

import { fixed, ms, bandLabel, modeIndex, modeType } from './format.js';

const MOBILE = window.matchMedia('(max-width: 759px)');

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

/**
 * Pairs of modes the core flagged as overlapping that also sit next to each
 * other in the list, which is where the bracket device can be drawn. The
 * tightest of them is the room's worst overlap and is the one that carries the
 * label.
 */
function adjacentOverlaps(modes, overlaps) {
  const index = new Map();
  modes.forEach((m, i) => index.set(`${m.nx},${m.ny},${m.nz}`, i));
  const pairs = [];
  for (const o of overlaps || []) {
    const a = index.get(`${o.a.nx},${o.a.ny},${o.a.nz}`);
    const b = index.get(`${o.b.nx},${o.b.ny},${o.b.nz}`);
    if (a === undefined || b === undefined) continue;
    if (Math.abs(a - b) !== 1) continue;
    pairs.push({ top: Math.min(a, b), bottom: Math.max(a, b), deltaPct: o.deltaPct });
  }
  pairs.sort((p, q) => p.deltaPct - q.deltaPct);
  return pairs;
}

export function createReadings(dom, { onSelectMode }) {
  let modeKey = '';
  let rows = [];
  let overlapLabel = null;
  let bandKey = '';
  let lastData = null;

  // Crossing the breakpoint transposes the band table, which has to happen even
  // if no new analysis arrives.
  MOBILE.addEventListener('change', () => {
    bandKey = '';
    if (lastData) renderBandTable(lastData);
  });

  // The row elements are rebuilt only when the list of modes changes, so that
  // keyboard focus survives everything else. What a row says is rewritten on
  // every analysis: a new room often keeps the same modes in the same order.
  function buildRows(modes) {
    rows = [];
    dom.modelist.replaceChildren();

    modes.forEach((m, i) => {
      const button = h('button', {
        type: 'button', class: `mode-row is-${modeType(m)}`,
        onclick: () => onSelectMode(i),
        onkeydown: (e) => {
          if (e.key === 'ArrowDown' && i + 1 < modes.length) { e.preventDefault(); onSelectMode(i + 1, true); }
          if (e.key === 'ArrowUp' && i > 0) { e.preventDefault(); onSelectMode(i - 1, true); }
        },
      }, [
        h('span', { class: 'col-gutter', 'aria-hidden': 'true' }),
        h('span', { class: 'col-n', text: modeIndex(m) }),
        h('span', { class: 'col-hz' }),
        h('span', { class: 'col-type', text: modeType(m) }),
        h('span', { class: 'col-w' }),
        h('span', { class: 'col-df' }),
        h('span', { class: 'col-ring' }),
      ]);
      dom.modelist.appendChild(h('li', {}, [button]));
      rows.push(button);
    });
  }

  /** The overlap brackets, the Δ% label under the worst pair, and the note. */
  function renderOverlaps(modes, overlaps) {
    const pairs = adjacentOverlaps(modes, overlaps);
    const worst = pairs[0] || null;
    const tops = new Set(pairs.map((p) => p.top));
    const bottoms = new Set(pairs.map((p) => p.bottom));

    rows.forEach((button, i) => {
      const li = button.parentNode;
      li.classList.toggle('is-pair-top', tops.has(i));
      li.classList.toggle('is-pair-bottom', bottoms.has(i));
      li.classList.toggle('is-worst', !!worst && (i === worst.top || i === worst.bottom));
    });

    if (overlapLabel) overlapLabel.remove();
    overlapLabel = null;
    if (worst) {
      overlapLabel = h('li', {
        class: 'overlap-label',
        text: `Δ ${fixed(worst.deltaPct, 1)}% → one peak`,
      });
      rows[worst.bottom].parentNode.after(overlapLabel);
    }

    dom.overlapNote.hidden = pairs.length === 0;
    if (pairs.length) {
      dom.overlapNote.textContent =
        `Modes within 5% of each other don't arrive as two events. They sum into one peak — `
        + `this room's loudest problem. The core flagged ${overlaps.length} such pairs here; `
        + `the bracket marks every one that lands on neighbouring rows.`;
    }
  }

  function renderModeList(data, selectedIndex) {
    const modes = data.modes || [];
    const damping = data.modeDamping || [];
    const key = modes.map((m) => `${m.nx}.${m.ny}.${m.nz}`).join('|');

    if (key !== modeKey) {
      modeKey = key;
      buildRows(modes);
    }

    modes.forEach((m, i) => {
      const button = rows[i];
      button.setAttribute('aria-pressed', String(i === selectedIndex));
      button.setAttribute('aria-label',
        `Mode ${modeIndex(m)}, ${fixed(m.freqHz, 2)} hertz, ${modeType(m)}`);
      button.querySelector('.col-hz').textContent = fixed(m.freqHz, 2);
      button.querySelector('.col-w').textContent = fixed(m.energyWeight, 2);

      const d = damping[i];
      if (!d) return;
      const dagger = d.outOfBandRange ? '†' : '';
      button.querySelector('.col-df').textContent = `${fixed(d.bandwidthHz, 2)}${dagger}`;
      button.querySelector('.col-ring').textContent = `${ms(d.tauS)}${dagger}`;
    });

    renderOverlaps(modes, data.overlaps);

    dom.modelistEmpty.hidden = modes.length > 0;
    renderBandFootnote(data);
  }

  function renderBandFootnote(data) {
    const damping = data.modeDamping || [];
    const low = damping.find((d) => d.outOfBandRange && d.band === 0);
    const high = damping.find((d) => d.outOfBandRange && d.band === 5);
    if (!low && !high) { dom.bandFootnote.hidden = true; return; }

    const parts = [];
    if (low) {
      parts.push(
        `† Below 88 Hz the catalog has no absorption data, so these modes borrow the `
        + `125 Hz band's decay (${fixed(low.rt60S, 2)} s). For a room this size that is most `
        + `of the modal range, not an edge case.`);
    }
    if (high) {
      parts.push(
        `† Above 5657 Hz the modes borrow the 4 kHz band's decay `
        + `(${fixed(high.rt60S, 2)} s) for the same reason.`);
    }
    dom.bandFootnote.textContent = parts.join(' ');
    dom.bandFootnote.hidden = false;
  }

  function renderBandTable(data) {
    const bands = [125, 250, 500, 1000, 2000, 4000];
    const sabine = data.rt60.sabine;
    const eyring = data.rt60.eyring;
    // One fixed scale shared by both methods, so Sabine and Eyring stay
    // comparable at a glance.
    const scale = Math.max(...sabine, ...eyring, 1e-6);
    const mobile = MOBILE.matches;
    const key = mobile ? 'mobile' : 'wide';

    if (key !== bandKey) {
      bandKey = key;
      dom.bandHead.replaceChildren();
      dom.bandBody.replaceChildren();
      if (mobile) {
        dom.bandHead.append(
          h('th', { scope: 'col', text: 'band' }),
          h('th', { scope: 'col', text: 'Sabine' }),
          h('th', { scope: 'col', text: 'Eyring' }),
        );
        for (const hz of bands) {
          dom.bandBody.appendChild(h('tr', { 'data-band': String(hz) }, [
            h('th', { scope: 'row', text: `${bandLabel(hz)} Hz` }),
            h('td', { class: 'cell-sabine' }),
            h('td', { class: 'cell-eyring' }),
          ]));
        }
      } else {
        dom.bandHead.appendChild(h('th', { scope: 'col', text: 'band' }));
        for (const hz of bands) dom.bandHead.appendChild(h('th', { scope: 'col', text: bandLabel(hz) }));
        for (const method of ['Sabine', 'Eyring']) {
          const tr = h('tr', { 'data-method': method }, [h('th', { scope: 'row', text: method })]);
          for (const hz of bands) tr.appendChild(h('td', { 'data-band': String(hz) }));
          dom.bandBody.appendChild(tr);
        }
      }
    }

    const put = (cell, value) => {
      cell.replaceChildren(
        h('span', { class: 'bar', style: `width:${Math.max(0, Math.min(1, value / scale)) * 100}%` }),
        h('span', { class: 'val', text: fixed(value, 2) }),
      );
    };

    if (mobile) {
      bands.forEach((hz, i) => {
        const tr = dom.bandBody.querySelector(`[data-band="${hz}"]`);
        put(tr.querySelector('.cell-sabine'), sabine[i]);
        put(tr.querySelector('.cell-eyring'), eyring[i]);
      });
    } else {
      const rowsByMethod = { Sabine: sabine, Eyring: eyring };
      for (const [method, values] of Object.entries(rowsByMethod)) {
        const tr = dom.bandBody.querySelector(`[data-method="${method}"]`);
        bands.forEach((hz, i) => put(tr.querySelector(`[data-band="${hz}"]`), values[i]));
      }
    }
  }

  return {
    /**
     * @param {object} data      the current analysis
     * @param {object} untreated the same room with nothing treated
     */
    render(data, untreated, selectedIndex) {
      lastData = data;
      const fs = data.schroederHz;
      dom.modalEyebrow.textContent = `MODAL MODEL · valid below ${fixed(fs, 0)} Hz`;
      dom.statsEyebrow.textContent = `STATISTICAL MODEL · valid above ${fixed(fs, 0)} Hz`;

      const c = data.modeCounts;
      dom.census.textContent =
        `${c.total} modes below ${fixed(data.fMaxHz, 0)} Hz — ${c.axial} axial, `
        + `${c.tangential} tangential, ${c.oblique} oblique.`;

      dom.modelistEmpty.textContent =
        `No modes below ${fixed(data.fMaxHz, 0)} Hz. Raise the modal ceiling.`;

      renderModeList(data, selectedIndex);
      renderBandTable(data);

      // The Schroeder boundary. The untreated value stays visible when
      // treatment moves it: watching f_s fall is how the user learns that
      // treatment shrinks the modal regime itself.
      const fsUntreated = untreated ? untreated.schroederHz : fs;
      dom.schroederValue.textContent = `f_s = ${fixed(fsUntreated, 0)} Hz`;
      const moved = Math.abs(fsUntreated - fs) > 0.5;
      dom.schroederTreated.hidden = !moved;
      if (moved) dom.schroederTreated.textContent = `${fixed(fs, 0)} Hz treated`;

      dom.rtMidSabine.textContent = `${fixed(data.rtMid.sabine, 3)} s`;
      dom.rtMidEyring.textContent = `${fixed(data.rtMid.eyring, 3)} s`;
      dom.volume.textContent = `${fixed(data.volumeM3, 3)} m³`;
      dom.area.textContent = `${fixed(data.totalAreaM2, 3)} m²`;

      const p = data.proportion;
      const ratios = p.ratios.map((r) => fixed(r, 3)).join(' : ');
      // Bolt is a screen, not a certificate (ADR 0011), and the wording says so.
      const bolt = p.boltOk
        ? 'inside the Bolt envelope'
        : 'OUTSIDE the Bolt envelope: the dimensions are too close to each other, so modes pile up';
      const bonello = p.bonelloOk
        ? 'Modal count never decreases with frequency (Bonello satisfied)'
        : 'Modal count DECREASES somewhere as frequency rises (Bonello violated) — a gap in the low-end response';
      dom.proportion.textContent = `Ratios ${ratios} — ${bolt}. ${bonello}.`;

      dom.footer.textContent =
        `Catalog ${data.catalogVersion} · c = ${fixed(data.speedOfSoundMps, 1)} m/s · `
        + `Sabine and Eyring computed separately, never blended · `
        + `${c.total} modes enumerated to ${fixed(data.fMaxHz, 0)} Hz.`;
    },

    setSelected(index) {
      rows.forEach((button, i) => {
        button.setAttribute('aria-pressed', String(i === index));
      });
    },

    focusRow(index) {
      if (rows[index]) rows[index].focus();
    },

    scrollRowIntoView(index) {
      if (rows[index]) rows[index].scrollIntoView({ block: 'nearest' });
    },

    /** Grey out readings that no longer describe the room on screen. */
    setStale(stale) {
      for (const node of [dom.zoneModal, dom.zoneStats, dom.schroeder]) {
        node.classList.toggle('is-stale', !!stale);
      }
    },
  };
}
