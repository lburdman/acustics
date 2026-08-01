# 0012 — The pressure field is never rescaled to fill [−1, 1]

## Status

Accepted (B5).

## Context

PRD §B5 says the pressure field is "normalized to [−1,1]". That phrase has two
readings, and they disagree about the most important case.

The field is a product of three cosines:

    p(x,y) = cos(nx·π·x/Lx) · cos(ny·π·y/Ly) · cos(nz·π·z/Lz)

so it is *already* confined to [−1, 1] with no scaling at all. The other reading
— divide by max|p| so the values span the full range — is what a plotting
library would do by default, and it is wrong here.

Over a horizontal cut at fixed z, the third factor is a constant. Choosing
z = Lz/2 (the default plane) makes `cos(nz·π/2)` **exactly zero for odd nz**, so
the entire field vanishes. That is not a degenerate case to be worked around: it
is the physical statement that the plane lies on a node of that mode, which is
exactly what someone inspecting a mode needs to know.

Rescaling would divide a field of ~1e-17 values by its own maximum and render
full-contrast structure that is not there. The PRD's own B5 golden depends on
this: "(0,0,1) … at z=Lz/2 is ~0. Numerically verifiable."

## Decision

Return the raw cosine product, unscaled. The values lie in [−1, 1] by
construction and nothing is stretched, shifted or per-field normalised.

Because a flat zero field reads as a broken renderer, `Field` carries an
explicit `OnNodalPlane` flag, set when the whole field is within 1e-12 of zero.
`MinValue` and `MaxValue` are reported alongside so a client can pick its own
colour scale knowingly rather than by accident.

The cut plane is a request parameter precisely so that a mode hidden by the
default plane can be inspected from another height.

## Consequences

- A test asserts that mode (0,0,1) at z = Lz/3 yields exactly 0.5 everywhere,
  which fails immediately under any per-field rescaling. That test is the guard
  on this decision.
- The frontend must handle a legitimately flat field, and the API documents it.
  A client that colour-maps `[MinValue, MaxValue]` blindly will still render a
  flat square — correctly.
- Comparing two modes' heatmaps is meaningful, since both are on the same
  absolute scale. Under per-field normalisation they would not be comparable.
- Anyone "fixing" the blank heatmap by normalising will break the B5 golden and
  land here. That is the intended outcome.
