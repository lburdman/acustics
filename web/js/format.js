// Number and string formatting. Nothing here computes anything physical; it
// only decides how many digits a value is shown to.

/** Fixed-point with a real minus sign, so a negative reads correctly in mono. */
export function fixed(value, digits = 2) {
  if (!Number.isFinite(value)) return '—';
  return value.toFixed(digits).replace('-', '−');
}

/** Seconds rendered as whole milliseconds. */
export function ms(seconds) {
  if (!Number.isFinite(seconds)) return '—';
  return `${Math.round(seconds * 1000)}`;
}

/** Octave-band centre frequency as a short label: 125, 250, 500, 1k, 2k, 4k. */
export function bandLabel(hz) {
  return hz >= 1000 ? `${hz / 1000}k` : `${hz}`;
}

/** "1 0 0" — the mode index triple as the page always writes it. */
export function modeIndex(mode) {
  return `${mode.nx} ${mode.ny} ${mode.nz}`;
}

/** "axial" / "tangential" / "oblique". */
export function modeType(mode) {
  return String(mode.type || '').toLowerCase();
}

/** Current wall-clock time as HH:MM, for the status chip. */
export function clock(date = new Date()) {
  return `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`;
}

/** Human name for a surface id. */
const SURFACE_NAMES = {
  FLOOR: 'Floor',
  CEILING: 'Ceiling',
  WALL_A: 'Wall A',
  WALL_B: 'Wall B',
  WALL_C: 'Wall C',
  WALL_D: 'Wall D',
  DOOR: 'Door',
  WINDOW: 'Window',
};

export function surfaceName(id) {
  return SURFACE_NAMES[id] || id;
}
