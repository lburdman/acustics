# 0022 — Bonello is judged only on complete third-octave bands

## Status

Accepted. Narrows which bands feed the Bonello verdict described in
[0011](0011-bolt-envelope-approximation.md). Bolt, the room ratios, mode
enumeration, overlaps and the wire format are unchanged.

## Context

Modes are enumerated up to `fMaxHz` and binned into base-2 third-octave bands
with centres `1000·2^(n/3)` and edges `centre·2^(±1/6)`. Bonello's criterion
requires the count per band never to decrease from the first non-empty band.

The ceiling rarely falls on a band edge, so the highest band is usually only
partly enumerated. At the default 300 Hz the 315 Hz band spans about
280.6–353.6 Hz, and only the modes up to 300 Hz are counted. That truncated count
is often lower than the one below it, and the verdict was then `false` because of
where the enumeration stopped and not because of the room's shape. A
3.5 × 3.0 × 2.5 m room shows it: its counts rise from 1 to 42 up to the 250 Hz
band, then read 18 in the partial 315 Hz band.

## Decision

The verdict considers only bands whose upper edge is at or below the enumeration
ceiling, with a relative tolerance of `1e−9` for rounding. `CheckProportions`
takes the ceiling as an argument. It is not inferred from the highest mode, which
almost always lies below the ceiling and would discard bands that are complete.

When no complete band holds a mode the verdict is `false`, as for an empty
census.

`thirdOctaveCounts` is unchanged and still lists every band up to the one holding
the highest mode, including a partial one.

Two alternatives were set aside. Enumerating past `fMaxHz` to fill the top band
would make the verdict rest on modes the response does not report. Dropping the
partial band from `thirdOctaveCounts` would take data away from callers for the
sake of a verdict.

## Consequences

- `bonelloOk` can change from `false` to `true` where the only drop was in a
  partial top band. It can also change from `true` to `false` where no complete
  band holds a mode, which needs a ceiling close to the room's lowest mode.
- The last entry of `thirdOctaveCounts` may fall without `bonelloOk` being
  `false`. A client that marks failing bands must apply the same edge rule.
- The verdict still depends on `fMaxHz`: a higher ceiling completes more bands
  for it to judge.
- As before, the census ends at the band of the highest mode. An empty band above
  it is not judged, even if it is complete below the ceiling.
- The reference room still fails: it has 3 modes in the 63 Hz band and 2 in the
  80 Hz band, both complete.
