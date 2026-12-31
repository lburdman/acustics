# HTTP API reference

The server (`make serve`, listening on `:8080`) exposes the calculation core over
five routes. The code is the source of truth: `internal/api/server.go` (routes),
`internal/api/dto.go` (request and response shapes) and `internal/api/errors.go`
(error codes). `internal/api/docs_test.go` fails when this file and the routes
drift apart, so every route below has a heading of the exact form
`### METHOD /path`.

## Overview

- **Format.** Request and response bodies are JSON. Responses carry
  `Content-Type: application/json; charset=utf-8`. Field names are camelCase and
  units are in the name (`widthM`, `fMaxHz`, `areaM2`).
- **Body limit.** A request body larger than `MaxBodyBytes` (1 MiB, 1048576
  bytes) is refused with `413` and code `MALFORMED_JSON`.
- **Unknown fields are rejected.** A body containing a field the endpoint does not
  define is a `400 MALFORMED_JSON`, so a misspelled `assignements` cannot silently
  produce an untreated room. A body must hold exactly one JSON value; trailing
  data is also `MALFORMED_JSON`.
- **Wrong verb.** Routes are method-qualified, so a known path with the wrong
  method answers `405 Method Not Allowed` (with an `Allow` header). Unknown paths
  answer `404`. Both are produced by Go's `http.ServeMux` and are plain text, not
  the error envelope below.
