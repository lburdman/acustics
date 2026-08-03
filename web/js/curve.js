// The modal response curve.
//
// Every input to the sum comes off the wire: the mode frequency, its energy
// weight, and its half-power bandwidth. Δf is NOT recomputed here — the core
// derives it as 2.2/RT60 from the Eyring value of the octave band containing
// the mode (ADR 0017), and recomputing it client-side from Sabine would
// silently blend the two methods.
//
// Peak frequencies never move. Absorption changes bandwidthHz and tauS and
// nothing else; the eigenfrequencies come from the dimensions and c alone. A
// curve that slid its peaks sideways when a material changed would be showing
// something that does not happen.

const SAMPLES = 480;
const DB_TOP = 12;
const DB_BOTTOM = -24;
const HEADROOM_DB = 6;   // axis room kept above the untreated room's tallest peak
const LABEL_GAP_PX = 104; // minimum horizontal separation between peak labels
const FLAG_ZONE_PX = 250; // right-edge strip the off-chart Schroeder flag occupies
const PAD = { left: 46, right: 18, top: 16, bottom: 32 };
const SVG_NS = 'http://www.w3.org/2000/svg';
const TICKS = [20, 30, 50, 63, 100, 125, 200, 250, 300, 400, 500, 630, 800, 1000];

function el(name, attrs, text) {
  const node = document.createElementNS(SVG_NS, name);
  for (const [k, v] of Object.entries(attrs || {})) node.setAttribute(k, v);
  if (text !== undefined) node.textContent = text;
  return node;
}

/** The frequency grid the curve is always sampled on, so paths interpolate. */
function frequencies(fMaxHz) {
  const out = new Float64Array(SAMPLES);
  const lo = Math.log(20);
  const hi = Math.log(Math.max(25, fMaxHz));
  for (let i = 0; i < SAMPLES; i++) out[i] = Math.exp(lo + ((hi - lo) * i) / (SAMPLES - 1));
  return out;
}

/**
 * L(f) = 10·log10( Σᵢ wᵢ · (Δfᵢ/2)² / ((f − fᵢ)² + (Δfᵢ/2)²) ), before the
 * reference is subtracted. wᵢ is modes[i].energyWeight and Δfᵢ is
 * modeDamping[i].bandwidthHz.
 */
function rawCurve(freqs, modes, damping) {
  const out = new Float64Array(freqs.length);
  const half = new Float64Array(modes.length);
  for (let m = 0; m < modes.length; m++) {
    const bw = damping[m] ? damping[m].bandwidthHz : 0;
    half[m] = Math.max(bw, 1e-6) / 2;
  }
  for (let i = 0; i < freqs.length; i++) {
    const f = freqs[i];
    let sum = 0;
    for (let m = 0; m < modes.length; m++) {
      const d = f - modes[m].freqHz;
      const h2 = half[m] * half[m];
      sum += modes[m].energyWeight * (h2 / (d * d + h2));
    }
    out[i] = 10 * Math.log10(Math.max(sum, 1e-12));
  }
  return out;
}

