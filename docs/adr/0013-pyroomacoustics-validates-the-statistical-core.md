# 0013 — pyroomacoustics validates the statistical core; oracle provenance is per-operation

## Status

Accepted. Extends [0006](0006-validation-strategy.md). The +0.0707% bias
described below was **eliminated** by
[0015](0015-sabine-constant-at-full-precision.md), which adopted Sabine's
constant at full precision on this side too; the expected bias is now zero and
the residual is float noise alone.

## Context

`pyroomacoustics` was installed after the initial build. Two things surfaced
immediately, one a defect and one an opportunity.

**The defect.** The worker chose its `oracle` label from what was *importable*,
not from what actually computed the answer:

```python
oracle = detect_oracle()            # "pyroomacoustics" once the library exists
response["result"] = fn(req, oracle)
```

But `validate.modal` ignores that argument entirely and always runs its own
numpy enumeration — because **pyroomacoustics has no eigenmode API at all**. Its
room model exposes `image_source_model`, `measure_rt60` and `rt60_theory`, and
nothing modal. So installing the library silently upgraded the report's claim
from "independent" to "pyroomacoustics" without a single number changing hands.

That is a false provenance claim, and it is worse than the state before: while
the library was absent the label was accurate. The whole point of reporting the
oracle (ADR 0006) is to say how much a comparison is worth, and a label that
tracks `pip list` rather than the call graph says nothing.

**The opportunity.** ADR 0006 observed that "the statistical core has no
external oracle at all", and treated that as unavoidable because the only
external RT60 available was image-source. That is not the whole picture:
`pyroomacoustics.Room.rt60_theory` implements **Sabine and Eyring directly** —
the same statistical model as `internal/stats`, from the same inputs. That is a
legitimate 1:1 comparison, not an order-of-magnitude reference.

## Decision

**1. `oracle` is per-operation and describes what actually ran.**

The response envelope carries two fields, and they are allowed to differ:

| field | meaning |
|---|---|
| `oracle` | what produced *this* result |
| `oracleAvailable` | what could have been used |

`validate.modal` reports `independent` unconditionally. `validate.statistical`
reports `pyroomacoustics` and fails with `ORACLE_UNAVAILABLE` rather than
falling back — a check that quietly degrades to self-comparison is not a check.

**2. A new operation, `validate.statistical`, cross-checks Sabine and Eyring.**

The Go side passes the per-band mean absorption it already resolved, so the
worker never needs the material catalog. This closes the gap ADR 0006 named.

**3. The expected difference is predicted, not tolerated.**

pyroomacoustics uses Sabine's constant at full precision, `24·ln(10)/c =
0.161114`; the PRD fixes the conventional rounded `0.161`. That is a uniform
**+0.0707%** bias at c = 343 m/s. The check subtracts that predicted figure and
asserts the *residual* is float noise — so the assertion is "the difference is
exactly the constant and nothing else", which a genuine formula error could not
satisfy in all twelve band-method pairs at once.

The residual floor is ~1.09e-6 relative, and it is characterised rather than
guessed: pyroomacoustics stores room volume as **float32** (~9e-8) and derives
wall areas from polygon vertices rather than edge products (~-2.8e-8), summed
over six walls. The bound is set at 1e-5 with an order of magnitude of headroom.

## Consequences

- The statistical core now has a real third-party oracle. Combined with the
  closed-form B2 goldens, its two most likely failure modes — a wrong formula
  and a wrong constant — are both covered, and the second is covered *precisely*
  because the constant difference is measured rather than absorbed.
- **The image-source RT60 comparison remains forbidden.** ADR 0006's reasoning is
  untouched: that comparison crosses two physical models. What changed is that a
  *same-model* third-party implementation turned out to exist. The report keeps
  both statements visible so the distinction is not lost.
- `validate.statistical` is skipped, and reported as `NOT RUN`, wherever
  pyroomacoustics is absent. It is an upgrade to validation, never a dependency
  of the core (ADR 0001): `go build`, `go test` and `make validate` all still
  work with no Python at all.
- The `+0.0707%` constant is now a load-bearing number in two places. If the PRD
  ever adopts the unrounded Sabine constant, this ADR, the worker's
  `expectedBiasPct` and `expectedSabineBiasPct` in the validator must move
  together — and the test that pins the residual will fail loudly until they do.
- CI installs pyroomacoustics so the check runs there too.
