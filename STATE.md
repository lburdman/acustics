# STATE

Progress ledger for the batch plan in `PRD.md` §4. This file is the source of
truth for resuming an interrupted run: work continues from the first batch that
is not `DONE`.

## Batches

| id | title | state | commit | note |
|----|-------|-------|--------|------|
| B0 | Scaffold, harness, fixtures, repo hygiene | DONE | 6d91772 | harness + reporter tested; ADRs 0001–0007; CI green |
| B1 | Geometry and material catalog | DONE | b9811d5 | goldens PASS (max dev 0.008%); ADR 0008 aperture kind |
| B2 | Statistical core (Sabine + Eyring) | TODO | — | critical |
| B3 | Multi-scenario comparator | TODO | — | |
| B4 | Modal core | TODO | — | critical |
| B5 | Modal pressure field | TODO | — | |
| B6 | Validation worker (Python) | TODO | — | deferrable |
| B7 | HTTP API | TODO | — | |
| B8 | Minimal frontend | TODO | — | deferrable |

States: `TODO` · `DOING` · `BLOCKED` · `DONE`.

## Deviations from the PRD

None recorded yet.

## Notes

- Execution order: B0 → B1 → B2 → *vertical slice (`cmd/acli`)* → B3 → B4 → B5 →
  B7 → B6 → B8, per PRD §4.
- New architectural decisions are logged as ADRs in `docs/adr/` at the moment
  they are taken, and referenced from the relevant row above.
