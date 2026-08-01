# 0001 — Go for the closed-form core, Python reserved for heavy simulation

## Status

Accepted (B0).

## Context

The system computes two very different classes of result:

1. **Closed-form acoustics** — Sabine and Eyring reverberation time, eigenmode
   enumeration, Schröder frequency, standing-wave pressure fields. These are
   algebraic expressions over a handful of inputs. They run in microseconds and
   have exact, checkable answers.
2. **Numerical simulation** — image-source method, ray tracing, FDTD. These are
   iterative, heavy, dependency-rich, and out of scope for this delivery (§1 of
   the PRD).

The scientific-computing ecosystem for (2) lives in Python (`pyroomacoustics`,
`numpy`, `scipy`). The deployment, typing and testing story for (1) is markedly
better in Go: a single static binary, no interpreter or wheel-build at the
target, compile-time enforcement of the fixed six-band vector, and a test
harness that runs in under a second.

## Decision

The core is **Go**. Every number the product is validated on — RT60 per band by
both methods, the mode census, Schröder, the pressure field — is computed in Go
with no network and no runtime dependency beyond the standard library.

**Python is reserved for the validation worker only** (B6), where it acts as an
external oracle rather than as a production dependency. The Go core must remain
fully functional and fully tested with the Python worker absent.

## Consequences

- The core has zero third-party Go dependencies. `go build ./...` is the whole
  toolchain story, and the material catalog is embedded rather than fetched.
- Reimplementing the closed-form physics in Go means it is our arithmetic that
  must be validated, not a library's. That is why B2 and B4 carry golden checks
  derived independently (see [0006](0006-validation-strategy.md)).
- Heavy simulation cannot be added by simply importing a library; it has to
  cross the process boundary described in [0005](0005-calcengine-seam.md). This
  is the intended friction — it keeps out-of-scope work out of the core.
- Contributors need both toolchains only to run the optional validation worker.
  `make test` and `make validate` work with Go alone.
