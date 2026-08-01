# 0002 — Two acoustic regimes, computed separately and never blended

## Status

Accepted (B0).

## Context

A room does not behave the same way at all frequencies, and the difference is
not a matter of degree — it is a change of physical model.

Below the **Schröder frequency**

    f_s = 2000 · √(RT_mid / V)

the room's eigenmodes are sparse enough that individual modes stand apart. Sound
here is a small set of discrete resonances: specific frequencies boosted or
cancelled at specific positions. Statistical assumptions do not apply, because
there is no diffuse field to average over.

Above f_s, modal density is high enough that modes overlap continuously. Sound
behaves as a statistically diffuse energy field, and Sabine/Eyring — which
assume exactly that — become meaningful.

For the reference room (V = 21.3 m³) f_s lands at 274 Hz treated and 722 Hz
untreated. Both regimes are squarely inside the audible range, so neither can be
dismissed.

## Decision

The two regimes are modelled by **two separate computations that are never
averaged, interpolated or blended into a single curve**:

- `internal/stats` owns the statistical regime: RT60 per octave band, Sabine and
  Eyring.
- `internal/modal` owns the modal regime: eigenmode enumeration, classification,
  overlap detection, room-proportion criteria.

The Schröder frequency is reported as an explicit output so a consumer can see
*where* the boundary falls, but no code path uses it to switch, weight or
crossfade between the two models.

The one permitted coupling is directional and physical: `f_s` depends on
`RT_mid`, which comes from the statistical model. Modal results never feed back
into the statistical ones.

## Consequences

- `AnalysisResponse` carries both result sets plus `schroederHz`, and it is the
  consumer's job to read each in its own frequency range. This is honest but
  demands more of the reader than a single smooth curve would.
- A statistical RT60 reported at 125 Hz is, strictly, outside the model's domain
  of validity for this room. We still report it — the value is well defined and
  conventionally used — but the presence of `schroederHz` in the same response
  is what tells the reader how much to trust it.
- Any future request to "merge the two into one number" must be refused or
  raised as a new ADR. Blending them would produce a curve that is wrong in both
  regimes while looking authoritative.
- Validation follows the same split: statistical results are checked against
  statistical oracles, modal results against modal ones. See
  [0006](0006-validation-strategy.md).
