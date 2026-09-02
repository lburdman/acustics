# PRD — Room Acoustics Simulator (Backend-first)

**Version:** 3 (revised over 3 critique rounds) · **Status:** Executable by an autonomous agent (SDD + Strict TDD + Engram)
**Stack:** Go 1.24+ core · optional Python worker (validation / heavy simulation) · minimal deferred frontend
**Focus:** correct, verifiable, resumable backend. Frontend just "understandable".

---

## 0. How an autonomous agent should read this document

This PRD is meant for a long, unsupervised run. Execution rules:

1. **Work batch by batch in topological order (§4).** Do not start a batch until its dependencies are in state `DONE`.
2. **Strict TDD is mandatory.** Every task with logic is implemented test-first: write the test (RED), run it and confirm it fails, implement (GREEN), refactor. Keep RED/GREEN evidence.
3. **Definition of Done (DoD) per batch (§3).** A batch is `DONE` only if: it compiles, all its tests pass, its golden checks pass within tolerance, and the commit is made.
4. **Resumability.** After each batch, update `STATE.md` (§2.3) and record a checkpoint in Engram (`mem: batch <id> done, <summary>`). If the run is interrupted, the next start reads `STATE.md` + Engram and continues from the first non-`DONE` batch.
5. **Autonomy guardrails (§9).** If a batch gets blocked, do not improvise: mark it `BLOCKED` with the reason in `STATE.md`, skip to the next batch whose dependencies are ready, and continue. Do not delete prior work. Do not relax tolerances to "pass" a test.
   - **Engram checkpoint (exact format):** on closing a batch, record a memory with the line `PRD-acoustics: batch <id> DONE — <commit-sha> — <one-line summary of what was delivered and golden checks OK/NA>`. If it ends `BLOCKED`: `PRD-acoustics: batch <id> BLOCKED — <cause>`. This lets the progress be reconstructed without re-reading all the code.
6. **Priority under conflict:** correct and ugly > pretty and hollow. Validated numbers > features. If you must cut something for time, cut visualization, never validation.

---

## 1. Scope and non-scope

**In scope (this delivery):** rectangular ("shoebox") room; per-surface material assignment with partial areas; RT60 per octave band with Sabine and Eyring-Norris; multi-scenario comparator; modal analysis (enumeration, axial/tangential/oblique classification, Schröder, overlaps, proportion ratios); HTTP API; cross-validation against external oracles.

**Non-scope (deferred to Python worker or future phases):** ray tracing / image-source method / geometric impulse response; FDTD; auralization; non-rectangular rooms; bass traps with resonant modeling; rich visualization (only a modal-field endpoint + a minimal 2D render is delivered).

**Declared physical assumption:** air absorption (the `4mV` term) is ignored. In a small office its effect at 4 kHz is marginal; adding it is optional and MUST NOT block any batch. If added, it goes as a separate term, not mixed into the surface α values.

---

## 2. Repo foundations

### 2.1 Structure
```
/cmd/server          HTTP entrypoint
/internal/geom       geometry, surfaces, apertures
/internal/material   per-band coefficient catalog + loader
/internal/stats      Sabine, Eyring
/internal/modal      modes, classification, Schröder, ratios, pressure field
/internal/compare    multi-scenario engine
/internal/engine     CalcEngine interface (seam for the Python worker)
/internal/api        HTTP handlers + DTOs (JSON)
/testdata/golden     fixtures with expected values (JSON)
/py-worker           optional Python worker (pyroomacoustics) — batch 6
/web                 minimal frontend — batch 8
/docs/adr            Architecture Decision Records (MADR format)
README.md            project overview, build/run/test instructions
LICENSE              MIT
.gitignore, Makefile, CI config (.github/workflows or equivalent)
STATE.md             progress state (resumability)
VALIDATION_REPORT.md final validation report (generated)
```

### 2.2 Conventions
- Fixed octave bands: `[125, 250, 500, 1000, 2000, 4000]` Hz. Represent as index 0..5, never loose strings.
- `c = 343.0 m/s` as default; parametrizable by temperature: `c = 331.3 * sqrt(1 + T/273.15)`.
- All areas in m², volume in m³, frequencies in Hz, RT60 in s.
- Typed errors, never `panic` in the calculation path. Input validation at the edge (API), not in the core.
- Commits: `feat(batch-N): ...`, `test(batch-N): ...`, `fix(batch-N): ...`. One batch = one or more atomic commits.

