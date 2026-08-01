# 0006 — Each regime is validated against an oracle appropriate to it

## Status

Accepted (B0). **Extended by
[0013](0013-pyroomacoustics-validates-the-statistical-core.md)**, which found a
same-model third-party oracle for the statistical core
(`pyroomacoustics.Room.rt60_theory` implements Sabine and Eyring). The
prohibition below on comparing statistical RT60 against *image-source* RT60 is
unchanged and still binding.

## Context

`pyroomacoustics` reports an RT60, and this project reports an RT60. The
temptation to diff those two numbers and call the result "validation" is strong
and the reasoning is wrong.

`pyroomacoustics` derives RT60 from a simulated impulse response computed by the
image-source method or ray tracing: it traces energy along specific geometric
paths and measures the resulting decay. Sabine and Eyring derive RT60 from a
statistical assumption of a perfectly diffuse field, from total absorption and
volume alone, with no geometry beyond those aggregates.

These are different models of a different physical idealisation. They disagree
by design — most visibly in rooms with unevenly distributed absorption, which is
precisely the treated configuration this project is built to evaluate.
Agreement between them would be a coincidence; disagreement proves nothing about
either. A tolerance placed across that gap measures nothing and, worse, would be
"fixed" by widening it.

Modal frequencies are a different matter entirely. The eigenfrequencies of a
rigid-walled rectangular room are

    f = (c/2)·√[(nx/Lx)² + (ny/Ly)² + (nz/Lz)²]

with a single closed-form answer that any correct implementation must reproduce
to floating-point precision. There is a real 1:1 comparison available here.

## Decision

Validate each regime against an oracle that shares its model:

| Quantity | Oracle | Comparison |
|---|---|---|
| Statistical RT60 (Sabine, Eyring) | PRD §B2 goldens, recomputable from the §7 catalog | **Exact**, ±5% / ±8% as stated |
| Eyring ≤ Sabine, per band | Mathematical proof (−ln(1−ᾱ) ≥ ᾱ) | **Invariant**, must always hold |
| Modal frequencies | Closed form; `pyroomacoustics` in B6; amroc offline | **Exact**, ±0.1 Hz |
| Mode census and classification | PRD §B4 goldens | **Exact** counts |
| Schröder frequency | PRD §B4 goldens | ±2% |
| Image-source RT60 (B6, optional) | `pyroomacoustics` | **Order of magnitude only**, never equality |

The last row is the load-bearing one: where an image-source RT60 is reported, it
is labelled an order-of-magnitude reference and its expected divergence is
stated alongside it. It never gates a batch and never appears as a pass/fail
check.

The amroc cross-check (https://amcoustics.com/tools/amroc) is offline: amroc has
no API, so the B4 goldens were derived to match its model and are asserted
against the tabulated values. Re-checking against the live tool is an optional
human task, not an automated dependency.

## Consequences

- No golden check in this repo compares numbers produced by different physical
  models, so no tolerance in this repo is a fudge factor.
- The statistical core has no external oracle at all. Its goldens are therefore
  arithmetic that anyone can reproduce by hand from the §7 table — which is why
  the catalog is pinned in [0004](0004-octave-band-vector-and-pinned-catalog.md).
  *(Superseded by [0013](0013-pyroomacoustics-validates-the-statistical-core.md):
  `rt60_theory` turned out to implement the same statistical model, so a 1:1
  external check does exist. The hand-reproducible goldens remain the primary
  oracle; the third-party check is an addition, not a replacement.)*
- B6 becomes genuinely deferrable: it validates modal frequencies, which are
  already independently checked in closed form, so its absence weakens nothing
  that was not already covered.
- `VALIDATION_REPORT.md` must keep the "exact comparison" and "order reference"
  sections visually distinct, so a reader never mistakes the second for the
  first.
