# 0008 — An aperture declares its kind explicitly

## Status

Accepted (B1).

## Context

The PRD's data model (§5) defines an aperture as

    Aperture { widthM, heightM: float; onWall: enum(A,B,C,D) }

with no field distinguishing a door from a window. But §B2's default-material
table treats them as different surfaces with very different absorption:

| surface | default material | α at 125 Hz | α at 4 kHz |
|---|---|---|---|
| DOOR | `door_wood` | 0.14 | 0.08 |
| WINDOW | `glass_single` | 0.35 | 0.04 |

And `SurfaceAssignment.surface` is an enum that already contains both `DOOR` and
`WINDOW`, so the rest of the model assumes the distinction exists.

Something has to decide which of the two an opening is. The available options
were: infer it from a heuristic (aspect ratio, whether it reaches the floor),
default it to one kind, or require it.

## Decision

`Aperture` carries a required `Kind` field, `DOOR` or `WINDOW`. An aperture with
an unrecognised or absent kind is rejected with a typed error at construction
time; it is never defaulted.

Apertures of the same kind aggregate into a single surface, because
`SurfaceAssignment` addresses surfaces by kind and has no per-aperture identity.
Two windows on different walls are one `WINDOW` surface whose area is their sum.

## Consequences

- This is an additive departure from the PRD's §5 JSON contract. The API rejects
  an aperture without `kind` as a 400 rather than guessing.
- A heuristic was rejected outright. Getting it wrong swaps a 0.35 absorption
  coefficient for a 0.14 one at 125 Hz — the band where the reference room is
  most reverberant — and it would do so silently, producing a wrong RT60 that
  looks entirely plausible. A required field converts that into a loud error at
  the edge.
- Per-aperture material assignment is not expressible: all windows in a room
  share one material unless partial-area assignment is used to subdivide the
  aggregated surface. This matches the PRD's assignment model and is sufficient
  for the scenarios in scope.
- Adding a third kind later (a hatch, a vent) means extending the enum and the
  defaults table together, which is the intended coupling.
