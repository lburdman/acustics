#!/usr/bin/env python3
"""External validation oracle for the Go acoustics core.

Reads one JSON request on stdin, writes one JSON response on stdout. The wire
format is specified in CONTRACT.md.

What this worker is for
-----------------------
It makes two real 1:1 comparisons with the Go core:

* **Modal frequencies** (`validate.modal`). The eigenfrequencies of a
  rigid-walled rectangular room have a single closed-form answer, so an
  independent implementation either reproduces them or one of the two is wrong.
* **Sabine and Eyring reverberation time** (`validate.statistical`).
  `pyroomacoustics` implements the same statistical model, and since ADR 0015
  both sides use Sabine's constant at full precision, 24*ln(10)/c, so no
  systematic bias is expected. See
  ../docs/adr/0013-pyroomacoustics-validates-the-statistical-core.md and
  ../docs/adr/0015-sabine-constant-at-full-precision.md.

It deliberately does *not* validate the statistical RT60 against a simulated one.
`pyroomacoustics` can also derive RT60 from a simulated impulse response; Sabine
and Eyring derive it from a diffuse-field assumption. Those are different models
and they disagree by design. `reference.rt60` reports an order-of-magnitude
figure and marks it as such; nothing gates on it. See
../docs/adr/0006-validation-strategy.md.

Oracle selection
----------------
`worker.oracle` reports what actually computed *this* response, per operation —
not what happens to be installed. That distinction is load-bearing:

* `validate.modal` always reports `independent`, because pyroomacoustics has no
  eigenmode API at all. Its room model exposes `image_source_model`,
  `measure_rt60` and `rt60_theory`, and nothing modal. Labelling the modal
  census `pyroomacoustics` merely because the package imports would be a false
  provenance claim on a number it never touched.
* `validate.statistical` reports `pyroomacoustics` and genuinely uses it: its
  `rt60_theory` implements Sabine and Eyring, the same statistical model the Go
  core implements, so this is a real 1:1 third-party cross-check.
"""

from __future__ import annotations

import json
import math
import sys
from typing import Any

WORKER_NAME = "acustics-py-worker"
WORKER_VERSION = 2

# The fixed octave-band grid, mirroring internal/octave (ADR 0004).
BANDS_HZ = [125.0, 250.0, 500.0, 1000.0, 2000.0, 4000.0]

ORACLE_PRA = "pyroomacoustics"
ORACLE_INDEPENDENT = "independent"


def pra_available() -> bool:
    """Whether pyroomacoustics can be imported.

    This is availability, NOT provenance. An operation reports the oracle that
    actually produced its numbers; see the module docstring.
    """
    try:
        import pyroomacoustics  # noqa: F401
    except Exception:
        return False
    return True


