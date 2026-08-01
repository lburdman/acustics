# 0014 — Catalog v2 adds 39 researched materials without altering v1

## Status

Accepted. Applies the versioning machinery defined in
[0004](0004-octave-band-vector-and-pinned-catalog.md).

## Context

The PRD §7 catalog holds seven materials. That is enough to reproduce the
reference room and every golden, and not enough to be useful: it has one carpet,
one glazing, one panel thickness, no bare concrete, no brick, no ceiling tile,
no seating, and no bass trap. A user modelling a real room runs out of options
immediately.

ADR 0004 pinned the catalog precisely because every RT60 golden is the
arithmetic consequence of its α values, and stated the rule for changing it:
mint a new version and recompute the affected goldens, deliberately.

Adding materials is a weaker operation than changing them — no existing
coefficient moves, so no golden's arithmetic changes. But "we only added things"
is exactly the sort of claim that is true when written and false three commits
later, and if it ever became false the goldens would silently be measuring a
different room. A failure of that kind would present as a physics regression
rather than as a data edit, which is the worst possible disguise.

## Decision

**Mint v2 rather than editing v1.** Both are embedded:

| | materials | role |
|---|---|---|
| `catalog_v1.json` | 7 | frozen; reachable via `material.CatalogV1()` so results recorded against v1 stay reproducible |
| `catalog_v2.json` | 46 | the default returned by `material.Catalog()` |

**Make the extension claim machine-checked.**
`TestV2CarriesEveryV1CoefficientUnchanged` walks v1 and asserts every id is
present in v2 with an identical α vector and name. This is the load-bearing test
of this ADR: it is what lets the catalog keep growing without anyone having to
re-verify the goldens by hand.

The proof that it worked: with v2 as default, `cmd/acli` emits byte-identical
RT60 output. The only test failures the switch produced were **version-label
assertions** — no number moved.

**Accept no coefficient without provenance.** All 234 values were read from a
published table; none was interpolated, estimated or invented. Sources, standards
and per-material notes are in [`docs/CATALOG_SOURCES.md`](../CATALOG_SOURCES.md).
Where authorities disagreed (four rows across Bies, Everest and Long) the
two-of-three majority was taken and the dissent recorded rather than resolved
silently.

**Clamp measurement artefacts, and list every one.** Reverberation-room tests
routinely report α above 1.0 — real edge diffraction, not bad data: a finite
specimen intercepts sound that bends around its edges. `Material.Validate`
rejects >1.0 outright, since Eyring needs `ᾱ < 1`, so clamping is mandatory for
ingestion. 13 values across 5 manufacturer rows were clamped to 1.00 and each is
named in the provenance document.

**Guard the physics, not just the schema.** Four behavioural tests encode what
these materials must *do*:

- a membrane bass trap absorbs at low frequency and reflects above — inverting it
  would make the tool recommend the opposite treatment for a boomy room;
- thicker porous absorbers reach lower than thinner ones of the same family;
- no material is all-zero across every band (the signature of an unmeasured
  placeholder rather than a measurement);
- every material in both catalogs passes `Validate`.

## Consequences

- 46 materials, and the goldens are untouched and still passing. The catalog can
  grow again the same way.
- **Per-object absorption is still unsupported, deliberately.** Published
  audience data is in m² (sabins) *per person*, not a dimensionless α. Ingesting
  it into an α catalog would multiply it by an area and produce a confidently
  wrong RT60, so it was excluded rather than converted. Modelling an audience
  means `seat_upholstered_occupied` over the seating area. Real support needs a
  separate concept in the model.
- `material.CatalogVersion` is now `"v2"`, so anything that pinned the literal
  `"v1"` must move. Within this repo that was the golden fixtures, four test
  assertions and one CLI banner — all label changes, no value changes. Outside
  it, a stored analysis carries its catalog version in the result, which is what
  makes this migration detectable rather than silent (ADR 0004).
- The frozen v1 is a permanent maintenance cost: two embedded catalogs, both
  parsed at init. That is the price of being able to reproduce an archived
  number, and it is small.
- One inconsistency is knowingly carried forward: `foam_50`, inherited from v1,
  sits between two mutually inconsistent published curves for its product class.
  It is documented in the provenance file and left frozen, because changing it
  would mean minting v3 and recomputing any golden derived from it.
