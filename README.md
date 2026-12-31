# Room Acoustics Simulator

A backend that answers two questions about a rectangular room, correctly and
verifiably: **how long does sound take to decay**, and **which resonances does
the room impose on it**.

It computes reverberation time (RT60) per octave band by both Sabine and
Eyring-Norris, enumerates and classifies the room's eigenmodes, locates the
Schröder frequency that separates the two regimes, flags problematic modal
overlaps, and exposes all of it over a small HTTP API
(reference: [docs/API.md](docs/API.md)).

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
go run ./cmd/acli -modes   # ...plus the modal census (-fmax sets the ceiling)
go run ./cmd/acli -all -modes -json   # the same report as one JSON document
make test      # full test suite
make validate  # run every PRD golden check -> VALIDATION_REPORT.md
make serve     # HTTP API on :8080
make ci        # lint + build + test + validate, exactly what CI runs
```

To build, run and smoke-test the server and its frontend, see
[docs/DEPLOY.md](docs/DEPLOY.md).

Go 1.24+ is the only requirement. The core has **no third-party dependencies**
and makes no network calls; the material catalog is embedded in the binary.

The reference room used throughout — 3.0 × 2.7 × 2.63 m, one wooden door, one
single-glazed window — is the fixture the goldens are derived from:

```
$ make rt
Room 3.00 x 2.70 x 2.63 m   V = 21.303 m3   S = 46.182 m2

band     125    250    500     1k     2k     4k    RT_mid
Sabine  2.51   3.13   2.55   2.82   3.10   2.33     2.823 s
Eyring  2.48   3.09   2.51   2.79   3.06   2.30     2.785 s
```

## Layout

| Path | Contents |
|---|---|
| `cmd/acli` | CLI: reference-room RT60 (the vertical slice); `-modes` adds the modal census |
| `cmd/figure` | draws the reference room's modal census as an SVG (`make figure`) |
| `cmd/server` | HTTP entrypoint |
| `cmd/server/webjs` | Node tests of the frontend's JavaScript, run by `go test` (skipped without `node`) |
| `cmd/validate` | golden-check runner, writes `VALIDATION_REPORT.md` |
| `internal/octave` | the fixed 6-band grid and its value vector |
| `internal/geom` | room, surfaces, apertures, net areas |
| `internal/material` | pinned absorption catalog (`v1` frozen, `v2` default) + JSON override loader |
| `internal/stats` | Sabine and Eyring RT60 |
| `internal/modal` | eigenmodes, classification, Schröder, overlaps, proportions |
| `internal/damping` | how fast each mode decays and how wide it is, from the room's absorption and where it sits |
| `internal/compare` | multi-scenario comparison |
| `internal/engine` | `CalcEngine` seam ([ADR 0005](docs/adr/0005-calcengine-seam.md)) |
| `internal/api` | HTTP handlers and DTOs |
| `internal/golden` | tolerance harness, fixture loader, report renderer |
| `internal/validation` | the PRD's golden checks in one place, obtained versus expected, behind `cmd/validate` |
| `internal/oracle` | client for the external Python validation worker |
| `internal/reference` | the PRD §8 room and its treatment scenarios |
| `testdata/golden` | golden fixtures (JSON) |
| `py-worker` | optional Python validation worker + its JSON contract |
| `web` | minimal frontend |
| `docs/adr` | architecture decision records (MADR) |
| `docs/CATALOG_SOURCES.md` | provenance for every absorption coefficient |
| `docs/ORCHESTRATION_PROMPT.md` | session prompt for delegating multi-agent work |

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
   first line of code; 0007–0022 were added as the decisions were made, not
   reconstructed afterwards. If you read only one, read
   [0002](docs/adr/0002-two-regime-architecture.md) — it explains why there are
   two answers to every question here.

[`VALIDATION_REPORT.md`](VALIDATION_REPORT.md) is generated, not written. It is
the one-glance answer to "is this still correct", with obtained versus expected
for every golden check the PRD names.

**Current state: 78 gating checks, 78 passing, 0 failing.** The one
long-standing failure was a defect in the PRD's expected value for the B2
optimal scenario, not in the code; it was resolved by correcting that value —
the arithmetic is in
[ADR 0010](docs/adr/0010-b2-optimal-golden-deviation.md) and no tolerance was
widened to obtain the pass.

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
  Currently reports no failing gating checks.

Coverage, `make cover`:

| package | | package | |
|---|---|---|---|
| `internal/octave` | 96.6% | `internal/api` | 84.8% |
| `internal/modal` | 92.6% | `internal/engine` | 84.3% |
| `cmd/acli` | 90.2% | `internal/oracle` | 83.6% |
| `internal/material` | 87.8% | `internal/geom` | 80.9% |
| `internal/stats` | 85.9% | `internal/golden` | 80.6% |

A failing golden is reported as a failure and never resolved by widening its
tolerance or deleting the test. Where the PRD and the arithmetic disagree, both
are recorded and an ADR explains which one is wrong.

The material catalog is versioned and pinned
([ADR 0004](docs/adr/0004-octave-band-vector-and-pinned-catalog.md)) because
every RT60 golden is the arithmetic consequence of its α values. `v2` is the
default — 47 materials — and `v1`, the PRD §7 seven, stays frozen and embedded so
results recorded against it remain reproducible. A test asserts that v2 carries
every v1 coefficient unchanged, which is what lets the catalog grow without any
golden silently measuring a different room
([ADR 0014](docs/adr/0014-catalog-v2-researched-materials.md)).

Provenance for all 47 materials — publication, measurement standard, and every
clamped value — is in [`docs/CATALOG_SOURCES.md`](docs/CATALOG_SOURCES.md). No
coefficient was interpolated, estimated or invented.

### The external oracle

`py-worker/` cross-checks two things, against two different oracles, and is
careful about which is which:

- **Modal frequencies** against its own numpy implementation of the eigenvalue
  equation. `pyroomacoustics` has no eigenmode API, so it cannot help here — and
  the worker reports `oracle: independent` even when the library is installed,
  rather than claiming a provenance it does not have.
- **Sabine and Eyring** against `pyroomacoustics.Room.rt60_theory`, which
  implements the same statistical model. This *is* a third-party 1:1 check. Both
  sides use Sabine's constant at full precision, `24·ln(10)/c`
  ([ADR 0015](docs/adr/0015-sabine-constant-at-full-precision.md)), so the
  expected bias is zero and the check asserts that only float noise remains.

The image-source RT60 is still never compared against the statistical one: those
are different physical models and a tolerance across that gap would measure
nothing ([ADR 0006](docs/adr/0006-validation-strategy.md),
[ADR 0013](docs/adr/0013-pyroomacoustics-validates-the-statistical-core.md)).

```sh
pip install numpy pyroomacoustics
make py-test   # numpy alone is enough; pyroomacoustics adds the statistical check
```

`py-worker/CONTRACT.md` specifies the whole wire format, so a worker can be
built against it in any language.

## License

MIT. See [LICENSE](LICENSE).
