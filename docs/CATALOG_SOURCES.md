# Material catalog — provenance

Every absorption coefficient in `internal/material/catalog_v2.json`, and where it
came from.

This file exists because a wrong α produces a plausible-looking wrong
reverberation time — the worst kind of bug this project can have. A coefficient
whose source cannot be named is a coefficient that cannot be defended, so the
rule is simple: **no number enters the catalog without a citation, and no band is
ever interpolated, estimated or invented.**

## Versions

| version | materials | contents |
|---|---|---|
| `v1` | 7 | PRD §7 verbatim. **Frozen.** Still embedded and reachable via `material.CatalogV1()` so results recorded against it stay reproducible. |
| `v2` | 47 | The v1 seven, coefficient for coefficient, plus 39 researched additions and one definition, `aperture_open`. **Default.** |

`TestV2CarriesEveryV1CoefficientUnchanged` asserts that v2 alters nothing from
v1. That is what allows the catalog to grow without any RT60 golden silently
measuring a different room — the goldens produce byte-identical values under
both versions. See [ADR 0014](adr/0014-catalog-v2-researched-materials.md).

## Sources

| key | publication |
|---|---|
| **S1** | Bies & Hansen, *Engineering Noise Control*, 4th ed., Table 7.2 |
| **S2** | Everest & Pohlmann, *Master Handbook of Acoustics*, 5th ed., Appendix |
| **S3** | Marshall Long, *Architectural Acoustics*, Table 7.1 |
| **S4** | UK DfES *Building Bulletin 93* generic acoustic dataset (citing Bobran 1973, Ingerslev 1949, Parkin & Humphries 1979, BB51 1976, Beranek 1962) |
| **M** | Manufacturer test report, measurement standard named per row |
| **K** | Kuttruff, *Room Acoustics*, 5th ed., §2.4 (and §5.7 for the coupled-room case) — cited for a **definition**, not a measurement |

## v1 — PRD §7 (frozen)

The seven originals. `curtain_medium` is the "medium velour, 475 g/m², draped to
half area" row that appears identically in S1, S2 and S3 — the same three-way
agreed family as the two curtains added in v2, so all three are mutually
consistent.

| id | source |
|---|---|
| `concrete_painted`, `glass_single`, `door_wood`, `carpet_thin`, `foam_50`, `mineralwool_panel_50`, `curtain_medium` | PRD §7 |

## v2 additions

### Structural and hard surfaces

| id | source | notes |
|---|---|---|
| `concrete_bare` | S4 | |
| `concrete_block_porous` | S4 | |
| `concrete_block_painted` | S2 + S3 agree | S1 gives 0.01 at 125 Hz against 0.10; **two-of-three majority taken** |
| `brick_bare` | S3 | |
| `brick_painted` | S3, Mount A | identical curve to `concrete_painted`; both are sealed hard surfaces, so this is expected rather than a duplication error |
| `plasterboard_studs` | S1+S2+S3+S4 **all agree** | |
| `wood_panelling` | S4 | |
| `plywood_panel` | S2 | |
| `marble_tile` | S1 + S4 agree | |
| `vinyl_on_concrete` | S1+S2+S3 **agree** | |
| `plaster_gypsum_ceiling` | S2 | |

### Floors

| id | source | notes |
|---|---|---|
| `carpet_heavy` | S1 + S2 agree | S3 gives 0.57 at 1 kHz against 0.37; majority taken |
| `carpet_thick_underlay` | S1+S2+S3 **agree** | |
| `wood_floor_joists` | S1+S2+S3+S4 **all agree** | |
| `parquet_concrete` | S3 + S4 agree | |
| `cork_tiles_25` | S4 | |

### Glazing

| id | source | notes |
|---|---|---|
| `glass_double` | S4 | single source |
| `glass_plate_6` | S1 + S2 agree | S3 gives 0.05 at 1 kHz against 0.03; majority taken |

### Open apertures — a definition, not a measurement

| id | source | notes |
|---|---|---|
| `aperture_open` | K | α = 1.00 in **every** band **by definition**. No laboratory measured this row and none could: an open window is not a specimen. Kuttruff §2.4 defines it as "an imaginary, laterally bounded surface behind which free space extends", whose wall impedance is `Z = ρ₀c/cos Θ`, giving `R = 0` and therefore `α = 1` at every angle of incidence. §5.7 confirms the same treatment for a coupling area seen from one room. This is the historical *open window unit* the sabin derives from, so the value is a consequence of the unit rather than an input to it. |

The three idealisations behind that 1.00 — an anechoic adjacent space, an
aperture large against the wavelength, and retained rigid-wall eigenfunctions —
are stated in full in [ADR 0020](adr/0020-open-apertures-are-perfect-absorbers.md).
None of them is corrected for here, because there is no sourced correction to
apply and the rule at the top of this file forbids inventing one.

### Porous and panel absorbers