export function createCurve(svg, { reducedMotion = () => false } = {}) {
  let width = 800;
  let height = 260;
  let displayed = null;   // the dB series currently drawn
  let target = null;
  let animStart = 0;
  let animFrom = null;
  let raf = 0;
  let last = null;        // the most recent update payload

  const ro = new ResizeObserver(() => {
    const rect = svg.getBoundingClientRect();
    const w = Math.max(320, Math.round(rect.width));
    const h = Math.max(180, Math.round(rect.height));
    if (w === width && h === height) return;
    width = w; height = h;
    if (last) draw(last);
  });
  ro.observe(svg);

  function x(f, fMaxHz) {
    const lo = Math.log(20);
    const hi = Math.log(Math.max(25, fMaxHz));
    const t = (Math.log(f) - lo) / (hi - lo);
    return PAD.left + t * (width - PAD.left - PAD.right);
  }

  function y(db) {
    const t = (DB_TOP - db) / (DB_TOP - DB_BOTTOM);
    return PAD.top + Math.min(1, Math.max(0, t)) * (height - PAD.top - PAD.bottom);
  }

  function pathFor(series, fMaxHz, freqs) {
    let d = '';
    for (let i = 0; i < series.length; i++) {
      d += `${i === 0 ? 'M' : 'L'}${x(freqs[i], fMaxHz).toFixed(2)} ${y(series[i]).toFixed(2)}`;
      if (i < series.length - 1) d += ' ';
    }
    return d;
  }

  function draw(payload) {
    last = payload;
    const { fMaxHz, ghost, schroederHz, empty } = payload;
    svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
    svg.replaceChildren(
      el('title', { id: 'curve-title' }, 'Modal response curve'),
      el('desc', { id: 'curve-desc' },
        'Relative level in decibels against frequency on a logarithmic axis. '
        + 'Every peak and its width is also listed in the mode table beside this chart.'),
    );

    const plotL = PAD.left;
    const plotR = width - PAD.right;
    const plotT = PAD.top;
    const plotB = height - PAD.bottom;

    // dB gridlines every 6 dB.
    for (let db = DB_BOTTOM; db <= DB_TOP; db += 6) {
      const yy = y(db);
      svg.appendChild(el('line', {
        class: db === 0 ? 'zero' : 'grid', x1: plotL, x2: plotR, y1: yy, y2: yy,
      }));
      svg.appendChild(el('text', {
        class: 'tick-label', x: plotL - 6, y: yy + 4, 'text-anchor': 'end',
      }, db > 0 ? `+${db}` : `${db}`.replace('-', '−')));
    }
    svg.appendChild(el('text', { class: 'tick-label', x: plotL - 6, y: plotT - 5, 'text-anchor': 'end' }, 'dB'));

    // Frequency ticks.
    for (const f of TICKS) {
      if (f < 20 || f > fMaxHz + 1e-9) continue;
      const xx = x(f, fMaxHz);
      svg.appendChild(el('line', { class: 'grid', x1: xx, x2: xx, y1: plotT, y2: plotB }));
      svg.appendChild(el('text', { class: 'tick-label', x: xx, y: plotB + 16, 'text-anchor': 'middle' }, `${f}`));
    }
    svg.appendChild(el('text', {
      class: 'tick-label', x: plotR, y: plotB + 28, 'text-anchor': 'end',
    }, 'Hz'));
    svg.appendChild(el('line', { class: 'axis', x1: plotL, x2: plotL, y1: plotT, y2: plotB }));
    svg.appendChild(el('line', { class: 'axis', x1: plotL, x2: plotR, y1: plotB, y2: plotB }));

    if (empty) {
      svg.appendChild(el('text', {
        class: 'tick-label', x: (plotL + plotR) / 2, y: (plotT + plotB) / 2, 'text-anchor': 'middle',
      }, `No modes to plot below ${Math.round(fMaxHz)} Hz.`));
      return;
    }

    const freqs = payload.freqs;
    if (ghost) svg.appendChild(el('path', { class: 'path-ghost', d: pathFor(ghost, fMaxHz, freqs) }));
    const nowPath = el('path', { class: 'path-now', d: pathFor(displayed || payload.series, fMaxHz, freqs) });
    svg.appendChild(nowPath);
    payload.nowPath = nowPath;

    // The Schroeder rule, or — when it sits above the modal ceiling, which is
    // this room's normal state — a flag pinned to the right edge instead of a
    // rule clipped to the axis implying a boundary that is not there.
    let offChartFlag = false;
    if (Number.isFinite(schroederHz)) {
      if (schroederHz <= fMaxHz) {
        const xs = x(schroederHz, fMaxHz);
        svg.appendChild(el('line', { class: 'schroeder-rule', x1: xs, x2: xs, y1: plotT, y2: plotB }));
        svg.appendChild(el('text', {
          class: 'peak-label', x: xs - 5, y: plotB - 6, 'text-anchor': 'end',
        }, `f_s ${Math.round(schroederHz)} Hz`));
      } else {
        offChartFlag = true;
        const fy = plotT + 14;
        svg.appendChild(el('line', {
          class: 'schroeder-rule', x1: plotR, x2: plotR, y1: fy - 10, y2: fy + 22,
        }));
        const flag = el('text', { class: 'peak-label', x: plotR - 6, y: fy, 'text-anchor': 'end' });
        flag.appendChild(el('tspan', { x: plotR - 6, dy: 0 }, `f_s = ${Math.round(schroederHz)} Hz, above this chart —`));
        flag.appendChild(el('tspan', { x: plotR - 6, dy: 15 }, 'every peak here is in the modal regime.'));
        svg.appendChild(flag);
      }
    }

    // The five tallest peaks carry a label. Peaks that fall closer together
    // than a label is wide are named in one label — `63.5 + 65.2` — rather than
    // stacked on top of each other or silently dropped.
    const placed = [];
    for (const cand of payload.peakCandidates || []) {
      const px = x(cand.f, fMaxHz);
      // A label that would run off the plot is worse than no label.
      if (px < plotL + 44 || px > plotR - 62) continue;
      if (offChartFlag && px > plotR - FLAG_ZONE_PX) continue;
      const near = placed.find((q) => Math.abs(q.px - px) < LABEL_GAP_PX);
      if (near) {
        for (const f of cand.freqs) if (!near.freqs.includes(f)) near.freqs.push(f);
        near.db = Math.max(near.db, cand.db);
        continue;
      }
      if (placed.length >= 5) continue;
      placed.push({ px, db: cand.db, freqs: [...cand.freqs] });
    }

    for (const label of placed) {
      label.freqs.sort((a, b) => a - b);
      const shown = label.freqs.slice(0, 2).map((f) => f.toFixed(1)).join(' + ');
      const more = label.freqs.length > 2 ? ` +${label.freqs.length - 2}` : '';
      svg.appendChild(el('text', {
        class: 'peak-label', x: label.px, y: Math.max(plotT + 10, y(label.db) - 7),
        'text-anchor': 'middle',
      }, shown + more));
    }
  }

  /** Peak candidates, tallest first, with a merged pair labelled once. */
  function peakCandidates(series, freqs, modes, damping) {
    const peaks = [];
    for (let i = 1; i < series.length - 1; i++) {
      if (series[i] >= series[i - 1] && series[i] > series[i + 1]) {
        peaks.push({ i, db: series[i], f: freqs[i] });
      }
    }
    peaks.sort((a, b) => b.db - a.db);
    const used = new Set();
    const out = [];
    for (const p of peaks.slice(0, 24)) {
      const near = [];
      for (let m = 0; m < modes.length; m++) {
        const bw = damping[m] ? damping[m].bandwidthHz : 1;
        if (Math.abs(modes[m].freqHz - p.f) <= Math.max(bw, 1.2)) near.push(modes[m].freqHz);
      }
      if (!near.length) near.push(p.f);
      near.sort((a, b) => a - b);
      const key = near.map((f) => f.toFixed(1)).join('+');
      if (used.has(key)) continue;
      used.add(key);
      out.push({ f: p.f, db: p.db, freqs: near });
    }
    return out;
  }

  function animate() {
    raf = 0;
    if (!target || !last || !last.nowPath) return;
    const dur = 320;
    const t = Math.min(1, (performance.now() - animStart) / dur);
    const k = 1 - Math.pow(1 - t, 3);
    const out = new Float64Array(target.length);
    for (let i = 0; i < target.length; i++) out[i] = animFrom[i] + (target[i] - animFrom[i]) * k;
    displayed = out;
    last.nowPath.setAttribute('d', pathFor(displayed, last.fMaxHz, last.freqs));
    if (t < 1) raf = requestAnimationFrame(animate);
  }

  return {
    /**
     * @param {object} p
     * @param {Array}  p.modes       modes[] from the current analysis
     * @param {Array}  p.damping     modeDamping[], parallel to modes
     * @param {Array}  p.ghostModes  modes[] from the baseline analysis, always
     *                               present: the same shell on its default
     *                               finishes with every phonoabsorbent removed
     * @param {Array}  p.ghostDamping modeDamping[] from the baseline analysis
     */
    update({ modes, damping, ghostModes, ghostDamping, fMaxHz, schroederHz }) {
      const freqs = frequencies(fMaxHz);
      if (!modes || !modes.length) {
        displayed = null; target = null;
        draw({ fMaxHz, empty: true, freqs });
        return;
      }

      // The reference is taken from the untreated curve and shared with the
      // treated one, so treatment alone never re-zeroes the axis and hides the
      // very change the chart exists to show. It is re-derived on every update
      // because the untreated curve itself moves when the room or the modal
      // ceiling does; freezing it at the first analysis would leave the axis
      // describing a room the user has since resized. The copy under the chart
      // says exactly this — the two must not drift apart again.
      //
      // It puts the untreated room's tallest peak at +6 dB rather than at the
      // top of the axis, leaving HEADROOM_DB of room above it. Absorbing the
      // bass merges neighbouring peaks, and merged peaks sum: the treated curve
      // is the taller one. Spending the headroom upward and clipping the deep
      // valleys instead is the right trade, because the valleys between razor
      // peaks carry no information and the merged hump is the whole lesson.
      //
      // ghostModes is always supplied by the caller. It is never defaulted to
      // `modes`: that collapse drew the ghost exactly under the live path and
      // made an absent baseline look like an identical one.
      const ghostRaw = rawCurve(freqs, ghostModes, ghostDamping);
      let ref = -Infinity;
      for (const v of ghostRaw) if (v > ref) ref = v;
      ref -= DB_TOP - HEADROOM_DB;

      const ghost = Float64Array.from(ghostRaw, (v) => v - ref);
      const series = Float64Array.from(rawCurve(freqs, modes, damping), (v) => v - ref);

      const payload = {
        fMaxHz, schroederHz, freqs, series, ghost,
        peakCandidates: peakCandidates(series, freqs, modes, damping),
      };

      if (!displayed || displayed.length !== series.length || reducedMotion()) {
        displayed = series;
        target = null;
        draw(payload);
        return;
      }
      animFrom = displayed;
      target = series;
      animStart = performance.now();
      draw(payload);
      if (raf) cancelAnimationFrame(raf);
      raf = requestAnimationFrame(animate);
    },

    setLoading(loading) {
      svg.classList.toggle('is-loading', !!loading);
    },
  };
}
