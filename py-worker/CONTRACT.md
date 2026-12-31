# Worker contract

The wire format between the Go core and an out-of-process worker.

This document is the specification of the [`CalcEngine`](../docs/adr/0005-calcengine-seam.md)
seam. It is written so that a worker can be built against it independently of
this repository, in any language, and so that the Go side can be pointed at a
worker without either side changing.

`worker.py` in this directory implements `validate.modal`, `validate.statistical`
and `reference.rt60`. The remaining operations are specified here and
deliberately not implemented — the Go core computes them in microseconds and
moving them out of process would buy nothing (ADR 0001).

## Transport

One request per invocation, JSON on stdin, JSON on stdout, diagnostics on
stderr.

```sh
echo '{"op":"validate.modal", ...}' | python3 py-worker/worker.py
```

Exit status is `0` when a response was produced — including a response carrying
an application-level `error` — and non-zero only when the worker could not
produce one at all. A caller must therefore inspect the body, not just the
status.

Nothing in the protocol assumes a subprocess. The same envelopes work over a
socket, an HTTP POST or a queue; stdin/stdout is simply the cheapest transport
that requires no service to be running.

## Envelope

Every request:

```json
{
  "op": "<operation name>",
  "requestId": "<opaque, echoed back; optional>",
  "...": "operation-specific fields"
}
```

Every response:

```json
{
  "op": "<echoed>",
  "requestId": "<echoed>",
  "worker": {"name": "acustics-py-worker", "version": 2,
             "oracle": "<what ran>", "oracleAvailable": "<what could have run>"},
  "result": { "...": "operation-specific" },
  "error": {"code": "<CODE>", "message": "<human readable>"}
}
```

`result` and `error` are mutually exclusive; exactly one is present.

### `worker.oracle` and `worker.oracleAvailable`

Two separate fields, and they are allowed to differ. This is deliberate; see
[ADR 0013](../docs/adr/0013-pyroomacoustics-validates-the-statistical-core.md).

| field | meaning |
|---|---|
| `oracle` | what actually produced **this** result. `null` when no operation ran (a malformed request, an unknown `op`). |
| `oracleAvailable` | what *could* have been used, i.e. whether `pyroomacoustics` imports. |

Permitted values for both: `pyroomacoustics`, `independent`.

`oracle` must describe the call graph, never the installed package set. In
particular **`validate.modal` always reports `independent`**, even with
`pyroomacoustics` installed, because `pyroomacoustics` has no eigenmode API to
call — its room model offers `image_source_model`, `measure_rt60` and
`rt60_theory`, and nothing modal. Labelling the modal census `pyroomacoustics`
because the import succeeded would attach a third-party provenance to a number
no third party computed.

An `independent` oracle is still a real cross-check — a second implementation, in
a second language, written from the equation rather than from the Go source — but
it is not a third-party check, and the validation report says which one it got.

## Shared types

```json
Room     { "lx": float, "ly": float, "lz": float, "temperatureC": float|null }
Aperture { "kind": "DOOR"|"WINDOW", "widthM": float, "heightM": float,
           "onWall": "WALL_A"|"WALL_B"|"WALL_C"|"WALL_D" }
Mode     { "nx": int, "ny": int, "nz": int, "freqHz": float,
           "type": "AXIAL"|"TANGENTIAL"|"OBLIQUE" }
```

Octave-band vectors are always JSON arrays of exactly **six** floats, in the
fixed order `[125, 250, 500, 1000, 2000, 4000] Hz`. A vector of any other length
is a protocol error, not a shorter band set (ADR 0004).

## Operations

### `validate.modal` — implemented

The only legitimate 1:1 comparison between this project and an external tool
(ADR 0006). The eigenfrequencies of a rigid-walled rectangular room have a
single closed-form answer, so any correct implementation must reproduce them.

Request:

```json
{
  "op": "validate.modal",
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "fMaxHz": 300.0,
  "speedOfSoundMps": 343.0
}
```

`speedOfSoundMps` is required rather than derived: the Go core defaults to a
flat 343.0 m/s and only applies the temperature formula when a temperature was
supplied, so the worker must be told the value in force rather than recompute
it from a temperature it may not have.

Response `result`:

```json
{
  "speedOfSoundMps": 343.0,
  "fMaxHz": 300.0,
  "totalModes": 92,
  "counts": {"axial": 13, "tangential": 42, "oblique": 37},
  "modes": [{"nx": 1, "ny": 0, "nz": 0, "freqHz": 57.1667, "type": "AXIAL"}, "..."]
}
```

`modes` is sorted ascending by frequency, then by `nx`, `ny`, `nz`. The tie-break
is required: degenerate modes are exactly equal in a cube, and without a total
order the two sides cannot be zipped.

### `validate.statistical` — implemented, exact

