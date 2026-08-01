# STATE

Progress ledger for the batch plan in `PRD.md` §4. This file is the source of
truth for resuming an interrupted run: work continues from the first batch that
is not `DONE`.

## Batches

| id | title | state | commit | note |
|----|-------|-------|--------|------|
| B0 | Scaffold, harness, fixtures, repo hygiene | DONE | 6d91772 | harness + reporter tested; ADRs 0001–0007; CI green |
| B1 | Geometry and material catalog | DONE | b9811d5 | goldens PASS (max dev 0.008%); ADR 0008 aperture kind |
| B2 | Statistical core (Sabine + Eyring) | DONE | 080b993 | untreated goldens PASS; optimal golden FAIL by design — see ADR 0010 |
| B3 | Multi-scenario comparator | DONE | a6d8b45 | monotonic ordering PASS; rows equal standalone stats.Compute |
| B4 | Modal core | DONE | 42a3861 | all goldens PASS incl. Y/Z overlap gate; ADR 0011 Bolt envelope |
| B5 | Modal pressure field | DONE | 51893ab | goldens PASS; ADR 0012 no per-field rescaling |
| B6 | Validation worker (Python) | DONE | 78cb3d5 | external oracle agrees on all 92 modes, worst delta 0.0 Hz; RT deliberately not compared |
| B7 | HTTP API | DONE | d750501 | end-to-end golden PASS; all 4 PRD error cases; CalcEngine seam (ADR 0005) |
| B8 | Minimal frontend | TODO | — | deferrable |

The early vertical slice (`cmd/acli`, PRD §4) landed with B2: `make rt` prints
the reference room's RT60 per band by both methods.

States: `TODO` · `DOING` · `BLOCKED` · `DONE`.

## Deviations from the PRD

### B2 optimal-configuration golden — PRD expected value is unreachable

PRD §B2 states `RT_mid ≈ 0.40 s ±8%` for the optimal configuration. The
treatment the PRD itself specifies yields **0.4477 s**, which is **+11.93%**
away and outside the band. Reaching 0.40 s would need 5.19 m² of mineral wool
rather than the specified 4.33 m².

Every other golden in the PRD reproduces exactly, so this is a defect in the
document's expected value rather than in the implementation. The tolerance was
**not** widened and the check was **not** deleted: the test suite locks the
physically correct value plus the size of the deviation, and
`VALIDATION_REPORT.md` reports the PRD's own check as **FAIL** with obtained
versus expected.

Full arithmetic and resolution options: [ADR 0010](docs/adr/0010-b2-optimal-golden-deviation.md).

## Notes

- Execution order: B0 → B1 → B2 → *vertical slice (`cmd/acli`)* → B3 → B4 → B5 →
  B7 → B6 → B8, per PRD §4.
- New architectural decisions are logged as ADRs in `docs/adr/` at the moment
  they are taken, and referenced from the relevant row above.