### 2.3 STATE.md (format)
A table with one row per batch: `id | title | state (TODO/DOING/BLOCKED/DONE) | commit sha | note`. The agent updates it when closing each batch. It is the source of truth for resuming.

### 2.4 Repository quality & Architecture Decision Records (ADRs)
Build a repository a senior engineer would be comfortable inheriting, not a scratch dump. Concretely:
- **README.md** with: what the project is, the two-regime model in two sentences, how to build/run/test, and how to read this PRD + `STATE.md`.
- **LICENSE** (MIT), **.gitignore** (Go + Python), a working **CI** config that runs `build`, `vet`, `test`, `validate`.
- **Conventional commits** and atomic history (§2.2). No giant "did everything" commits.
- **ADRs in `/docs/adr`** using MADR format (`NNNN-title.md`, sections: Context, Decision, Status, Consequences). Every non-obvious architectural choice gets an ADR — record the decision **as it is made**, not retroactively at the end. When a batch forces a design choice (e.g. how partial-area assignment resolves, how the CalcEngine seam is shaped), add or update an ADR in the same commit.
- **Seed ADRs to create in B0** (decisions already taken; write them up so the rationale is captured):
  - `0001-go-core-python-worker.md` — Go for the closed-form core (statistical + modal); Python worker reserved for heavy/reference simulation only.
  - `0002-two-regime-architecture.md` — modal below the Schröder frequency, statistical above; the two are computed separately and never blended.
  - `0003-modal-visualization-standing-wave.md` — visualization is the modal standing-wave pressure field, explicitly NOT a decorative traveling-wave animation.
  - `0004-octave-band-vector-and-pinned-catalog.md` — fixed 6-band `OctaveValues` vector; material catalog is versioned/pinned so goldens stay deterministic.
  - `0005-calcengine-seam.md` — a `CalcEngine` interface isolates computation so heavy work can move to an out-of-process worker without touching the core.
  - `0006-validation-strategy.md` — statistical RT validated against golden/textbook values; modal frequencies validated against pyroomacoustics; the two methods are never cross-compared as equals.
- New architectural decisions taken during the run get their own ADR (0007+), referenced from the relevant `STATE.md` note.

---

## 3. Definition of Done (applies to every batch)
A batch is `DONE` when **all** hold:
- [ ] Code compiles (`go build ./...` clean).
- [ ] `go vet ./...` clean; `gofmt` applied.
- [ ] Batch tests pass (`go test ./... -run <package>`), with prior RED evidence recorded.
- [ ] Batch golden checks within tolerance (default ±5% unless the batch states otherwise).
- [ ] `STATE.md` updated and Engram checkpoint recorded.
- [ ] Commit made with a conventional message.

---

## 4. Batches (dependency graph)

```
B0 ──▶ B1 ──▶ B2 ──▶ B3
              │
              └────▶ B4 ──▶ B5
B2,B4 ─────────────▶ B6 (validation)
B2,B3,B4 ──────────▶ B7 (API)
B4 ────────────────▶ B8 (frontend, deferrable)
```
Suggested overnight execution order: **B0 → B1 → B2 → B3 → B4 → B5 → B7 → B6 → B8**. B6 (Python worker) and B8 (frontend) are deferrable: if time is tight, leave them `TODO` and prioritize getting B0–B5 + B7 to `DONE` and validated.

**Relative sizing (to budget the night):** B0 S · B1 S · B2 M (critical) · B3 S · B4 L (critical) · B5 S · B6 M (deferrable) · B7 M · B8 M (deferrable). The "critical" ones (B2, B4) are where validation effort goes; do not trim their tests to save time.

**Early vertical slice (top priority):** as soon as B0+B1+B2 are `DONE`, add a small CLI command (`cmd/acli`) that prints the reference room's RT60 per band. That way, even if the run stops early, in the morning there is something executable and correct that demonstrates the core, not just packages. This slice is completed before moving on to B3/B4.

---