- **Errors.** Every error the handlers produce uses one envelope; see
  [Errors](#errors).
- **Frequency ceiling.** `fMaxHz` may not exceed `MaxFMaxHz` (20000 Hz).

### Shared request types

**Room** (`room`)

| Field | Type | Required | Notes |
|---|---|---|---|
| `lx`, `ly`, `lz` | number (m) | yes | Must be positive and finite, and give a computable room, else `INVALID_DIMENSION`. |
| `temperatureC` | number (°C) | no | Omitted: speed of sound is the fixed 343.0 m/s. |

**Aperture** (`apertures[]`)

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | string | yes | `DOOR` or `WINDOW`. |
| `widthM`, `heightM` | number (m) | yes | Size of the opening. |
| `onWall` | string | yes | `WALL_A`, `WALL_B`, `WALL_C` or `WALL_D`. |
| `offsetM` | number (m) | no | Distance from the wall's origin edge to the opening's near edge. Omitted: centred. |
| `sillM` | number (m) | no | Height of the bottom edge above the floor. Omitted: `0` for a `DOOR`, centred in the room height for a `WINDOW`. |

**Assignment** (`assignments[]`)

| Field | Type | Required | Notes |
|---|---|---|---|
| `surface` | string | yes | `FLOOR`, `CEILING`, `WALL_A`..`WALL_D`, `DOOR` or `WINDOW`. |
| `materialId` | string | yes | An `id` from `GET /api/materials`. |
| `areaM2` | number (m²) | no | Treated area. Omitted: the whole surface, or the rectangle's own area when `position` is given. With `position`, it may be smaller than `widthM` × `heightM` but may not exceed it by more than 0.0005 m² (rounding), else `INVALID_ASSIGNMENT`. |
| `position` | object | no | `{offsetM, sillM, widthM, heightM}`: where the patch sits on the surface. Floor, ceiling and walls only; it must lie inside the surface and have positive width and height, else `INVALID_ASSIGNMENT`. Moves no statistical figure, only `modeDamping`. |

## Routes

### POST /api/analyze

Computes RT60 (Sabine and Eyring, per octave band), the mode list and census,
modal overlaps, proportion checks, per-mode damping and the Schröder frequency
for one room and one treatment plan.

**Request body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `room` | Room | yes | |
| `apertures` | Aperture[] | no | |
| `assignments` | Assignment[] | no | Omitted or empty: untreated room. |
| `baseMaterialId` | string | no | Overrides the default material of the structural surfaces. Openings keep their kind defaults. |
| `fMaxHz` | number (Hz) | no | Modal enumeration ceiling. Omitted or `0`: 300 Hz. Must be positive, finite and at most 20000, else `INVALID_FMAX`. |

**Response body** (`200`)

| Field | Type | Notes |
|---|---|---|
| `volumeM3`, `totalAreaM2` | number | Room volume and total surface area. |
| `rt60` | `{sabine, eyring}` | Each an array of per-octave-band reverberation times in seconds. Bands are those listed by `bandsHz` in `GET /api/materials`. |
| `rtMid` | `{sabine, eyring}` | Mid-band RT60 by each method. |
| `schroederHz` | number | Boundary between the modal and statistical regimes. |
| `modes` | array | `{nx, ny, nz, freqHz, type, energyWeight}`; `type` is `AXIAL`, `TANGENTIAL` or `OBLIQUE`. |
| `modeCounts` | object | `{axial, tangential, oblique, total}`. |
| `overlaps` | array | `{a, b, deltaPct}`: pairs of modes that are close in frequency. |
| `proportion` | object | `{ratios, boltOk, bonelloOk, thirdOctaveCounts}`. `boltOk` depends only on the room ratios, so `fMaxHz` does not affect it. `bonelloOk` considers only third-octave bands complete below `fMaxHz` (upper edge at or below it), and is `false` when no such band holds a mode. `thirdOctaveCounts` still lists every band, including a partial last one. |
| `modeDamping` | array | Parallel to `modes`: entry *i* describes mode *i*. |
| `surfaces` | array | `{surface, areaM2}` for each surface. |
| `breakdown` | array | Per-surface coverage of the treatment plan. |
| `placements` | array | Each aperture as an explicit rectangle `{kind, onWall, widthM, heightM, offsetM, sillM}`. Absent when there are no apertures. |
| `catalogVersion` | string | Version of the material catalog used. |
| `speedOfSoundMps` | number | Speed of sound used. |
| `fMaxHz` | number | The enumeration ceiling actually used. |

**Example request** (the reference room, from `api_test.go`)

```json
{
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "apertures": [
    {"kind": "DOOR",   "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A"},
    {"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B"}
  ],
  "assignments": [
    {"surface": "FLOOR", "materialId": "carpet_thin"}
  ]
}
```

**Example response** (untreated reference room values from the golden tests;
arrays abbreviated with `...`, which is not valid JSON)

```json
{
  "volumeM3": 21.303,
  "totalAreaM2": 46.182,
  "rtMid": {"sabine": ..., "eyring": 2.785486},
  "schroederHz": ...,
  "modes": [{"nx": 1, "ny": 0, "nz": 0, "freqHz": 57.1667, "type": "AXIAL", "energyWeight": ...}, ...],
  "modeCounts": {"axial": 13, "tangential": 42, "oblique": 37, "total": 92},
  "catalogVersion": "v2",
  "fMaxHz": 300,
  ...
}
```

### POST /api/compare

Runs several named treatment plans over one room and returns a comparison table.

**Request body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `room` | Room | yes | |
| `apertures` | Aperture[] | no | |
| `scenarios` | Scenario[] | yes | At least one, else `NO_SCENARIOS`. At most `MaxScenarios` (1000), else `TOO_MANY_SCENARIOS`. |

**Scenario**: `name` (string), `assignments` (Assignment[], optional) and
`baseMaterialId` (string, optional).

If a scenario fails, the error's `message` is prefixed with `scenario "<name>": `
and `detail` gains `scenario` and `scenarioIndex`.

**Response body** (`200`)

| Field | Type | Notes |
|---|---|---|
| `volumeM3`, `totalAreaM2` | number | |
| `catalogVersion` | string | |
| `rows` | array | One per scenario, in request order: `{scenario, sabine, eyring, sabineMid, eyringMid, breakdown?}`. `sabine` and `eyring` are per-band arrays. |

**Example request** (from `api_test.go`)

```json
{
  "room": {"lx": 3.0, "ly": 2.7, "lz": 2.63},
  "apertures": [
    {"kind": "DOOR",   "widthM": 0.62, "heightM": 2.0, "onWall": "WALL_A"},
    {"kind": "WINDOW", "widthM": 1.82, "heightM": 1.2, "onWall": "WALL_B"}
  ],
  "scenarios": [
    {"name": "no treatment", "assignments": []},
    {"name": "carpet", "assignments": [{"surface": "FLOOR", "materialId": "carpet_thin"}]}
  ]
}
```

**Example response** (abbreviated)

```json
{
  "volumeM3": 21.303,
  "totalAreaM2": 46.182,
  "catalogVersion": "v2",
  "rows": [
    {"scenario": "no treatment", "eyringMid": 2.785486, ...},
    {"scenario": "carpet", "eyringMid": ..., ...}
  ]
}
```

The `carpet` row's `eyringMid` is lower than the untreated row's.

### GET /api/materials

Returns the absorption catalog. Takes no parameters.

**Response body** (`200`)

| Field | Type | Notes |
|---|---|---|
| `version` | string | Catalog version. |
| `bandsHz` | number[] | Octave-band centre frequencies, in the order of every per-band array. |
| `materials` | array | `{id, name, alpha, category, appliesTo}`. `alpha` has one absorption coefficient per entry of `bandsHz`. `category` and `appliesTo` are for filtering and do not affect any figure. |

**Example response** (abbreviated)

```json
{
  "version": "v2",
  "bandsHz": [125, 250, 500, 1000, 2000, 4000],
  "materials": [
    {"id": "carpet_thin", "name": "...", "alpha": [...], "category": "...", "appliesTo": "..."},
    ...
  ]
}
```

### GET /api/mode-field

Samples the standing-wave pressure of one room mode on a horizontal plane,
as a grid for a heatmap. All inputs are query parameters.

| Parameter | Type | Default | Notes |
|---|---|---|---|
| `lx` | number (m) | `3.0` | Room length. |
| `ly` | number (m) | `2.7` | Room width. |
| `lz` | number (m) | `2.63` | Room height. |
| `nx`, `ny`, `nz` | integer | `0` | Mode indices. Non-negative, and not all zero, else `INVALID_MODE`. |
| `plane` | number (m) | `lz / 2` | Cut height, within `[0, lz]`, else `INVALID_PLANE`. |
| `gridW`, `gridH` | integer | `64` | Sample counts along x and y, from 2 to 1024, else `INVALID_GRID`. |

A parameter that is absent or empty takes its default. A value that does not
parse as a number or integer is `INVALID_QUERY`; non-positive room dimensions are
`INVALID_DIMENSION`. Dimensions or mode indices so extreme that the result would
not be finite (for example `lx=1e-300` with `nx=1`, or `lx=1e308`) are
`INVALID_MODE`.

**Response body** (`200`)

| Field | Type | Notes |
|---|---|---|
| `nx`, `ny`, `nz` | integer | The requested mode. |
| `freqHz` | number | Mode frequency. |
| `type` | string | `AXIAL`, `TANGENTIAL` or `OBLIQUE`. |
| `planeZM` | number | The cut height used. |
| `gridW`, `gridH` | integer | Grid size used. |
| `values` | number[][] | Indexed `[y][x]`, unscaled, in `[-1, 1]`. Row 0 is `y = 0`, column 0 is `x = 0`. |
| `minValue`, `maxValue` | number | Extremes of `values`. |
| `onNodalPlane` | boolean | The cut lands on a node of this mode, so the field is flat zero. Not an error: request another plane. |

**Example request** (from `api_test.go`)

```
GET /api/mode-field?lx=3.0&ly=2.7&lz=2.63&nx=1&ny=0&nz=0&plane=0&gridW=16&gridH=16
```

**Example response** (abbreviated; `values` is 16 rows of 16)

```json
{
  "nx": 1, "ny": 0, "nz": 0,
  "freqHz": 57.1667,
  "type": "AXIAL",
  "planeZM": 0,
  "gridW": 16, "gridH": 16,
  "values": [[...], ...],
  "onNodalPlane": false,
  ...
}
```

### GET /healthz

Liveness probe. Takes no parameters.

**Response** (`200`)

```json
{"status": "ok"}
```

## Errors

Every error from a handler has the same envelope:

```json
{
  "code": "UNKNOWN_MATERIAL",
  "message": "human-readable text, not for switching on",
  "detail": {"materialId": "nope"}
}
```

`detail` is optional and carries machine-usable context. Clients should switch
on `code`, never on `message`. A `detail` number that would be NaN or infinite,
which JSON cannot represent, is left out. Besides the codes below, the mux itself produces
the plain-text `404` and `405` described in the overview.

As a rule, a structurally wrong request (bad dimension, aperture that cannot fit,
malformed body) is a `400`; a well-formed request that names something missing or
over-asks the domain (unknown material, over-covered surface) is a `422`.

| Code | HTTP status | Meaning |
|---|---|---|
| `MALFORMED_JSON` | 400 (413 if the body exceeds 1 MiB) | The body is not valid JSON for the endpoint: syntax error, wrong type, unknown field, or more than one JSON value. |
| `INVALID_DIMENSION` | 400 | A room dimension is not positive and finite, or the temperature is not finite and above absolute zero (`detail`: `axis`, `value`). Also, on `POST /api/analyze` and `POST /api/compare`, dimensions that are individually valid but give a volume, area, absorption area or RT60 that is not a finite number greater than zero, such as `lx` = `ly` = `1e200` (`detail`: `quantity`). |
| `INVALID_APERTURE` | 400 | An aperture is otherwise invalid (for example an unknown kind or non-positive size). `detail`: `index`. |
| `APERTURE_EXCEEDS_WALL` | 400 | An aperture cannot fit its wall, by total area or by a single dimension or position. |
| `APERTURE_OVERLAP` | 400 | Two apertures occupy intersecting rectangles of the same wall. `detail`: `indexA`, `indexB`, `wall`. |
| `UNKNOWN_MATERIAL` | 422 | An assignment or base material names an id not in the catalog. `detail`: `materialId`. |
| `UNKNOWN_SURFACE` | 400 (422 for an assignment) | A surface id is not one of the room's surfaces. 400 when the geometry rejects it, 422 when an assignment names it. `detail`: `surface`. |
| `SURFACE_OVERFLOW` | 422 | Assignments cover more area than the surface has. `detail`: `surface`, `assignedM2`, `availableM2`. |
| `INVALID_ASSIGNMENT` | 422 | An assignment is invalid, including one that names a surface with no area left to treat. `detail`: `index`, `surface`. |
| `NO_ABSORPTION` | 422 | The room has no absorption at all, so RT60 is undefined. |
| `INVALID_FMAX` | 400 | `fMaxHz` is not positive and finite, exceeds 20000 Hz, or is otherwise rejected by the modal analysis. |
| `ANALYSIS_TOO_LARGE` | 422 | The room and `fMaxHz` together enumerate more modes than the limit (10000). `detail`: `enumerated`, `count`, `limit`. |
| `INVALID_MODE` | 400 | Mode indices are negative, all zero, or otherwise not a valid mode, or the mode field would contain a non-finite number. |
| `INVALID_PLANE` | 400 | `plane` is outside `[0, lz]`. `detail`: `plane`, `lz`. |
| `INVALID_GRID` | 400 | `gridW` or `gridH` is outside 2 to 1024. |
| `INVALID_QUERY` | 400 | A query parameter is not a valid number or integer. `detail`: `parameter`. |
| `NO_SCENARIOS` | 400 | `POST /api/compare` was sent an empty `scenarios` list. |
| `TOO_MANY_SCENARIOS` | 400 | `POST /api/compare` was sent more than 1000 scenarios. `detail`: `count`, `limit`. |
| `INTERNAL` | 500 | An unclassified server-side error; a bug, not a client error. |
| `CANCELLED` | 408 | The request was cancelled, or its deadline passed, before the computation finished. |
