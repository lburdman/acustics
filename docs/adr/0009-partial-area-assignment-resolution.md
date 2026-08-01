# 0009 — How partial-area assignment and the base material resolve

## Status

Accepted (B2).

## Context

PRD §B2 requires that a surface accept N material assignments summing to at most
its area, with the remainder falling back to a default. Two details are
under-specified, and both change the answer.

**1. What does an assignment with no `areaM2` mean?** Either "the whole surface"
or "whatever area is left". The second is more ergonomic but ambiguous the
moment two such assignments land on the same surface, and it makes the result
depend on assignment order.

**2. What does `baseMaterialId` override?** §B2 says the remainder takes the
surface's default "per the defaults table … unless the request declares
`baseMaterialId` to override". Read literally that replaces every entry in the
table, including `DOOR → door_wood` and `WINDOW → glass_single`. But §5 lists
`baseMaterialId` as a non-optional field of `AnalysisRequest`, and a request
that always carries it would then never see the door and window defaults at all
— which contradicts the B2 golden, whose 2.78 s depends on the door being wood
and the window being glass.

## Decision

**A missing `areaM2` means the entire surface.** No ordering rules, no implicit
"remainder" semantics. Two assignments on one surface are simply two areas that
must fit; if a whole-surface assignment is combined with anything else the sum
exceeds the surface and the existing overflow error fires. Zero-area assignments
are no-ops rather than errors.

**`baseMaterialId` overrides the default for the structural surfaces only** —
floor, ceiling, and the four walls. `DOOR` and `WINDOW` always keep their
kind-specific defaults unless explicitly assigned.

The resolver runs before any arithmetic: it turns a plan into a list of patches
that exactly tile the room, and the tiling is asserted (`Σ patch areas ==
S_total`) for every plan the tests exercise.

## Consequences

- The B2 golden is reproducible whether or not a caller sends `baseMaterialId`,
  which resolves the contradiction between §5 and §B2 without changing either
  number.
- A caller who genuinely wants a concrete door has to say so. That is one extra
  assignment, and it is explicit rather than a side effect of a field named
  "base material".
- Covering a surface twice is an error, not a last-write-wins overwrite. Silent
  overwriting would let a typo remove treatment without any signal.
- Float tolerance on the overflow check is 1e-9 m², so areas a caller derived
  arithmetically (`8.1 - 2.5`) do not trip it, while any real over-subscription
  still does.
- Assignment order never affects the result, so a request can be reordered or
  its assignments merged without changing the answer.