### B0 — Scaffold + test harness + fixtures + repo hygiene
**Goal:** repo compiling with local CI, golden-test infrastructure, and baseline repo quality in place.
**Tasks:** `go mod init`; folder structure (§2.1); base types (`Band`, `OctaveValues [6]float64`, `Room`, `Surface`, `Material`); JSON fixture loader from `/testdata/golden`; a `Makefile` with `build`, `test`, `lint`, `validate`; a harness that compares expected vs obtained `OctaveValues` with configurable tolerance. Add **README.md, LICENSE (MIT), .gitignore, CI config**, and the **six seed ADRs** listed in §2.4.
**Deliverable:** `make test` runs (even with 0 domain tests), `make validate` exists, CI passes, and `/docs/adr` contains ADR 0001–0006.
**Extra DoD:** the tolerance harness has its own unit test (compares vectors within ±X%).

### B1 — Geometry and material catalog
**Goal:** model the room and per-band materials.
**Tasks:**
- `geom`: given `Room{Lx,Ly,Lz}` compute `V`, floor/ceiling area, perimeter, gross wall area; subtract apertures (`Aperture{width,height,onWall}`) from the area of the wall that contains them; expose `Surfaces()` with the net area of each surface.
- `material`: struct `Material{ID, Name, Alpha OctaveValues}`; embedded seed catalog (§7); loader allowing override from external JSON.
- Validations: dimensions > 0; sum of apertures per wall ≤ that wall's gross area (typed error otherwise).
**Deliverable:** `geom.Surfaces()` and `material.Catalog()`.
**Golden check (reference room 3×2.7×2.63, door 0.62×2, window 1.82×1.2):**
`V=21.303`, `S_total≈46.18`, `floor=ceiling=8.10`, `net_walls≈26.56`. Tolerance ±0.5%.

### B2 — Statistical core (Sabine + Eyring) — CRITICAL
**Goal:** RT60 per band, two methods.
**Tasks:**
- `A(f) = Σ_i S_i·α_i(f)` per band, supporting **partial areas**: a surface may have N assignments summing ≤ its area; the remainder takes that surface's **default material** per the defaults table (floor→`concrete_painted`, ceiling→`concrete_painted`, walls→`concrete_painted`, door→`door_wood`, window→`glass_single`), unless the request declares `baseMaterialId` to override. Typed error if a surface's assignments exceed its area.
- **Determinism:** the RT60 goldens below assume the §7 catalog v1 (pinned version). If the catalog changes, goldens are recomputed; tests reference `catalog_version = "v1"`.
- Sabine: `RT60(f)=0.161·V/A(f)`.
- Eyring: `RT60(f)=0.161·V/(−S_total·ln(1−ᾱ(f)))`, `ᾱ=A/S_total`, clamp `ᾱ≤0.99`.
- `RT_mid = mean(RT60[500], RT60[1k], RT60[2k])`.
**Golden checks (Eyring, reference room):**
- No treatment → `RT_mid≈2.78 s`, `RT60[125]≈2.47 s`. Tolerance ±5%.
- Optimal config (thin carpet on floor; medium curtain on window; 50 mm mineral-wool panel: 1.83 m² on wall + 2.5 m² on ceiling) → `RT_mid≈0.448 s`. Tolerance ±8%. *(Corrected: this line originally stated `≈0.40 s`, a value the treatment described here cannot reach. The treatment description is unchanged and the tolerance stays ±8%; only the expected value was amended. Full arithmetic in [ADR 0010](docs/adr/0010-b2-optimal-golden-deviation.md).)*
- Invariant: for every scenario, `RT_Eyring ≤ RT_Sabine` in each band. **Mathematically guaranteed** (since `−ln(1−ᾱ) ≥ ᾱ` for `ᾱ∈(0,1)`, converging as `ᾱ→0`), so this test is a legitimate regression guard: if it fails, there is a bug in one of the two formulas.

### B3 — Multi-scenario comparator
**Goal:** run N configurations and tabulate.
**Tasks:** `Compare([]Scenario) → RT60 table per band per method per scenario, with RT_mid`. Without needlessly recomputing geometry.
**Golden check:** replicate the real room's comparison table (no treatment / carpet+6 panels / optimal) and verify monotonic ordering of RT_mid (more treatment ⇒ lower RT_mid).

