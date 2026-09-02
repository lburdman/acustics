# 0016 — Modal enumeration is bounded, and refuses rather than truncates

## Status

Accepted. Introduces one wire code the PRD's §B7 error table does not list,
`ANALYSIS_TOO_LARGE`; see *Consequences*.

## Context

`Enumerate` and `FindOverlaps` had no upper bound on their input. The mode count
grows as `f³` and the overlap pair count as roughly the square of the mode
count, so a single request could ask for an unbounded amount of work. Neither
loop consulted its `context.Context`.

Measured on the reference room, not estimated:

| `f_max` | modes | overlap pairs |
|---|---|---|
| 300 Hz (the PRD default) | 92 | 490 |
| 722 Hz | 998 | 62 842 |
| 2 000 Hz | 18 947 | 23 805 471 |

An `Overlap` is two `Mode` values and a `float64`, about 120 bytes, so the
2 kHz row is roughly 2.9 GB live before the response is even serialised. That
is one unauthenticated `POST /api/analyze` away. `cmd/server`'s `WriteTimeout`
does not help: it closes the connection but the handler keeps allocating.

Separately, `f_max` reached an unchecked `float64`→`int` conversion. The Go
spec leaves an out-of-range conversion implementation-dependent, and on this
architecture `int(math.Floor(2·3.0·1e300/343))` is the most negative `int`. Every
loop bound then went negative, every loop ran zero times, and the API answered
**HTTP 200 with an empty modal analysis** — the worst possible outcome, because
an empty answer is indistinguishable from a correct one.

## Decision

**Three bounds, not one.** Each catches what the others cannot.

1. `api.MaxFMaxHz = 20000`, rejected at the HTTP edge. 20 kHz is the top of
   human hearing, so nothing above it is a meaningful acoustic request. This is
   the cheap rejection, and it also makes the conversion overflow unreachable
   through the API.
2. `modal.MaxModes = 10000`, checked during enumeration. A frequency ceiling
   alone is **not** sufficient: the mode count grows with the room's volume as
   well as with frequency, so a large hall at a modest `f_max` enumerates as
   many modes as a small room at an absurd one. The bound has to be stated in
   modes. The reference room at the default 300 Hz has 92, so this is over a
   hundred times the reference case.
3. `modal.MaxOverlaps = 200000`, checked while pairing. Capping the modes does
   not cap the pairs, which reach a memory-exhausting size at a mode count that
   is itself unremarkable.

**The conversion is guarded inside `modal`, not left to the API.** `modal` is a
library and `internal/api` is only one of its callers; a bound that lives in the
caller is not a bound.

**Refuse, never truncate.** All three return a typed error. A silently shortened
mode list would produce a census, a third-octave distribution and a Bonello
verdict computed over an arbitrary subset, with nothing in the result to say it
was cut short. This is the same argument `internal/api/server.go` already makes
for rejecting unknown JSON fields rather than ignoring them.

### Why `MaxOverlaps` is 200 000

The first value tried was 50 000, and it was wrong. The limits exist to refuse
requests nobody can read, **not** to shrink the modal regime.

ADR [0002](0002-two-regime-architecture.md) places that regime below the
Schröder frequency, and PRD §B4 quotes 722 Hz for the untreated reference room.
That is the highest frequency at which asking for this room's modes is still a
fair question — and the census there is 62 842 pairs, over a 50 000 cap. The
tighter value would have refused a question the project's own two-regime model
says is legitimate, for the project's own reference room.

200 000 leaves roughly three times the headroom above the top of the modal
regime and bounds the list near 24 MB.
`TestTheReferenceRoomStillAnalysesAtItsSchroederFrequency` pins this, so a future
tightening fails the build instead of quietly eating the physics.

## Consequences

- Three new exported constants become part of the package contract. Changing
  them is a visible decision rather than an edit to a magic number.
- One new wire code, `ANALYSIS_TOO_LARGE`, returned as **422**: the room and the
  ceiling are each individually legal, but together they ask for more than can
  be answered. It follows the existing "well-formed but does not fit the domain"
  family. **PRD §B7's error table does not list it**, because that table
  enumerates the four cases B7 was specified against; this is a fifth condition
  the specification did not anticipate. The table is not wrong, it is
  incomplete, and this ADR is the record of why.
- `FindOverlaps` gained an `error` return, which propagates through `Analyze`.
- A request between roughly 880 Hz and the 20 kHz ceiling is now refused for the
  reference room. That is outside the modal regime by design; the two-regime
  model directs such questions to the statistical core.
- The bounds are on result size, not on elapsed time. A request that stays under
  every limit is still bounded only by how fast the machine is. If that ever
  matters, the `context.Context` already threaded through the seam (ADR
  [0005](0005-calcengine-seam.md)) is where a deadline belongs.
