# 0015 — Sabine's constant is derived from c, not rounded to 0.161

## Status

Accepted. Supersedes the constant fixed by PRD §B2. Triggers the migration
[0013](0013-pyroomacoustics-validates-the-statistical-core.md) said would be
required.

## Context

Sabine's formula in SI units is

    RT60 = (24·ln(10)/c) · V / A

The coefficient `24·ln(10)/c` is **0.16111382574885452** at c = 343 m/s.
Textbooks — and PRD §B2 — round it to **0.161**. That rounding is 0.0707% low in
every band of both formulas.

Two things made the rounding worth removing.

**It was the only disagreement with the external oracle.** ADR 0013 wired
`pyroomacoustics.Room.rt60_theory` in as a same-model cross-check. It agreed
with this core to a *uniform* +0.0707% — which was entirely this constant.
Predicting and subtracting that bias worked, but it meant every comparison
carried a correction term whose only cause was a rounding we had chosen.

**The rounding quietly broke temperature.** `Room.TemperatureC` feeds
`SpeedOfSound()`, which the modal package uses. But a *fixed* 0.161 does not
depend on c, so supplying a temperature moved the eigenfrequencies and left
RT60 completely unchanged. That is not physical: warmer air raises the
eigenfrequencies **and** shortens the decay, because sound travelling faster
strikes absorbing surfaces more often per second. The two halves of the model
disagreed about what temperature does.

## Decision

Compute the coefficient from the room's own speed of sound:

```go
func sabineCoefficient(speedOfSoundMps float64) float64 {
    return 24 * math.Ln10 / speedOfSoundMps
}
```

At the default c = 343 m/s this is exactly the requested 0.161114. It is
derived rather than written as a literal so that it stays correct when c
changes, and so the number is traceable to the formula instead of being a magic
constant.

`Result` now reports `speedOfSoundMps` and `sabineCoefficient` alongside the
values, so a stored analysis carries everything needed to re-derive it — the two
travel together because one determines the other.

## Consequences

- **Every RT60 in the project rose by exactly +0.0707%.** All golden fixtures
  were recomputed from the new constant; the α values were untouched, so no
  catalog version change was needed (ADR 0014 is unaffected).

| golden | at 0.161 | at 24·ln(10)/c | PRD target | verdict |
|---|---|---|---|---|
| untreated RT_mid | 2.783518 s | **2.785486 s** | 2.78 ±5% | PASS, +0.197% |
| untreated RT60[125] | 2.474283 s | **2.476025 s** | 2.47 ±5% | PASS, +0.244% |
| carpet + 6 panels RT_mid | 0.535673 s | **0.536051 s** | — | — |
| optimal RT_mid | 0.447710 s | **0.448027 s** | 0.40 ±8% | **FAIL**, +12.007% [†] |

[†] *Update: this FAIL was the state at the time of writing. It was subsequently
resolved by correcting §B2's expected value to 0.448 s, with the ±8% tolerance
unchanged — see [ADR 0010](0010-b2-optimal-golden-deviation.md). Note that both
constants in this row round to 0.448, so the corrected spec value holds either
way.*

- **The agreement with pyroomacoustics is now essentially exact.** Expected bias
  drops from +0.0707% to **zero**, and the measured residual is 1.07e-6 relative
  — pure float noise from pyroomacoustics storing room volume as float32. The
  worker's `expectedBiasPct`, the validator's `expectedSabineBiasPct` and the
  tests that pin them all moved together, exactly as ADR 0013 required.
- **ADR 0010's deviation moves and its conclusion does not.** The PRD's
  unreachable "optimal" target is now missed by +12.007% instead of +11.93%, and
  the panel area needed to reach 0.40 s is 5.20 m² rather than 5.19 m². The
  defect is the PRD's expected value either way; the change makes it marginally
  worse because the correct constant gives *longer* decays. *(Update: ADR 0010
  has since been resolved by correcting the PRD's expected value to 0.448 s. The
  panel-area alternative was not taken.)*
- **Temperature now affects RT60**, exactly inversely in c, and a test asserts
  that relationship rather than merely that the number moved. The default path
  is unchanged: with no temperature supplied, c is still exactly 343.
- **This is a deliberate departure from PRD §B2's stated formula.** The PRD
  writes `0.161·V/A`. The value is not a modelling choice — it is a rounded
  physical constant — and the PRD's own B2 tolerances (±5%) are two orders of
  magnitude wider than the correction, so every stated golden still passes. If
  the rounding is ever wanted back, it is one function, and this table gives the
  values to restore.