### B4 — Modal core
**Goal:** eigenmodes and their metrics.
**Tasks:**
- Enumerate `(nx,ny,nz)` with `f=(c/2)·√[(nx/Lx)²+(ny/Ly)²+(nz/Lz)²]` up to `f_max` (default 300 Hz).
- Classify by count of nonzero indices: 1→axial (weight 1.0), 2→tangential (0.5), 3→oblique (0.25).
- `f_schroeder = 2000·√(RT_mid/V)` (receives RT_mid from B2).
- Overlap detection: mode pairs with `|Δf|/f < threshold` (default 5%) → mark as a peak.
- Proportion ratios: Bolt check (recommended Lx:Ly:Lz ranges) and Bonello criterion (per-third-octave modal count non-decreasing).
**Golden checks (reference room, c=343):**
- First axials n=1: X=57.17, Y=63.52, Z=65.21 Hz (±0.1 Hz).
- Tangential (1,1,0)=85.46; oblique (1,1,1)=107.49 Hz.
- Total modes ≤300 Hz: 92 (13 axial / 42 tangential / 37 oblique).
- **Key overlap:** Y(63.52) and Z(65.21) are 2.7% apart → MUST be flagged as a peak. If not flagged, the batch is NOT `DONE`.
- Schröder: RT_mid=0.40 ⇒ 274 Hz; RT_mid=2.78 ⇒ 722 Hz. (±2%)

### B5 — Modal pressure field (for correct viz)
**Goal:** standing-wave pressure grid of a mode, over a cut plane.
**Tasks:** for `(nx,ny,nz)` over a **horizontal plane at fixed height z** (default `z=Lz/2`; parametrizable), `p(x,y) = cos(nx·π·x/Lx)·cos(ny·π·y/Ly)·cos(nz·π·z/Lz)` normalized to [−1,1]; return a parametrizable grid (default 64×64). Rigid-wall boundary condition (Neumann): pressure antinode at the walls, hence `cos` and not `sin`.
**Plane note:** for modes with `nz>0`, the `z=Lz/2` cut lands on a node of that axis (the `cos(nz·π/2)=0` factor for odd nz) and the field looks flat; that is correct. To inspect those modes, the client can request another `z`. Document this so it is not read as a bug.
**Golden check:** the axial mode (1,0,0) has exactly one node at `x=Lx/2` (sign change) and is constant in y. The (0,0,1) mode at `z=0` is a uniform maximum and at `z=Lz/2` is ~0. Numerically verifiable.

### B6 — Validation worker (Python / pyroomacoustics) — deferrable
**Goal:** external oracle, used for what fits each method.
**Methodological caution:** `pyroomacoustics` computes RT60 via image-source / ray tracing, which is **not** directly comparable to the statistical RT60 of Sabine/Eyring — do not cross those numbers as if they were the same. The worker validates:
  - **Modal frequencies** of the Go core against the room's eigenmodes (legitimate 1:1 comparison).
  - Optionally, the image-source RT60 as an **order-of-magnitude reference** (not as equality), noting the expected per-method difference.
The statistical RT60 is validated against the B2 goldens and textbook cases, not against pyroomacoustics.
**Tasks:** Python worker invokable via `engine.CalcEngine`; dumps results to `VALIDATION_REPORT.md` distinguishing "exact comparison" (modal) from "order reference" (RT).
**Extra DoD:** document the seam (JSON in/out contract) even if the worker is not implemented tonight; the core MUST NOT assume local computation.

### B7 — HTTP API
**Goal:** expose the core.
**Endpoints:**
- `POST /api/analyze` → statistical + modal + Schröder → `AnalysisResponse`.
- `GET  /api/materials` → catalog.
- `POST /api/compare` → comparison table.
- `GET  /api/mode-field?nx=&ny=&nz=&plane=` → pressure grid (B5).
**Tasks:** input validation at the edge; errors → 4xx with a typed body; happy path → 200. Integration test per endpoint (httptest).
**Error cases to cover (each with a test):** dimension ≤ 0 → 400; aperture exceeding its wall area → 400; nonexistent `materialId` → 422; `fMaxHz` ≤ 0 → 400. Error body: `{code, message}`.
**Golden check:** `POST /api/analyze` with the reference room returns the same numbers as B2/B4 (end-to-end regression).

### B8 — Minimal frontend — deferrable
**Goal:** understandable, nothing more.
**Tasks:** lightweight HTML+JS (no mandatory framework) consuming the API: dimensions form + material assignment; RT60-per-band table; mode list colored by type; 2D heatmap of the selected mode from `/api/mode-field`. No visual polish.

---

