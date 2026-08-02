// The only place this page talks to the core.
//
// Every physical quantity on the page comes through here: frequencies, RT60,
// tau, bandwidth, the Schroeder frequency, mode type, overlap flags, resolved
// aperture rectangles. The browser recomputes none of them.

/** ApiError carries the wire {code, message, detail} shape from PRD §B7. */
export class ApiError extends Error {
  constructor(code, message, detail, status) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.detail = detail || {};
    this.status = status;
  }
}

async function request(path, init) {
  let res;
  try {
    res = await fetch(path, init);
  } catch (err) {
    if (err && err.name === 'AbortError') throw err;
    throw new ApiError('NETWORK', 'The analysis service did not answer. Check that the server is running.', {}, 0);
  }

  const body = await res.json().catch(() => null);
  if (!res.ok) {
    const code = (body && body.code) || `HTTP_${res.status}`;
    const message = (body && body.message) || res.statusText || 'the request failed';
    throw new ApiError(code, message, body && body.detail, res.status);
  }
  return body;
}

/** POST /api/analyze. */
export function analyze(payload, signal) {
  return request('/api/analyze', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
    signal,
  });
}

/** GET /api/materials. */
export function materials(signal) {
  return request('/api/materials', { signal });
}

/**
 * GET /api/mode-field — used only by the development-time assertion in
 * stage.js that the client's field evaluation matches the server's.
 */
export function modeField(params, signal) {
  const q = new URLSearchParams(params);
  return request(`/api/mode-field?${q}`, { signal });
}
