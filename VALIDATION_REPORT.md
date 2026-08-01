# VALIDATION REPORT — Room Acoustics Simulator

Generated 2026-08-01 14:59:34 UTC by `make validate` (`go run ./cmd/validate`).

Every row below is a golden check named in the PRD, evaluated against the live
code with the tolerance the PRD states. **Tolerances are reproduced verbatim.
None has been widened, and no check has been removed, to obtain a pass.**

## Read this first

One check fails, and it is a **defect in the PRD's expected value, not in the
code**:

> **B2, "optimal configuration": the PRD states RT_mid ~ 0.40 s +/-8%. The
> correct answer for the treatment the PRD itself specifies is 0.4477 s, which
> is +11.93% away and outside the band.**
>
> That configuration is thin carpet on the floor, a medium curtain over the
> window, and 4.33 m2 of 50 mm mineral wool (1.83 on a wall, 2.5 on the
> ceiling). Reaching 0.40 s with the section 7 catalog would require **5.19 m2**
> of panel instead of 4.33.
>
> Three things point at the document rather than at this implementation: every
> other golden in the PRD reproduces exactly -- including the untreated case of
> the very same room, through the very same formula; the shortfall is a clean
> area discrepancy; and the deviation has the sign that too little absorption
> would produce.
>
> The tolerance was not widened and the check was not deleted. The test suite
> instead locks the physically correct value **and** the size of this deviation,
> so it cannot be silently re-baselined. Full arithmetic and the two resolution
> options: **docs/adr/0010-b2-optimal-golden-deviation.md**.

Everything else passes, including both critical batches: the complete B4 mode
census (92 modes = 13 axial / 42 tangential / 37 oblique), the PRD's gating
Y/Z overlap check, and the B7 end-to-end regression through the HTTP API.

## What the two tables mean

**Golden checks** are gating: expected versus obtained, with a tolerance, on
quantities produced by the *same* physical model.

**Order-of-magnitude references** are not pass/fail. They compare quantities
produced by *different* models -- a statistical RT60 against an image-source
RT60 -- where a tolerance would measure nothing. They are reported for
orientation and never gate a batch (ADR 0006).

**1 GOLDEN CHECK(S) FAILING** — 78 gating checks, 77 passing, 1 failing, plus 3 informational reference(s).

## Golden checks

