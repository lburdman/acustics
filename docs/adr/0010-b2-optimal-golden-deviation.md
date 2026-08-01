# 0010 — The B2 "optimal configuration" golden is unreachable as specified

## Status

Accepted (B2). **Resolved** — the defect was in the PRD, not in the code, and
§B2's expected value has been corrected to `RT_mid≈0.448 s` with the ±8%
tolerance unchanged. See *Resolution* below. Figures updated by
[0015](0015-sabine-constant-at-full-precision.md), which adopted Sabine's
constant at full precision; the conclusion was unchanged and the miss was
slightly larger.

The *Context*, *Decision* and *Consequences* sections below are kept verbatim as
the historical record of the deviation and the evidence for correcting the
document; they describe the state of the world before the resolution.

## Context

PRD §B2 states, for the reference room:

> Optimal config (thin carpet on floor; medium curtain on window; 50 mm
> mineral-wool panel: 1.83 m² on wall + 2.5 m² on ceiling) → `RT_mid≈0.40 s`.
> Tolerance ±8%.

Computing that configuration from the §7 catalog gives **RT_mid = 0.448027 s**
(Eyring), which is **+12.007%** away from 0.40 s and therefore outside the ±8%
band of [0.368, 0.432].

The arithmetic, in full, at the three mid bands (S_total = 46.182 m²,
V = 21.303 m³):

| band | A(f) [sabins] | ᾱ | RT60 Eyring [s] |
|---|---|---|---|
| 500 Hz | 5.8614 | 0.12692 | 0.547559 |
| 1 kHz | 7.2673 | 0.15736 | 0.434064 |
| 2 kHz | 8.5616 | 0.18539 | 0.362457 |

RT_mid = (0.547559 + 0.434064 + 0.362457)/3 = **0.448027 s**, using
k = 24·ln(10)/c = 0.161114 (ADR 0015).

Three independent facts point at the PRD's number rather than at this
implementation:

1. **Every other golden in the document reproduces exactly.** B1 geometry
   (21.303 / 46.182 / 8.10 / 26.558), the B2 untreated case (RT_mid 2.7855 vs
   "≈2.78", RT60[125] 2.4760 vs "≈2.47"), the entire B4 mode census (92 modes =
   13 axial + 42 tangential + 37 oblique) and both Schröder values (274.06,
   722.49) land dead on. A formula error would not be this selective.
2. **The shortfall is in the treatment area, and it is a round number.**
   Reaching 0.40 s with this catalog needs **5.20 m²** of mineral wool, against
   the 4.33 m² the PRD specifies (1.83 + 2.5). 4.33 m² is six 0.72 m² panels —
   consistent with §B3's "carpet + 6 panels" — so the panel count is right and
   the expected value looks like an optimistic estimate rather than a derivation.
3. **The deviation has the sign an under-estimate would have.** Too little
   absorption gives too long a decay, which is what is observed.

Air absorption is not the explanation. Adding the 4mV term at 2 kHz moves
RT_mid to ≈0.438 s — still outside the band — and §1 declares it out of scope
anyway.

## Decision

**Do not widen the tolerance. Do not delete the check. Do not adjust the
scenario to hit the number.** PRD §9 forbids all three, and each would convert a
documentation defect into a silent modelling error.

Instead:

1. `internal/reference.Optimal()` encodes the treatment exactly as §B2 words it.
2. The test suite locks the **physically correct** value, 0.448027 s, at ±0.1%
   as a regression guard, so a real error in the formulas still fails the build.
3. A second assertion locks the **size of the deviation** at +12.007% ±0.5. If it
   ever moves — in either direction, including into compliance — the test fails
   and forces this ADR to be revisited rather than silently re-baselined.
4. `cmd/validate` reports the check against the PRD's own 0.40 s ±8% and marks
   it **FAIL**, with obtained versus expected, in `VALIDATION_REPORT.md`.

The distinction is deliberate: `go test` answers "did the physics regress" and
stays green; `make validate` answers "does the implementation match every number
the PRD states" and says no, loudly, with the arithmetic.

## Consequences

- One golden check is permanently red in `VALIDATION_REPORT.md` until the PRD is
  corrected. That is the honest state of the world and it is visible at a glance,
  which is what the report is for.
- CI stays green, because the failing item is a documentation defect rather than
  a code defect, and a permanently red pipeline trains people to ignore it.
  `cmd/validate` supports `-strict` for anyone who wants the opposite policy.
- **To resolve:** either correct §B2's expected value to 0.448 s (recommended —
  the treatment description is self-consistent and matches §B3), or increase the
  specified panel area to 5.20 m². Either way, update this ADR, the fixture
  `testdata/golden/rt60_optimal.json`, and the deviation assertion together.
  *(Done — the first option was taken; see* Resolution *below.)*

## Resolution

**Option taken: correct §B2's expected value to `RT_mid≈0.448 s`.** The ±8%
tolerance is unchanged, no check was deleted, and the treatment description
(thin carpet on the floor, a medium curtain over the window, 1.83 m² of 50 mm
mineral wool on a wall plus 2.5 m² on the ceiling = 4.33 m²) survives verbatim.

**Why this option rather than raising the panel area to 5.20 m².** The treatment
description is self-consistent: 4.33 m² is exactly six 0.72 m² panels, which is
what §B3's "carpet + 6 panels" scenario is built from. Raising the specified
area would not be a local edit to one expected value — it would change the B3
scenario chain, the comparator's golden table, the monotonic-ordering check, and
every downstream fixture that carries the optimal scenario. The expected value
was an optimistic estimate, not a derivation; the geometry of the treatment was
never in doubt. Correcting the estimate is the minimal, truthful change.

**Why the spec says `0.448` and not `0.448027`.** Three decimals make the
corrected value robust under either reading of §B2's formula line. With Sabine's
constant as the PRD writes it, rounded to `0.161`, the answer is **0.447710 s**;
with the constant at full precision, `k = 24·ln(10)/c = 0.161114` as adopted in
[ADR 0015](0015-sabine-constant-at-full-precision.md), it is **0.448027 s**.
Both round to **0.448**, so the spec value does not silently depend on which
constant a reader assumes. The full-precision figure 0.448027 s remains the
implementation's physical answer and is locked at ±0.1% as a regression guard.

**Files changed by this resolution:**

- `PRD.md` §B2 — expected value `0.40` → `0.448`, tolerance untouched, with an
  inline note recording the correction and pointing here.
- `docs/adr/0010-b2-optimal-golden-deviation.md` — this section, and the status.
- `docs/adr/0015-sabine-constant-at-full-precision.md` — a pointer noting that
  the FAIL its impact table records was subsequently resolved this way.
- `internal/stats/stats_test.go` — `TestGoldenB2OptimalConfiguration`: the
  deviation lock and the inverted "still fails the PRD" assertion are replaced by
  a positive assertion that RT_mid satisfies the corrected `0.448 s ±8%`. The
  ±0.1% physics guard and the spectrum check are unchanged.
- `internal/validation/checks.go` — the B2 optimal check now reports against
  0.448 s ±8%.
- `internal/validation/validation.go` — the report preamble no longer narrates a
  failing check.
- `internal/reference/scenarios.go` — `Optimal()`'s doc comment.
- `testdata/golden/rt60_optimal.json` — the `note` field only; every numeric
  field is byte-identical.
- `STATE.md`, `README.md`, `VALIDATION_REPORT.md` (generated) — resolved state
  and refreshed check counts.
- `docs/TDD_EVIDENCE.md` — a dated pointer only; the historical transcript is
  left exactly as it was recorded.