| id | source | standard | clamped |
|---|---|---|---|
| `mineralwool_panel_25` | M — Rockwool RWA45 25 mm | BS EN ISO 354, Type A | 4k 1.09 → 1.00 |
| `mineralwool_panel_100` | M — Rockwool RW6 (140 kg/m³) 100 mm | BS EN ISO 354 | 2k 1.03, 4k 1.08 → 1.00 |
| `glasswool_board_50` | M — Owens Corning 703, 2″ | ASTM C423 Mounting A | 500 1.14, 1k 1.07, 2k 1.02 → 1.00 |
| `foam_25` | M — Auralex 1″ Studiofoam Wedge, RAL-A93-288 | ASTM C423-90a + E795 | — |
| `foam_100` | M — Auralex 4″ Studiofoam Wedge, RAL-A93-136 | ASTM C423-90a + E795 | 500 1.25, 1k 1.14, 2k 1.06, 4k 1.09 → 1.00 |
| `melamine_foam_20` | M — BASF Basotect G 20 mm | DIN EN ISO 354 | — |
| `polyester_panel_25` | M — Autex Quietspace 25 mm, T0712-18 | ISO 354 | — |
| `polyester_panel_50` | M — Autex Quietspace 50 mm, T1228-8 | ISO 354 | 500 1.10, 1k 1.10, 2k 1.05 → 1.00 |
| `perforated_panel_absorber` | S4 | | — |
| `woodwool_board_25` | M — Troldtekt 25 mm Fine on concrete | DS/ISO 354 | — |
| `woodwool_board_35` | M — Troldtekt 35 mm Fine on concrete | DS/ISO 354 | — |
| `bass_trap_membrane` | S3 | | — |
| `panel_absorber_airgap` | M — Basotect G 20 mm @ 200 mm gap | ISO 354, mounting E-200 | — |

### Ceilings

| id | source | notes |
|---|---|---|
| `ceiling_tile_mineral` | M — Armstrong Ultima | ASTM C423/E795, **E-400 mounting** — hence "400 mm plenum" in the name |
| `ceiling_tile_glasswool` | M — Ecophon Focus A 20 mm @ 200 mm o.d.s. | αp per EN ISO 354; EN ISO 11654 caps αp at 1.00, so no clamping was needed |
| `ceiling_gypsum_perforated` | S4 | |

### Soft furnishings and seating

| id | source | notes |
|---|---|---|
| `curtain_heavy` | S1+S2+S3 **agree** | 610 g/m², draped to half area |
| `curtain_light` | S1 + S3 agree | 338 g/m², hung flat |
| `seat_upholstered_empty` | S1 (Beranek) | per m² of seating area |
| `seat_upholstered_occupied` | S1 | per m² of seating area |
| `pew_wood_occupied` | S1 + S3 agree | per m² of seating area |

## Clamping

**5 materials, 13 values**, all in the manufacturer rows and all reverberation-
room artefacts. A measured α above 1.0 does not mean a surface absorbs more
energy than reaches it; it means sound diffracted around the edges of a finite
test specimen, so the sample intercepted more than its own area. BASF's datasheet
states the cause verbatim:

> in the reverberation room … it can be metrologically larger than 1 … due to the
> bending of the sound waves around the edges of the test specimen.

`Material.Validate` rejects anything above 1.0 outright, because Eyring's
`ln(1−ᾱ)` needs `ᾱ < 1`. Clamping is therefore mandatory for ingestion, and
every instance is listed above rather than applied quietly.

## Known limits

**No per-object absorption.** Published tables give audience absorption in **m²
(sabins) per person**, not as a dimensionless α — S1 lists 0.23…0.45 per person,
S2 lists 2.5…7.0. Those numbers are deliberately **excluded**: dropping a sabins
figure into an α catalog would multiply it by an area and produce a confidently
wrong RT60. Model an audience with `seat_upholstered_occupied` over the seating
**area**. Supporting per-object absorption properly needs a separate concept in
the model and is not in scope.

**A placeholder trap in S4.** Many rows in that dataset carry a literal `0.00` at
250 Hz and 1 kHz. Those are not measurements — the parent source (Building
Bulletin 51, 1976) only published 125/500/2000/4000 Hz. Every S4-sourced material
above was chosen *because* it has all six real bands.
`TestNoCatalogedMaterialIsSilentlyAllZero` guards the degenerate case, but
anyone extending the catalog from that table must check band by band.

**One unresolved conflict, affecting v1.** Auralex's 2019 Riverbank report for
the 2″ wedge (0.21/0.24/0.63/0.97/1.10/1.09) contradicts their own published
summary table (0.11/0.30/0.91/1.05/0.99/1.00, an older test). Only the 1″ and 4″
reports were used here, so nothing in v2 is affected — but it does mean the
existing `foam_50` sits between two mutually inconsistent published curves for
the same product class. It is frozen in v1 and unchanged in v2; resolving it
would mean minting v3 and recomputing any golden that used it. No current golden
does.

**Not sourced — pursue, do not guess.** Knauf Insulation (publishes thermal/fire
only, no octave-band α), Heraklith wood-wool (Cloudflare-blocked; Troldtekt used
instead as the same product class), Rockwool RWA45 at 50 mm (the test report
covers 25 and 100 mm only), Basotect at exactly 25 mm (BASF publishes 20/40/50/60
mm; the 20 mm entry is labelled 20 mm), Armstrong mineral-fibre with a stated
200 mm plenum (only the 400 mm mounting is documented), and the Cox & D'Antonio /
ODEON / CATT libraries (paywalled or unavailable).
