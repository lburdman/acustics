# 0011 — Bolt's criterion is implemented as a bounding envelope, not the blob

## Status

Accepted (B4).

## Context

PRD §B4 asks for a "Bolt check (recommended Lx:Ly:Lz ranges)". Bolt's 1946
result is not a set of ranges: it is an irregular **region** on the plane of
room ratios (width/height against length/height), inside which the low-frequency
modal distribution is smooth. Its boundary is a curve published as a figure,
with no closed form and no authoritative digitisation.

Three options were available:

1. Digitise the published figure into a polygon and run a point-in-polygon test.
2. Approximate the region with an axis-aligned envelope on the two ratios.
3. Omit the check.

Option 1 looks the most rigorous and is the least honest: the vertex
coordinates would be invented to a precision the source does not support, and
that invented precision would then be indistinguishable from real precision to
every later reader.

## Decision

Implement Bolt as an **axis-aligned envelope** on the ratios normalised to the
smallest dimension and sorted ascending (1 : r₂ : r₃):

    1.14 ≤ r₂ ≤ 1.90
    1.39 ≤ r₃ ≤ 2.59

The bounds are the corners of the two ratios most commonly quoted as sitting at
opposite ends of Bolt's region — 1 : 1.14 : 1.39 and 1 : 1.90 : 2.59.

The envelope **contains** Bolt's area rather than reproducing it, so the check is
*permissive*: a room in a corner of the rectangle can pass here while sitting
outside Bolt's actual region. It is a screen, not a certificate. The constants
are named and commented at the point of use, and `Proportion.Ratios` carries the
computed ratios out to the caller so anyone can plot the room against a real
Bolt figure themselves.

## Consequences

- `boltOk == false` is strong evidence of a badly proportioned room;
  `boltOk == true` means "not obviously bad" and nothing more. The API field name
  cannot carry that nuance, so the distinction lives here and in the package doc.
- The reference room (1 : 1.027 : 1.141) fails, which is correct and is the
  useful result: its near-cubic shape is precisely what puts the Y and Z axials
  2.66% apart and triggers the B4 overlap gate.
- Tightening this later to a digitised polygon is a contained change — one
  predicate, its constants, and the two tests that pin a known-good and a
  known-bad ratio. Nothing else depends on the shape of the region.
- Bonello is unaffected: it is a genuinely crisp criterion (per-third-octave
  modal count must not decrease) and is implemented exactly, with the per-band
  census exposed so a caller can see *which* band fails.
