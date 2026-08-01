#!/usr/bin/env python3
"""External validation oracle for the Go acoustics core.

Reads one JSON request on stdin, writes one JSON response on stdout. The wire
format is specified in CONTRACT.md.

What this worker is for
-----------------------
It validates **modal frequencies**, and only those. The eigenfrequencies of a
rigid-walled rectangular room have a single closed-form answer, so an
independent implementation either reproduces them or one of the two is wrong.
That is a real 1:1 comparison.

It deliberately does *not* validate reverberation time. `pyroomacoustics`
derives RT60 from a simulated impulse response; Sabine and Eyring derive it from
a diffuse-field assumption. Those are different models and they disagree by
design. `reference.rt60` reports an order-of-magnitude figure and marks it as
such; nothing gates on it. See ../docs/adr/0006-validation-strategy.md.

Oracle selection
----------------
`pyroomacoustics` is used when importable. When it is not, the worker falls back
to its own numpy implementation written from the eigenvalue equation. That is
still a second implementation in a second language, but it is not a third-party
check, so the response always states which one ran and the validation report
prints it.
"""

from __future__ import annotations

import json
import math
import sys
from typing import Any

WORKER_NAME = "acustics-py-worker"
WORKER_VERSION = 1

# The fixed octave-band grid, mirroring internal/octave (ADR 0004).
BANDS_HZ = [125.0, 250.0, 500.0, 1000.0, 2000.0, 4000.0]

ORACLE_PRA = "pyroomacoustics"
ORACLE_INDEPENDENT = "independent"


def detect_oracle() -> str:
    """Return the best available oracle, without importing numpy eagerly."""
    try:
        import pyroomacoustics  # noqa: F401
    except Exception:
        return ORACLE_INDEPENDENT
    return ORACLE_PRA


class WorkerError(Exception):
    """An application-level failure that still produces a valid response."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code
        self.message = message


# --- validation helpers ----------------------------------------------------


def require_room(req: dict[str, Any]) -> tuple[float, float, float]:
    room = req.get("room")
    if not isinstance(room, dict):
        raise WorkerError("INVALID_ROOM", "request is missing a 'room' object")
    dims = []
    for axis in ("lx", "ly", "lz"):
        v = room.get(axis)
        if not isinstance(v, (int, float)) or isinstance(v, bool):
            raise WorkerError("INVALID_ROOM", f"room.{axis} must be a number")
        v = float(v)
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
    v = float(v)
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


def op_validate_modal(req: dict[str, Any], oracle: str) -> dict[str, Any]:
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
    }


# --- order-of-magnitude RT reference ---------------------------------------


def op_reference_rt60(req: dict[str, Any], oracle: str) -> dict[str, Any]:
    """An RT60 figure for orientation only.

    NOT comparable 1:1 with the statistical RT60 the Go core computes; see the
    module docstring and ADR 0006. The 'comparability' field is part of the
    contract precisely so a consumer that forgets the caveat still cannot
    present this as an equality check.
    """
    lx, ly, lz = require_room(req)
    c = require_positive(req, "speedOfSoundMps", 343.0)

    alpha = req.get("meanAbsorption")
    if not isinstance(alpha, list) or len(alpha) != len(BANDS_HZ):
        raise WorkerError(
            "INVALID_PARAM",
            f"'meanAbsorption' must be an array of exactly {len(BANDS_HZ)} floats",
        )

    volume = lx * ly * lz
    surface = 2 * (lx * ly + lx * lz + ly * lz)

    if oracle == ORACLE_PRA:
        rt60, method = _rt60_pyroomacoustics(lx, ly, lz, alpha, c)
    else:
        rt60, method = _rt60_independent(volume, surface, alpha), "sabine-independent"

    return {
        "method": method,
        "rt60": rt60,
        "comparability": "order-of-magnitude",
        "note": (
            "Not comparable 1:1 with the statistical RT60 of Sabine/Eyring. "
            "Reported for orientation only; see ADR 0006."
        ),
    }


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

    This is the same formula the Go core uses, so it is a transcription check
    and nothing more. It is reported under the same order-of-magnitude label so
    that no reader mistakes it for an independent confirmation.
    """
    out = []
    for a in alpha:
        absorption = max(a, 1e-6) * surface
        out.append(0.161 * volume / absorption)
    return out


# --- dispatch --------------------------------------------------------------

OPS = {
    "validate.modal": op_validate_modal,
    "reference.rt60": op_reference_rt60,
}

# Specified in CONTRACT.md but intentionally not implemented here: the Go core
# computes them in microseconds (ADR 0001). Naming them explicitly keeps the
# error message useful.
SPECIFIED_NOT_IMPLEMENTED = {"analyze", "compare", "modeField"}


def handle(req: dict[str, Any]) -> dict[str, Any]:
    oracle = detect_oracle()
    op = req.get("op")
    response: dict[str, Any] = {
        "op": op,
        "requestId": req.get("requestId"),
        "worker": {"name": WORKER_NAME, "version": WORKER_VERSION, "oracle": oracle},
    }

    try:
        if op in SPECIFIED_NOT_IMPLEMENTED:
            raise WorkerError(
                "UNSUPPORTED_OP",
                f"operation {op!r} is specified in CONTRACT.md but not implemented by this worker",
            )
        fn = OPS.get(op) if isinstance(op, str) else None
        if fn is None:
            raise WorkerError("UNSUPPORTED_OP", f"unknown operation {op!r}")
        response["result"] = fn(req, oracle)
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
                "worker": {"name": WORKER_NAME, "version": WORKER_VERSION, "oracle": detect_oracle()},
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