A **legitimate 1:1 comparison**, unlike `reference.rt60` below.
`pyroomacoustics.Room.rt60_theory` implements Sabine and Eyring — the *same*
statistical model the Go core implements, from the same inputs. Requires
`pyroomacoustics`; returns `ORACLE_UNAVAILABLE` rather than falling back to a
self-comparison.

The caller supplies the mean absorption the Go core already resolved, so the
worker never needs the material catalog. Values must lie strictly within (0, 1):
0 makes the reverberation time unbounded and 1 makes Eyring's logarithm
undefined.

```json
{
  "op": "validate.statistical",
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "meanAbsorption": [0.02957, 0.023766, 0.029178, 0.026341, 0.023976, 0.031815],
  "speedOfSoundMps": 343.0
}
```

Response `result`:

```json
{
  "sabine": [2.5108, "..."], "eyring": [2.4734, "..."],
  "sabineMid": 2.8228, "eyringMid": 2.7855,
  "comparability": "exact",
  "sabineConstant": 0.16111382574885452,
  "expectedBiasPct": 0.07069...,
  "note": "..."
}
```

**One systematic difference is expected and must not be absorbed into a
tolerance.** `pyroomacoustics` uses Sabine's constant at full precision,
`24·ln(10)/c = 0.161114`; the PRD fixes the conventional rounded `0.161`. That
is a uniform **+0.0707%** bias at c = 343 m/s, reported in `expectedBiasPct` so
the caller can subtract a predicted figure and assert on the residual rather
than widening a band until it fits.

The residual floor is ~1.09e-6 relative: `pyroomacoustics` stores room volume as
float32 and derives wall areas from polygon vertices rather than edge products.

### `reference.rt60` — implemented, informational only

> **This is not a validation check.** `pyroomacoustics` derives RT60 from a
> simulated impulse response (image-source / ray tracing). Sabine and Eyring
> derive it from a diffuse-field assumption over total absorption and volume.
> These are different models of a different idealisation and they disagree by
> design, most visibly when absorption is unevenly distributed — which is
> exactly the treated case this project exists to evaluate.
>
> A tolerance placed across that gap would measure nothing. The result is
> reported as an **order-of-magnitude reference** and never gates anything
> (ADR 0006).

Request adds the absorption already resolved by the Go side, so the worker never
needs the material catalog. Each `meanAbsorption` value must be a number within
[0, 1], endpoints included. Anything else (a non-number, a boolean, NaN, an
infinity, a value out of range) is `INVALID_PARAM`:

```json
{
  "op": "reference.rt60",
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "meanAbsorption": [0.0296, 0.0357, 0.0292, 0.0263, 0.0240, 0.0298],
  "speedOfSoundMps": 343.0
}
```

Response `result`:

```json
{
  "method": "image-source",
  "rt60": [2.1, 1.9, "..."],
  "comparability": "order-of-magnitude",
  "note": "not comparable 1:1 with statistical RT60"
}
```

`comparability` is a required field and its only permitted value for this
operation is `"order-of-magnitude"`. It exists so that a consumer that forgets
the caveat still cannot render the number as an equality check.

### `analyze`, `compare`, `modeField` — specified, not implemented

These mirror the Go `CalcEngine` methods exactly. A worker implementing them
would be a drop-in replacement for `engine.Local`.

```json
{"op": "analyze",   "room": Room, "apertures": [Aperture],
 "plan": {"assignments": [{"surface": "...", "materialId": "...", "areaM2": float|null}],
          "baseMaterialId": "..."},
 "fMaxHz": float}

{"op": "compare",   "room": Room, "apertures": [Aperture],
 "scenarios": [{"name": "...", "plan": { "..." }}]}

{"op": "modeField", "room": Room,
 "field": {"nx": int, "ny": int, "nz": int, "planeZM": float|null,
           "gridW": int, "gridH": int}}
```

Responses mirror `engine.AnalysisResponse`, `engine.CompareResponse` and
`engine.ModeFieldResponse`. Requesting one of these returns
`{"error": {"code": "UNSUPPORTED_OP", ...}}` rather than a wrong answer.

## Error codes

| code | meaning |
|---|---|
| `MALFORMED_REQUEST` | stdin was not a single JSON object |
| `UNSUPPORTED_OP` | `op` is not implemented by this worker |
| `INVALID_ROOM` | a dimension is missing, non-positive or not finite |
| `INVALID_PARAM` | another field is out of range |
| `ORACLE_UNAVAILABLE` | the operation requires an oracle that is not installed. `validate.statistical` returns this rather than silently falling back to a self-comparison. |

## Compatibility

`worker.version` is a monotonically increasing integer; it is **2** since
`validate.statistical` and the split `oracle` / `oracleAvailable` fields were
added. A worker must accept
unknown request fields and ignore them, so that adding an optional field to the
Go side does not require a lockstep worker deployment. It must **not** ignore an
unknown `op`: silently returning an empty result for an operation it does not
understand would look like a room with no modes.
