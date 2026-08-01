# 0003 — Visualization is the modal standing-wave field, not a travelling wave

## Status

Accepted (B0).

## Context

"Room acoustics visualization" attracts a particular kind of decoration:
concentric circles radiating from a source, or a sine wave sliding across the
room. These look like sound and communicate nothing about the room. Worse, they
depict the wrong physics for the regime that actually matters at low frequency.

Below the Schröder frequency (see [0002](0002-two-regime-architecture.md)) the
field is not a travelling disturbance. It is a **standing wave**: a spatially
fixed pattern of pressure nodes and antinodes determined entirely by the room
geometry and the mode indices. A listener does not experience it as motion; they
experience it as "the bass disappears when I sit here". That is the fact a
visualization has to convey.

## Decision

The only field visualization in this project is the **standing-wave pressure
distribution of a selected eigenmode** over a cut plane:

    p(x, y) = cos(nx·π·x/Lx) · cos(ny·π·y/Ly) · cos(nz·π·z/Lz)

normalized to [−1, 1] and returned as a grid from `/api/mode-field`.

Rigid walls impose a Neumann boundary condition — zero particle velocity, hence
a pressure **antinode** at every wall. That is why the expression uses `cos` and
not `sin`. Getting this backwards would place nodes at the walls and invert the
entire picture, so it is asserted directly in the B5 golden checks.

The render is a static 2D heatmap. There is **no time axis and no animation**.

## Consequences

- The output is directly falsifiable, and the B5 goldens do falsify it: mode
  (1,0,0) must show exactly one sign change at x = Lx/2 and be constant in y;
  mode (0,0,1) must be a uniform maximum at z = 0 and vanish at z = Lz/2.
- The default cut plane z = Lz/2 lands on a node for modes with odd `nz`, so
  those modes render as a flat zero field. This is correct physics, not a bug.
  The plane is therefore a request parameter, and the behaviour is documented in
  the API and the frontend so it is not "fixed" by a later contributor.
- Users expecting an animated demo will find this austere. That trade is
  deliberate and is recorded in the PRD's DO-NOT list.
- Nothing in the core depends on the visualization, so it stays cheap to change.
