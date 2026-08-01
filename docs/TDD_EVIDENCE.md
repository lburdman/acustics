# TDD evidence

PRD §0.2 requires that every unit with logic be written test-first and that the
RED/GREEN transition be evidenced rather than asserted. This file records the
failing run that preceded each implementation.

The pattern in every entry is the same: the tests exist and fail (RED), the
implementation lands, the same tests pass (GREEN). Nothing below was written
after the code it tests.

---

## B0 — harness

### RED — `octave` and `golden` tests exist, implementations do not

```
$ go test ./...
github.com/mburdman/acustics/internal/golden: no non-test Go files in .../internal/golden
github.com/mburdman/acustics/internal/octave: no non-test Go files in .../internal/octave
FAIL	github.com/mburdman/acustics/internal/golden [build failed]
FAIL	github.com/mburdman/acustics/internal/octave [build failed]
FAIL
```

### RED — report renderer

```
$ go test ./internal/golden/
internal/golden/report_test.go:11:15: undefined: golden.Report
internal/golden/report_test.go:26:15: undefined: golden.Report
internal/golden/report_test.go:42:15: undefined: golden.Report
...
FAIL	github.com/mburdman/acustics/internal/golden [build failed]
```

### GREEN

```
$ go vet ./... && go test ./...
ok  	github.com/mburdman/acustics/internal/golden	0.693s
ok  	github.com/mburdman/acustics/internal/octave	0.483s
```

---

## B1 — geometry and material catalog

### RED — geom and material tests exist, implementations do not

```
$ go test ./internal/geom/ ./internal/material/
github.com/mburdman/acustics/internal/geom: no non-test Go files in .../internal/geom
github.com/mburdman/acustics/internal/material: no non-test Go files in .../internal/material
FAIL	github.com/mburdman/acustics/internal/geom [build failed]
FAIL	github.com/mburdman/acustics/internal/material [build failed]
FAIL
```

### GREEN

```
$ go vet ./... && go test ./...
ok  	github.com/mburdman/acustics/internal/geom	0.686s
ok  	github.com/mburdman/acustics/internal/material	0.656s
```

Golden check (B1, ±0.5%): V 21.303, S_total 46.182, floor 8.10, net walls
26.558 — all PASS, largest deviation 0.008%.
