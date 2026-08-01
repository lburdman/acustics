# Room Acoustics Simulator

A backend that answers two questions about a rectangular room, correctly and
verifiably: **how long does sound take to decay**, and **which resonances does
the room impose on it**.

It computes reverberation time (RT60) per octave band by both Sabine and
Eyring-Norris, enumerates and classifies the room's eigenmodes, locates the
Schröder frequency that separates the two regimes, flags problematic modal
overlaps, and exposes all of it over a small HTTP API.

Every number it reports is checked against a golden value with a stated
tolerance. `make validate` prints that ledger.

## The two-regime model, in two sentences

Below the **Schröder frequency** `f_s = 2000·√(RT_mid/V)` the room's eigenmodes
stand apart from one another, so sound is a sparse set of discrete resonances
that boost and cancel at specific positions — this is the *modal* regime, and it
is handled by `internal/modal`. Above `f_s` the modes overlap densely enough to
behave as a statistically diffuse energy field, which is the assumption Sabine
and Eyring are built on — this is the *statistical* regime, handled by
`internal/stats`.

The two are computed separately and **never blended into one curve**; doing so
would produce a result that is wrong in both regimes while looking authoritative.
See [ADR 0002](docs/adr/0002-two-regime-architecture.md).

## Quick start

```sh
make rt        # print the reference room's RT60 per octave band
make test      # full test suite
make validate  # run every PRD golden check -> VALIDATION_REPORT.md
make serve     # HTTP API on :8080
make ci        # lint + build + test + validate, exactly what CI runs
```

Go 1.24+ is the only requirement. The core has **no third-party dependencies**
and makes no network calls; the material catalog is embedded in the binary.

The reference room used throughout — 3.0 × 2.7 × 2.63 m, one wooden door, one
single-glazed window — is the fixture the goldens are derived from:

```
$ make rt
Room 3.00 x 2.70 x 2.63 m   V = 21.303 m3   S = 46.182 m2

band     125    250    500     1k     2k     4k    RT_mid
Sabine  2.51   3.12   2.55   2.82   3.10   2.33     2.821 s
Eyring  2.47   3.09   2.51   2.78   3.06   2.30     2.784 s
```

## Layout

| Path | Contents |
|---|---|
| `cmd/acli` | CLI: reference-room RT60 (the vertical slice) |
| `cmd/server` | HTTP entrypoint |
| `cmd/validate` | golden-check runner, writes `VALIDATION_REPORT.md` |
| `internal/octave` | the fixed 6-band grid and its value vector |
| `internal/geom` | room, surfaces, apertures, net areas |
| `internal/material` | pinned absorption catalog (`v1`) + JSON override loader |
| `internal/stats` | Sabine and Eyring RT60 |
| `internal/modal` | eigenmodes, classification, Schröder, overlaps, proportions |
| `internal/compare` | multi-scenario comparison |
| `internal/engine` | `CalcEngine` seam ([ADR 0005](docs/adr/0005-calcengine-seam.md)) |
| `internal/api` | HTTP handlers and DTOs |
| `internal/golden` | tolerance harness, fixture loader, report renderer |
| `internal/oracle` | client for the external Python validation worker |
| `internal/reference` | the PRD §8 room and its treatment scenarios |
| `testdata/golden` | golden fixtures (JSON) |
| `py-worker` | optional Python validation worker + its JSON contract |
| `web` | minimal frontend |
| `docs/adr` | architecture decision records (MADR) |

## How to read this repository

Read these three documents in order; they answer different questions.

1. **[`PRD.md`](PRD.md)** — *what was asked for and why it is correct.* It is the
   authoritative spec: scope, the batch dependency graph, every golden check with
   its hard numbers and tolerances, and an explicit anti-scope-creep list. When
   the code and the PRD disagree about intent, the PRD wins.

2. **[`STATE.md`](STATE.md)** — *where the work actually got to.* One row per
   batch with its state, commit SHA and notes. It is the resumption point: work
   continues from the first non-`DONE` batch. Any deviation from the PRD is
   recorded there and carries an ADR.

3. **[`docs/adr/`](docs/adr/)** — *why the design is shaped this way.* Numbered,
   immutable, MADR format. ADRs 0001–0006 capture the decisions taken before the
   first line of code; 0007–0012 were added as the decisions were made, not
   reconstructed afterwards. If you read only one, read
   [0002](docs/adr/0002-two-regime-architecture.md) — it explains why there are
   two answers to every question here.

[`VALIDATION_REPORT.md`](VALIDATION_REPORT.md) is generated, not written. It is
the one-glance answer to "is this still correct", with obtained versus expected
for every golden check the PRD names.

**Current state: 73 gating checks, 72 passing, 1 failing.** The failure is a
defect in the PRD's expected value for one scenario, not in the code — the
arithmetic is in [ADR 0010](docs/adr/0010-b2-optimal-golden-deviation.md) and the
tolerance was not widened to hide it.

## Scope

**In:** rectangular rooms, per-surface materials with partial-area assignment,
RT60 by Sabine and Eyring, multi-scenario comparison, modal analysis, HTTP API.

**Out, deliberately:** ray tracing, image-source method, FDTD, auralization,
non-rectangular geometry. Heavy numerical simulation belongs behind the
`CalcEngine` seam in a Python worker, never in the Go core
([ADR 0001](docs/adr/0001-go-core-python-worker.md)).

Air absorption (the `4mV` term) is ignored, which is a declared physical
assumption rather than an oversight: in a room this size its effect is marginal
below 4 kHz. If it is ever added it goes in as a separate term and must not be
folded into the surface α values.

## Testing

Strict TDD throughout: every unit with logic was written test-first, and the
RED evidence is kept in [`docs/TDD_EVIDENCE.md`](docs/TDD_EVIDENCE.md).

Two commands answer two different questions, and the difference matters:

- **`make test`** — *did anything regress?* Unit and golden tests over the
  physics. Green.
- **`make validate`** — *does the implementation match every number the PRD
  states?* Regenerates `VALIDATION_REPORT.md` with obtained versus expected.
  Currently reports one failure, on purpose.

Coverage, `make cover`:

| package | | package | |
|---|---|---|---|
| `internal/octave` | 96.6% | `internal/material` | 82.1% |
| `internal/modal` | 93.1% | `internal/stats` | 81.1% |
| `cmd/acli` | 88.7% | `internal/golden` | 80.6% |
| `internal/oracle` | 84.3% | `internal/engine` | 80.4% |
| `internal/api` | 82.8% | `internal/geom` | 78.1% |

A failing golden is reported as a failure and never resolved by widening its
tolerance or deleting the test. Where the PRD and the arithmetic disagree, both
are recorded and an ADR explains which one is wrong.

The material catalog is pinned at `v1`
([ADR 0004](docs/adr/0004-octave-band-vector-and-pinned-catalog.md)) because
every RT60 golden is the arithmetic consequence of its α values. Changing one
means minting `v2` and recomputing the affected goldens deliberately.

### The external oracle

`py-worker/` holds an independent Python implementation used to cross-check
**modal frequencies only** — the one quantity where a 1:1 comparison against an
outside tool is meaningful. Reverberation time is deliberately *not*
cross-compared: `pyroomacoustics` derives it from a simulated impulse response
and Sabine/Eyring from a diffuse-field assumption, so a tolerance across that gap
would measure nothing ([ADR 0006](docs/adr/0006-validation-strategy.md)).

```sh
make py-test   # the worker's own suite (needs python3 + numpy)
```

`py-worker/CONTRACT.md` specifies the whole wire format, so a worker can be
built against it in any language.

## License

MIT. See [LICENSE](LICENSE).
