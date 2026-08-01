# 0007 — The band vector lives in its own package, `internal/octave`

## Status

Accepted (B0).

## Context

PRD §2.1 lists the package layout but does not say where the base types `Band`
and `OctaveValues` live. They are needed by `material` (absorption coefficients),
`stats` (absorption area and RT60), `compare`, `api` and `engine`.

Placing them in `material` — the first package that needs them — would make
`stats` import `material` merely to name the type of its own RT60 result, and
would make `octave.Values` read as `material.OctaveValues` in contexts that have
nothing to do with materials. Placing them in `geom` is worse: geometry has no
frequency dependence at all and would acquire an unrelated concept.

## Decision

Add `internal/octave`, one level below every domain package, holding only the
band grid and the six-element vector with its non-mutating arithmetic. It
imports nothing outside the standard library and nothing in this repo.

Go naming conventions win over the PRD's spelling: the type is `octave.Values`,
not `octave.OctaveValues`, which would stutter at every call site. The package
doc records the mapping to the PRD's name so the two documents can be read side
by side.

## Consequences

- One extra package beyond the PRD's §2.1 listing. The layout is otherwise as
  specified, and this addition is additive rather than a reorganisation.
- The import graph stays acyclic and shallow by construction: `octave` is a leaf,
  so no domain package needs to import another just to borrow a type.
- A reader following §2.1 will find a directory the PRD does not mention; this
  ADR is the answer to "why is this here".