class WorkerError(Exception):
    """An application-level failure that still produces a valid response."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code
        self.message = message


# --- validation helpers ----------------------------------------------------


def to_float(v: int | float) -> float:
    """float(v), mapping an integer too large to convert to a signed infinity.

    JSON integers are unbounded and float() raises OverflowError on the huge
    ones. As an infinity they fail the caller's own finiteness check, with that
    field's error code and without the number being formatted into the message.
    """
    try:
        return float(v)
    except OverflowError:
        return math.inf if v > 0 else -math.inf


def require_room(req: dict[str, Any]) -> tuple[float, float, float]:
    room = req.get("room")
    if not isinstance(room, dict):
        raise WorkerError("INVALID_ROOM", "request is missing a 'room' object")
    dims = []
    for axis in ("lx", "ly", "lz"):
        v = room.get(axis)
        if not isinstance(v, (int, float)) or isinstance(v, bool):
            raise WorkerError("INVALID_ROOM", f"room.{axis} must be a number")
        v = to_float(v)
        if not math.isfinite(v) or v <= 0:
            raise WorkerError("INVALID_ROOM", f"room.{axis} = {v} must be positive and finite")
        dims.append(v)
    return dims[0], dims[1], dims[2]


def require_positive(req: dict[str, Any], key: str, default: float | None = None) -> float:
    v = req.get(key, default)
    if v is None:
        raise WorkerError("INVALID_PARAM", f"'{key}' is required")
    if not isinstance(v, (int, float)) or isinstance(v, bool):
        raise WorkerError("INVALID_PARAM", f"'{key}' must be a number")
    v = to_float(v)
    if not math.isfinite(v) or v <= 0:
        raise WorkerError("INVALID_PARAM", f"'{key}' = {v} must be positive and finite")
    return v


# --- modal enumeration -----------------------------------------------------


def classify(nx: int, ny: int, nz: int) -> str:
    non_zero = sum(1 for n in (nx, ny, nz) if n != 0)
    return {1: "AXIAL", 2: "TANGENTIAL", 3: "OBLIQUE"}[non_zero]


def enumerate_modes(lx: float, ly: float, lz: float, f_max: float, c: float) -> list[dict[str, Any]]:
    """Every eigenmode at or below f_max, sorted by frequency then by indices.

    The per-axis bound is derived from the eigenvalue equation rather than
    guessed: every squared term is non-negative, so a mode can only satisfy
    f <= f_max if (c/2)*(n/L) <= f_max on each axis independently.

    The tie-break on indices matters: degenerate modes are exactly equal in a
    cube, and without a total order the Go and Python lists cannot be zipped.
    """
    import numpy as np

    n_max = [int(math.floor(2 * length * f_max / c)) for length in (lx, ly, lz)]

    nx = np.arange(n_max[0] + 1)
    ny = np.arange(n_max[1] + 1)
    nz = np.arange(n_max[2] + 1)
    gx, gy, gz = np.meshgrid(nx, ny, nz, indexing="ij")

    freqs = (c / 2) * np.sqrt((gx / lx) ** 2 + (gy / ly) ** 2 + (gz / lz) ** 2)

    keep = (freqs <= f_max) & ~((gx == 0) & (gy == 0) & (gz == 0))
    ix, iy, iz = np.nonzero(keep)

    modes = [
        {
            "nx": int(a),
            "ny": int(b),
            "nz": int(d),
            "freqHz": float(freqs[a, b, d]),
            "type": classify(int(a), int(b), int(d)),
        }
        for a, b, d in zip(ix, iy, iz)
    ]
    modes.sort(key=lambda m: (m["freqHz"], m["nx"], m["ny"], m["nz"]))
    return modes


def op_validate_modal(req: dict[str, Any], pra_ok: bool) -> tuple[dict[str, Any], str]:
    """Enumerate the room's eigenmodes.

    Always reports ORACLE_INDEPENDENT, whether or not pyroomacoustics is
    installed, because pyroomacoustics has no eigenmode API to call. Reporting
    otherwise would attach a third-party provenance to a number no third party
    computed.
    """
    lx, ly, lz = require_room(req)
    f_max = require_positive(req, "fMaxHz", 300.0)
    c = require_positive(req, "speedOfSoundMps", 343.0)

    modes = enumerate_modes(lx, ly, lz, f_max, c)

    counts = {"axial": 0, "tangential": 0, "oblique": 0}
    for m in modes:
        counts[m["type"].lower()] += 1

    return {
        "speedOfSoundMps": c,
        "fMaxHz": f_max,
        "totalModes": len(modes),
        "counts": counts,
        "modes": modes,
    }, ORACLE_INDEPENDENT


# --- statistical cross-check (genuinely third-party) -----------------------


def require_absorption(req: dict[str, Any]) -> list[float]:
    alpha = req.get("meanAbsorption")
    if not isinstance(alpha, list) or len(alpha) != len(BANDS_HZ):
        raise WorkerError(
            "INVALID_PARAM",
            f"'meanAbsorption' must be an array of exactly {len(BANDS_HZ)} floats",
        )
    out = []
    for i, a in enumerate(alpha):
        if not isinstance(a, (int, float)) or isinstance(a, bool):
            raise WorkerError("INVALID_PARAM", f"meanAbsorption[{i}] must be a number")
        a = to_float(a)
        if not math.isfinite(a) or a <= 0 or a >= 1:
            raise WorkerError(
                "INVALID_PARAM",
                f"meanAbsorption[{i}] = {a} must lie strictly within (0, 1)",
            )
        out.append(a)
    return out


def op_validate_statistical(req: dict[str, Any], pra_ok: bool) -> tuple[dict[str, Any], str]:
    """Cross-check Sabine and Eyring against pyroomacoustics.

    This IS a legitimate 1:1 comparison, unlike the image-source RT60. Both
    sides evaluate the *same* statistical model: total absorption, volume, a
    diffuse-field assumption. pyroomacoustics' `rt60_theory` implements exactly
    the two formulas the Go core implements.

    No systematic difference is expected. Since ADR 0015 both sides use Sabine's
    constant at full precision, 24*ln(10)/c (0.16111... at c = 343 m/s), so
    `expectedBiasPct` is 0.0. What remains is float noise: pyroomacoustics
    stores the room volume as float32.

    The caller supplies the mean absorption the Go core already resolved, so the
    worker never needs the material catalog. Feeding pyroomacoustics a uniform
    per-wall absorption of that value reproduces the same total absorption area
    A = a * S, which is the only room property either formula depends on.
    """
    if not pra_ok:
        raise WorkerError(
            "ORACLE_UNAVAILABLE",
            "validate.statistical requires pyroomacoustics; install it with "
            "'pip install pyroomacoustics'",
        )

    import pyroomacoustics as pra

    lx, ly, lz = require_room(req)
    c = require_positive(req, "speedOfSoundMps", 343.0)
    alpha = require_absorption(req)

    sabine, eyring = [], []
    for a in alpha:
        room = pra.ShoeBox([lx, ly, lz], fs=16000, materials=pra.Material(a), max_order=0)
        room.c = c
        sabine.append(float(room.rt60_theory(formula="sabine")))
        eyring.append(float(room.rt60_theory(formula="eyring")))

    def mid(v: list[float]) -> float:
        return (v[2] + v[3] + v[4]) / 3

    return {
        "sabine": sabine,
        "eyring": eyring,
        "sabineMid": mid(sabine),
        "eyringMid": mid(eyring),
        "comparability": "exact",
        "sabineConstant": 24 * math.log(10) / c,
        "expectedBiasPct": 0.0,
        "note": (
            "Same physical model as the Go core, and since ADR 0015 both sides use "
            "Sabine's constant at full precision, 24*ln(10)/c. The expected bias is "
            "therefore zero; any residual is float noise (pyroomacoustics stores room "
            "volume as float32)."
        ),
    }, ORACLE_PRA


# --- order-of-magnitude RT reference ---------------------------------------


def require_reference_absorption(req: dict[str, Any]) -> list[float]:
    """Mean absorption for reference.rt60: six numbers in the CLOSED [0, 1].

    Wider than require_absorption on purpose: the RT60 helpers clamp the
    endpoints, so 0 and 1 are usable here.
    """
    alpha = req.get("meanAbsorption")
    if not isinstance(alpha, list) or len(alpha) != len(BANDS_HZ):
        raise WorkerError(
            "INVALID_PARAM",
            f"'meanAbsorption' must be an array of exactly {len(BANDS_HZ)} floats",
        )
    out = []
    for i, a in enumerate(alpha):
        if not isinstance(a, (int, float)) or isinstance(a, bool):
            raise WorkerError("INVALID_PARAM", f"meanAbsorption[{i}] must be a number")
        # Range-check before float(): NaN and the infinities fail this
        # comparison, and so does an integer too large to convert.
        if not 0 <= a <= 1:
            raise WorkerError(
                "INVALID_PARAM",
                f"meanAbsorption[{i}] must be finite and lie within [0, 1]",
            )
        out.append(float(a))
    return out


def op_reference_rt60(req: dict[str, Any], pra_ok: bool) -> tuple[dict[str, Any], str]:
    """An RT60 figure for orientation only.

    NOT comparable 1:1 with the statistical RT60 the Go core computes; see the
    module docstring and ADR 0006. The 'comparability' field is part of the
    contract precisely so a consumer that forgets the caveat still cannot
    present this as an equality check.
    """
    lx, ly, lz = require_room(req)
    c = require_positive(req, "speedOfSoundMps", 343.0)
    alpha = require_reference_absorption(req)

    volume = lx * ly * lz
    surface = 2 * (lx * ly + lx * lz + ly * lz)

    if pra_ok:
        rt60, method = _rt60_pyroomacoustics(lx, ly, lz, alpha, c)
        used = ORACLE_PRA
    else:
        rt60, method = _rt60_independent(volume, surface, alpha), "sabine-independent"
        used = ORACLE_INDEPENDENT

    return {
        "method": method,
        "rt60": rt60,
        "comparability": "order-of-magnitude",
        "note": (
            "Not comparable 1:1 with the statistical RT60 of Sabine/Eyring. "
            "Reported for orientation only; see ADR 0006."
        ),
    }, used


def _rt60_pyroomacoustics(
    lx: float, ly: float, lz: float, alpha: list[float], c: float
) -> tuple[list[float], str]:
    import numpy as np
    import pyroomacoustics as pra

    out: list[float] = []
    for a in alpha:
        # pyroomacoustics takes an energy absorption coefficient and derives the
        # reflection order it needs; we ask only for a decay estimate.
        room = pra.ShoeBox(
            [lx, ly, lz],
            fs=16000,
            materials=pra.Material(float(min(max(a, 1e-4), 0.99))),
            max_order=12,
        )
        room.add_source([lx / 2, ly / 2, lz / 2])
        room.add_microphone([lx / 3, ly / 3, lz / 3])
        room.compute_rir()
        rir = np.asarray(room.rir[0][0])
        out.append(float(_decay_time(rir, 16000)))
    return out, "image-source"


def _decay_time(rir, fs: int) -> float:
    """RT60 from the Schroeder backward integration of an impulse response."""
    import numpy as np

    energy = np.cumsum(rir[::-1] ** 2)[::-1]
    if energy[0] <= 0:
        return 0.0
    db = 10 * np.log10(np.maximum(energy / energy[0], 1e-20))

    # Fit over -5 to -35 dB and extrapolate to -60, the usual T30 estimate.
    try:
        start = int(np.flatnonzero(db <= -5)[0])
        stop = int(np.flatnonzero(db <= -35)[0])
    except IndexError:
        return 0.0
    if stop <= start:
        return 0.0

    x = np.arange(start, stop) / fs
    slope = np.polyfit(x, db[start:stop], 1)[0]
    if slope >= 0:
        return 0.0
    return float(-60.0 / slope)


def _rt60_independent(volume: float, surface: float, alpha: list[float]) -> list[float]:
    """Sabine from the supplied mean absorption.

    This is Sabine's formula, as in the Go core, but with the constant rounded
    to 0.161 whatever the speed of sound, whereas the Go core uses 24*ln(10)/c
    (ADR 0015). It is not an independent confirmation, and it is reported under
    the same order-of-magnitude label so that no reader mistakes it for one.
    """
    out = []
    for a in alpha:
        absorption = max(a, 1e-6) * surface
        out.append(0.161 * volume / absorption)
    return out


# --- dispatch --------------------------------------------------------------

OPS = {
    "validate.modal": op_validate_modal,
    "validate.statistical": op_validate_statistical,
    "reference.rt60": op_reference_rt60,
}

# Specified in CONTRACT.md but intentionally not implemented here: the Go core
# computes them in microseconds (ADR 0001). Naming them explicitly keeps the
# error message useful.
SPECIFIED_NOT_IMPLEMENTED = {"analyze", "compare", "modeField"}


def handle(req: dict[str, Any]) -> dict[str, Any]:
    pra_ok = pra_available()
    op = req.get("op")

    # oracleAvailable is what is installed; oracle is what actually produced
    # this response. They differ on purpose — see the module docstring.
    response: dict[str, Any] = {
        "op": op,
        "requestId": req.get("requestId"),
        "worker": {
            "name": WORKER_NAME,
            "version": WORKER_VERSION,
            "oracle": None,
            "oracleAvailable": ORACLE_PRA if pra_ok else ORACLE_INDEPENDENT,
        },
    }

    try:
        # A JSON array or object is unhashable: test the type before any lookup.
        if isinstance(op, str) and op in SPECIFIED_NOT_IMPLEMENTED:
            raise WorkerError(
                "UNSUPPORTED_OP",
                f"operation {op!r} is specified in CONTRACT.md but not implemented by this worker",
            )
        fn = OPS.get(op) if isinstance(op, str) else None
        if fn is None:
            raise WorkerError("UNSUPPORTED_OP", f"unknown operation {op!r}")
        result, oracle_used = fn(req, pra_ok)
        response["result"] = result
        response["worker"]["oracle"] = oracle_used
    except WorkerError as e:
        response["error"] = {"code": e.code, "message": e.message}
    except Exception as e:  # pragma: no cover - defensive
        response["error"] = {"code": "INTERNAL", "message": f"{type(e).__name__}: {e}"}

    return response


def main(argv: list[str]) -> int:
    raw = sys.stdin.read()
    try:
        req = json.loads(raw)
        if not isinstance(req, dict):
            raise ValueError("top-level value must be an object")
    except Exception as e:
        json.dump(
            {
                "op": None,
                "worker": {
                    "name": WORKER_NAME,
                    "version": WORKER_VERSION,
                    "oracle": None,
                    "oracleAvailable": ORACLE_PRA if pra_available() else ORACLE_INDEPENDENT,
                },
                "error": {"code": "MALFORMED_REQUEST", "message": str(e)},
            },
            sys.stdout,
        )
        sys.stdout.write("\n")
        return 0

    json.dump(handle(req), sys.stdout)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
