# 0004 — Fixed six-band vector and a version-pinned material catalog

## Status

Accepted (B0). The versioning rule below was first exercised by
[0014](0014-catalog-v2-researched-materials.md), which minted v2 (46 materials)
while leaving v1 frozen and embedded.

## Context

Absorption is frequency-dependent, and essentially every quantity in this system
is a per-band vector rather than a scalar. Two failure modes threaten that:

1. **Band-grid drift.** If bands are addressed by string keys or by
   variable-length slices, nothing stops a five-element vector, a duplicated
   key, a `"1000"` vs `"1k"` mismatch, or a silently misaligned zip of two
   vectors. These are exactly the bugs that produce plausible-looking wrong
   numbers.
2. **Oracle drift.** The B2 reverberation goldens are not arbitrary; they are
   the arithmetic consequence of specific absorption coefficients. Change one
   α value and the expected RT60 changes with it. A catalog that is edited
   casually turns every golden into a moving target, and the usual response —
   loosening the tolerance — destroys the check.

## Decision

**One fixed band grid, closed at six entries:** [125, 250, 500, 1000, 2000,
4000] Hz, addressed by index 0..5.

`octave.Values` is a Go **array** `[6]float64`, not a slice or a map. A vector of
the wrong arity is a compile error, not a runtime surprise, and assignment
copies rather than aliases. `octave.Band` is a named integer type with a `Hz()`
and a `String()`, so bands are never loose strings at a call site.

**The seed catalog is pinned at `v1`.** Its identifier is carried in
`material.CatalogVersion` and asserted by the golden tests. Changing any α value
in `v1` is not permitted; a change means minting `v2` and recomputing the
affected goldens from the new coefficients, deliberately and in one commit.

External catalogs may be supplied at runtime through the JSON loader. They
override the in-memory catalog for a request but never mutate `v1`, and golden
tests always run against the embedded pinned copy.

## Consequences

- Whole classes of band-alignment bug become unrepresentable, which is the point.
- Supporting third-octave bands later would be a breaking change to `octave`, not
  a configuration switch. Accepted: the PRD fixes octave bands, and the Bonello
  criterion — which does count in third-octaves — needs only its own local
  binning of mode frequencies, not a change to the absorption grid.
- Goldens stay deterministic and reproducible from first principles. Anyone can
  recompute the expected RT60 from the §7 table with a calculator.
- The catalog is embedded in the binary, so the core has no network or file
  dependency at rest (see [0001](0001-go-core-python-worker.md)).