## 5. Data model (JSON contracts)
```
Room { Lx, Ly, Lz: float; temperatureC?: float }
Aperture { widthM, heightM: float; onWall: enum(A,B,C,D) }
SurfaceAssignment { surface: enum(FLOOR,CEILING,WALL_A,WALL_B,WALL_C,WALL_D,DOOR,WINDOW); materialId: string; areaM2?: float }
Material { id, name: string; alpha: [6]float }   // fixed band order
AnalysisRequest { room: Room; apertures: Aperture[]; assignments: SurfaceAssignment[]; baseMaterialId: string; fMaxHz?: float }
Mode { nx,ny,nz: int; freqHz: float; type: enum(AXIAL,TANGENTIAL,OBLIQUE); energyWeight: float }
AnalysisResponse {
  rt60: { sabine: [6]float; eyring: [6]float };
  rtMid: { sabine: float; eyring: float };
  schroederHz: float;
  modes: Mode[];
  overlaps: [{ a: Mode; b: Mode; deltaPct: float }];
  proportion: { boltOk: bool; bonelloOk: bool };
}
```

## 6. Definition of "correct" (oracles)
- Statistical golden: B2 values (above), declared tolerance.
- Modal sanity: cube L³ ⇒ axials exactly at `n·c/(2L)`.
- amroc cross-check: the B4 modal goldens were **derived to match amroc's model** (https://amcoustics.com/tools/amroc). It is not a live check (amroc has no API): the agent validates against B4's tabulated values, and manual verification against amroc is left as an optional human task.
- pyroomacoustics cross-check (B6): external oracle **for modal frequencies only** (see methodological note in B6).
- Schröder coherence: B4 values.

## 7. Seed material catalog (α per band 125→4k)
| id | material | 125 | 250 | 500 | 1k | 2k | 4k |
|----|----------|-----|-----|-----|----|----|----|
| concrete_painted | Painted concrete/plaster | 0.01 | 0.01 | 0.02 | 0.02 | 0.02 | 0.03 |
| glass_single | Single glazing | 0.35 | 0.25 | 0.18 | 0.12 | 0.07 | 0.04 |
| door_wood | Wooden door | 0.14 | 0.10 | 0.08 | 0.08 | 0.08 | 0.08 |
| carpet_thin | Thin carpet on hard floor | 0.02 | 0.03 | 0.05 | 0.10 | 0.30 | 0.40 |
| foam_50 | 50 mm acoustic foam | 0.10 | 0.25 | 0.60 | 0.85 | 0.95 | 0.98 |
| mineralwool_panel_50 | 50 mm fabric-wrapped mineral-wool panel | 0.20 | 0.55 | 0.85 | 0.95 | 0.90 | 0.85 |
| curtain_medium | Medium curtain (1.5× pleat) | 0.07 | 0.31 | 0.49 | 0.75 | 0.70 | 0.60 |

## 8. End-to-end fixture (real room)
Room 3.0×2.7×2.63 m (V≈21.303, S≈46.18). Door 0.62×2.0 (wall A). Window 1.82×1.2 (wall B). Detail to validate: 2.7 and 2.63 are nearly equal ⇒ Y/Z axials at 63.5/65.2 Hz (Δ2.7%) ⇒ must come out flagged as an overlap.

## 9. Overnight autonomy guardrails
- **Minimum coverage:** every public core function has ≥1 unit test; B2 and B4 additionally carry golden tests. A batch whose logic has no test is not declared `DONE`.
- **Blocking:** if after 2 full RED→attempt-GREEN cycles the batch is still red (or a golden won't fit tolerance without touching the tolerance), mark it `BLOCKED` with the concrete cause and the last error, and move to the next eligible batch. Do not leave the repo non-compiling between batches.
- **Don't break green:** never modify a `DONE` batch to advance another without recording why in `STATE.md`.
- **No undeclared network dependencies** in the Go core (the catalog is embedded). New deps only if indispensable and noted.
- **Final report:** generate `VALIDATION_REPORT.md` with the result of each golden check (pass/fail + obtained vs expected value), for a one-glance morning review.

### DO NOT do (anti-scope-creep — read before "improving" on your own)
- DO NOT implement ray tracing, image-source method, FDTD, or auralization in the core (out of scope; goes to the Python worker if anywhere).
- DO NOT invest in frontend aesthetics: B8 is "understandable", nothing more, and is deferrable.
- DO NOT replace the modal visualization with traveling-wave/circle animation (decorative, incorrect).
- DO NOT add non-rectangular rooms, humidity, or features outside §1.
- DO NOT relax tolerances or delete tests to close a batch.
- When in doubt between "impressive" and "correct and validated": correct and validated.
