# 0005 — A CalcEngine interface isolates computation from transport

## Status

Accepted (B0).

## Context

Everything in scope today is closed-form and runs in microseconds in-process
(see [0001](0001-go-core-python-worker.md)). Everything explicitly deferred —
image-source, ray tracing, FDTD, auralization — is iterative, slow, and lives in
Python.

If the HTTP handlers call `stats` and `modal` directly, then the first heavy
computation to arrive forces a choice between two bad options: embed a Python
runtime in the Go process, or rewrite the handler layer to speak to a worker.
The cost of that rewrite is paid exactly when the system is least able to absorb
it.

## Decision

Introduce `internal/engine.CalcEngine`: a narrow interface that takes a fully
resolved request value and returns a fully resolved result value.

    type CalcEngine interface {
        Analyze(ctx context.Context, req AnalysisRequest) (AnalysisResponse, error)
        ModeField(ctx context.Context, req ModeFieldRequest) (ModeFieldResult, error)
        Compare(ctx context.Context, req CompareRequest) (CompareResult, error)
    }

Two properties make it a genuine seam rather than decoration:

1. **Every type crossing it is JSON-serializable** — plain data, no funcs, no
   channels, no interior pointers to shared state. What passes in memory today
   can pass over a pipe or a socket tomorrow with no change to either side.
2. **Every method takes a `context.Context`** as its first argument, even though
   the in-process implementation never blocks on it. Retrofitting cancellation
   onto a synchronous interface after the fact is a breaking change to every
   call site; carrying it from the start costs nothing.

`LocalEngine` is the in-process implementation and the only one wired up. The
JSON contract is documented in `py-worker/CONTRACT.md` so a worker can be built
against it independently — the seam is specified whether or not it is populated.

## Consequences

- The API layer depends on `engine.CalcEngine`, never on `stats` or `modal`
  directly, so handlers are testable against a stub and a future out-of-process
  engine is a constructor swap.
- Passing `context.Context` through code that ignores it looks like unused
  ceremony in review. It is the price of the option, and it is cheap.
- The interface must stay narrow. Every method added to it is a method a remote
  implementation has to honour, so growth here needs its own justification.
- The core never assumes local computation, which is the B6 "extra DoD"
  requirement satisfied structurally rather than by convention.