| Batch | Check | Expected | Obtained | Tolerance | Deviation | Verdict |
|---|---|---|---|---|---|---|
| B1 | Volume V | 21.303 m³ | 21.303 m³ | ±0.5% | +0.000% | PASS |
| B1 | Total surface S_total | 46.18 m² | 46.182 m² | ±0.5% | +0.004% | PASS |
| B1 | Floor area | 8.1 m² | 8.1 m² | ±0.5% | +0.000% | PASS |
| B1 | Ceiling area | 8.1 m² | 8.1 m² | ±0.5% | +0.000% | PASS |
| B1 | Net wall area (apertures subtracted) | 26.56 m² | 26.558 m² | ±0.5% | -0.008% | PASS |
| B1 | Area conservation: S_total equals the bare enclosure <br><sub>an aperture relocates area out of its wall, it never adds any</sub> | 46.182 m² | 46.182 m² | ±0.001% | +0.000% | PASS |
| B1 | Materials in the pinned catalog | 46 | 46 | exact | — | PASS |
| B1 | Materials in the frozen v1 reference | 7 | 7 | exact | — | PASS |
| B1 | Catalog version is the pinned default | true | true | exact | — | PASS |
| B1 | v2 carries every v1 coefficient unchanged | true | true | exact | — | PASS |
| B2 | RT_mid untreated (Eyring) | 2.78 s | 2.78352 s | ±5% | +0.127% | PASS |
| B2 | RT60[125] untreated (Eyring) | 2.47 s | 2.47428 s | ±5% | +0.173% | PASS |
| B2 | RT_mid optimal (Eyring) <br><sub>PRD spec defect — the stated treatment (4.33 m² of panel) cannot reach 0.40 s; 5.19 m² would be required. See ADR 0010.</sub> | 0.4 s | 0.44771 s | ±8% | +11.928% | **FAIL** |
| B2 | Eyring ≤ Sabine in every band, every scenario | true | true | exact | — | PASS |
| B2 | Results carry the pinned catalog version | true | true | exact | — | PASS |
| B3 | Scenarios tabulated | 3 | 3 | exact | — | PASS |
| B3 | RT_mid decreases monotonically with treatment | true | true | exact | — | PASS |
| B3 | RT_mid (no treatment, Eyring) | 2.78352 s | 2.78352 s | ±0.1% | +0.000% | PASS |
| B3 | RT_mid (carpet + 6 panels, Eyring) | 0.535673 s | 0.535673 s | ±0.1% | -0.000% | PASS |
| B3 | RT_mid (optimal, Eyring) | 0.44771 s | 0.44771 s | ±0.1% | +0.000% | PASS |
| B4 | Total modes ≤ 300 Hz | 92 | 92 | exact | — | PASS |
| B4 | Axial modes | 13 | 13 | exact | — | PASS |
| B4 | Tangential modes | 42 | 42 | exact | — | PASS |
| B4 | Oblique modes | 37 | 37 | exact | — | PASS |
| B4 | Mode (1,0,0) AXIAL | 57.1667 Hz | 57.1667 Hz | ±0.1 abs | -0.000% | PASS |
| B4 | Mode (0,1,0) AXIAL | 63.5185 Hz | 63.5185 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (0,0,1) AXIAL | 65.2091 Hz | 65.2091 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (1,1,0) TANGENTIAL | 85.4554 Hz | 85.4554 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (1,0,1) TANGENTIAL | 86.7194 Hz | 86.7194 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (0,1,1) TANGENTIAL | 91.032 Hz | 91.032 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (1,1,1) OBLIQUE | 107.493 Hz | 107.494 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (2,0,0) AXIAL | 114.333 Hz | 114.333 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (0,2,0) AXIAL | 127.037 Hz | 127.037 Hz | ±0.1 abs | +0.000% | PASS |
| B4 | Mode (0,0,2) AXIAL | 130.418 Hz | 130.418 Hz | ±0.1 abs | -0.000% | PASS |
| B4 | Y/Z axial pair flagged as an overlap (PRD B4 gating check) | true | true | exact | — | PASS |
| B4 | Y/Z axial separation <br><sub>63.52 Hz and 65.21 Hz — the near-equal Ly and Lz of the reference room</sub> | 2.6616 % | 2.6616 % | ±1% | -0.000% | PASS |
| B4 | Schröder frequency at RT_mid = 0.40 s | 274 Hz | 274.056 Hz | ±2% | +0.021% | PASS |
| B4 | Schröder frequency at RT_mid = 2.78 s | 722 Hz | 722.49 Hz | ±2% | +0.068% | PASS |
| B4 | Room ratio r₃ (normalised to the smallest dimension) <br><sub>the room is 1 : 1.027 : 1.141, i.e. nearly cubic</sub> | 1.14068 | 1.14068 | ±0.1% | +0.000% | PASS |
| B4 | Bolt check rejects the near-cubic reference room | false | false | exact | — | PASS |
| B4 | Bonello check rejects the reference room's modal distribution | false | false | exact | — | PASS |
| B5 | Nodes along x for mode (1,0,0) | 1 | 1 | exact | — | PASS |
| B5 | Node position for mode (1,0,0) <br><sub>tolerance is one grid step: the sign change is located between samples</sub> | 1.5 m | 1.54688 m | ±0.046875 abs | +3.125% | PASS |
| B5 | Mode (1,0,0) is constant in y | true | true | exact | — | PASS |
| B5 | Wall pressure amplitude for mode (1,0,0) <br><sub>rigid walls are antinodes, not nodes — the signature of the Neumann condition</sub> | 1 | 1 | ±1e-12 abs | +0.000% | PASS |
| B5 | Mode (0,0,1) is a uniform maximum at z = 0 | true | true | exact | — | PASS |
| B5 | Mode (0,0,1) amplitude at z = Lz/2 <br><sub>the default cut plane is a node of this mode — correct, and flagged as onNodalPlane</sub> | 0 | 6.12323e-17 | ±1e-12 abs | +6.12e-17 abs | PASS |
| B5 | Nodal plane is flagged rather than rescaled away | true | true | exact | — | PASS |
| B5 | Mode (0,0,1) amplitude at z = Lz/3 <br><sub>exactly cos(π/3); any per-field rescaling would report 1.0 (ADR 0012)</sub> | 0.5 | 0.5 | ±1e-12 abs | +0.000% | PASS |
| B7 | POST /api/analyze status | 200 | 200 | exact | — | PASS |
| B7 | RT_mid (Eyring) end to end <br><sub>must equal the B2 golden after JSON serialisation</sub> | 2.78352 s | 2.78352 s | ±0.01% | +0.000% | PASS |
| B7 | RT60[125] (Eyring) end to end | 2.47428 s | 2.47428 s | ±0.01% | -0.000% | PASS |
| B7 | Total modes end to end | 92 | 92 | exact | — | PASS |
| B7 | Modes serialised | 92 | 92 | exact | — | PASS |
| B7 | Volume end to end | 21.303 m³ | 21.303 m³ | ±0.01% | +0.000% | PASS |
| B7 | Response carries the catalog version | true | true | exact | — | PASS |
| B7 | Y/Z overlap survives serialisation | true | true | exact | — | PASS |
| B7 | Error case: dimension ≤ 0 → 400 | 400 | 400 | exact | — | PASS |
| B7 | Error code for dimension ≤ 0 → 400 is INVALID_DIMENSION | true | true | exact | — | PASS |
| B7 | Error case: aperture exceeds its wall → 400 | 400 | 400 | exact | — | PASS |
| B7 | Error code for aperture exceeds its wall → 400 is APERTURE_EXCEEDS_WALL | true | true | exact | — | PASS |
| B7 | Error case: unknown materialId → 422 | 422 | 422 | exact | — | PASS |
| B7 | Error code for unknown materialId → 422 is UNKNOWN_MATERIAL | true | true | exact | — | PASS |
| B7 | Error case: fMaxHz ≤ 0 → 400 | 400 | 400 | exact | — | PASS |
| B7 | Error code for fMaxHz ≤ 0 → 400 is INVALID_FMAX | true | true | exact | — | PASS |
| B7 | GET /api/materials status | 200 | 200 | exact | — | PASS |
| B7 | GET /api/mode-field status | 200 | 200 | exact | — | PASS |
| B7 | POST /api/compare status | 200 | 200 | exact | — | PASS |
| B6 | Total modes agree with the external oracle | 92 | 92 | exact | — | PASS |
| B6 | Axial modes agree with the external oracle | 13 | 13 | exact | — | PASS |
| B6 | Tangential modes agree with the external oracle | 42 | 42 | exact | — | PASS |
| B6 | Oblique modes agree with the external oracle | 37 | 37 | exact | — | PASS |
| B6 | Mode indices agree, mode for mode | true | true | exact | — | PASS |
| B6 | Mode classification agrees, mode for mode | true | true | exact | — | PASS |
| B6 | Worst modal frequency disagreement <br><sub>largest disagreement across all 92 modes</sub> | 0 Hz | 0 Hz | ±1e-06 abs | +0.000% | PASS |
| B6 | Sabine/Eyring agree with pyroomacoustics, all 12 band-method pairs <br><sub>residual after removing the predicted +0.0707% Sabine-constant bias (pyroomacoustics uses 24·ln(10)/c = 0.161114, the PRD fixes 0.161). What is left is float noise: pyroomacoustics holds the room volume as float32 and derives wall areas from polygon vertices, which floors the agreement at ~1e-6 relative. A real disagreement would not be uniform across every band of both formulas.</sub> | 0 % residual | 0.0001059 % residual | ±0.002 abs | +0.000106 abs | PASS |
| B6 | Worker's predicted Sabine-constant bias <br><sub>the worker derives the offset independently and the two agree</sub> | 0.0707 % | 0.0706992 % | ±0.002 abs | -0.001% | PASS |
| B6 | Statistical cross-check is labelled exact, not order-of-magnitude | true | true | exact | — | PASS |

## Order-of-magnitude references (not pass/fail)

These compare quantities produced by *different physical models*. Per ADR 0006 they are reported for orientation and never gate a batch.

| Batch | Comparison | Reference | Obtained | Note |
|---|---|---|---|---|
| B6 | Oracle for the modal census | independent | independent | pyroomacoustics exposes image_source_model, measure_rt60 and rt60_theory — nothing modal. The eigenmode cross-check is therefore against the worker's own numpy implementation, written from the eigenvalue equation: a second implementation in a second language, but not a third-party tool. |
| B6 | Oracle for the statistical cross-check | pyroomacoustics | pyroomacoustics | pyroomacoustics' rt60_theory implements Sabine and Eyring — the same statistical model as internal/stats — so this is a genuine 1:1 third-party check, not an order-of-magnitude reference. |
| B6 | Statistical RT60 vs image-source RT60 | not compared | not compared | deliberately omitted: pyroomacoustics derives RT60 from a simulated impulse response and Sabine/Eyring from a diffuse-field assumption. They disagree by design, most visibly with unevenly distributed absorption — exactly the treated case. A tolerance across that gap would measure nothing (ADR 0006). The exact cross-check above uses pyroomacoustics' rt60_theory instead, which evaluates the same statistical model. |
