# 0019 — Material taxonomy is metadata, and a phonoabsorbent is an assignment

## Status

Accepted. Extends the catalog defined in
[0004](0004-octave-band-vector-and-pinned-catalog.md) and
[0014](0014-catalog-v2-researched-materials.md); relies on the assignment
resolution of [0009](0009-partial-area-assignment-resolution.md).

## Context

The catalog now holds 46 materials (ADR 0014) and a client has nothing to sort
them by. Every surface picker is one flat list in which bare brickwork, a
suspended ceiling tile and an occupied pew are equally plausible suggestions.
Two questions a user actually asks are unanswerable from the data we ship:

- *What can I add to treat this room?* — needs to separate purpose-made
  absorbers from the construction that is already there.
- *What can go on this surface?* — needs to know that carpet is a floor and a
  suspended ceiling tile needs a plenum above it.

Both are questions about the object, not about its physics. `Material` carried
only `{ID, Name, Alpha}`, so both had to be answered by string-matching ids in
the client — which is how `ceiling_tile_glasswool` ends up offered as a floor.

A second question arrived with the first: a purpose-made absorber is a *panel
mounted on* a wall, not a wall. Does it need a surface of its own?

## Decision

### Taxonomy is metadata, not a new catalog version

`Material` gains two fields, `category` and `appliesTo`. Neither catalog version
moves: `catalog_v1.json` stays `v1` and `catalog_v2.json` stays `v2`.

The immutability rule this repository runs on is stated at the top of
`internal/material/material.go`: *a published alpha value is not editable in
place*, because every RT60 golden is the arithmetic consequence of those values,
so changing one is a versioned act rather than a tweak. **This change does not
trigger that rule.** Not one α moved — the diff on both seed files is purely
additive, and `git diff` on `catalog_v2.json` contains no removed line other
than a `]` that gained a comma. No golden shifted, and none was regenerated.

Minting v3 for a UI hint would be actively harmful. The version is stamped into
every stored result so that an archived number stays reproducible (ADR 0004);
bumping it for metadata would make every existing result *look* stale while
being arithmetically identical, and would train readers to ignore the one signal
that is supposed to mean "these numbers changed".

`TestV2CarriesEveryV1CoefficientUnchanged` was extended to compare category and
`appliesTo` alongside α and name, so v2 cannot quietly reclassify one of the
PRD §7 seven either.

### `category` — what kind of object this is

Five values, closed and case-sensitive:

| value | meaning |
|---|---|
| `structural` | base construction and its finishes: concrete, masonry, plasterboard, plaster, tile, timber floors, wall linings |
| `door` | a door leaf |
| `window` | glazing |
| `phonoabsorbent` | a purpose-made acoustic absorber: mineral wool, glass wool, foam, polyester, perforated, membrane, wood-wool, acoustic ceiling tile |
| `furnishing` | absorptive but not purpose-made: carpet, curtains, seating, cork |

The axis is **purpose, not performance**. A heavy velour curtain and a 50 mm
mineral-wool panel absorb comparably at 1 kHz; only one of them was manufactured
to. Splitting on performance would put the curtain in the treatment list and
make "what absorbers can I add?" unanswerable without scrolling past the
furniture.

### `appliesTo` — which surface classes it may be assigned to

Four values: `wall`, `floor`, `ceiling`, `all`.

It is a **permission, not a recommendation**, and it has deliberately no
multi-valued form. `all` reads as *not restricted to one surface class*, not as
*behaves identically on every surface*. Marble tile is at home on a floor and on
a wall; pinning it to the floor would block the wall tiling it is equally used
for, and an enum able to distinguish "wall or ceiling" from "wall or floor"
earns its complexity only once something needs to tell those two apart. Until
then, three genuinely surface-bound families carry a narrow value — floors
(carpet, hard flooring, seating), ceilings (suspended tiles), and walls
(openings and masonry) — and everything else is `all`.

Doors and windows are `wall`: an opening is cut *out of* a wall, and geom
relocates its area from the wall into the DOOR or WINDOW surface.

### Omission is refused, not defaulted

`Material.Validate` rejects an unknown *or empty* category or `appliesTo`, so a
seed or an override that omits either fails at decode time. This mirrors the
existing rule that an override must declare its own version (ADR 0004): a
silently supplied value is a wrong label nobody was told about. An unclassified
material would not fail anywhere at runtime — it would drop out of every
filtered list, or turn up under a heading it does not belong to, and neither
absence announces itself.

Because the seeds are parsed by `mustParseSeed`, which panics on failure, this
also means the taxonomy cannot rot: a material added to either catalog without a
category will not reach a test, it will fail to start.

### A phonoabsorbent is an Assignment on a host surface, never a new SurfaceID

This is the load-bearing consequence of the `appliesTo` design, and it is a
physics constraint rather than a modelling preference.

`internal/geom` is governed by **area conservation** (`geom.go:4-9`): an
aperture does not add surface to the room, it *relocates* area out of the wall
that contains it into its own surface, which then carries a different α. Total
enclosing area is unaffected by how many doors and windows a room has, and
`ApertureOverlapError` exists precisely to stop two openings subtracting the
same region twice (`errors.go:71-79`) — the failure that documentation calls out
as invisible, because total area still balances while the *split* between wall
and opening is wrong.

A 50 mm mineral-wool panel on a wall behaves the same way: it **covers**
existing wall area. It does not enlarge the enclosure. If a panel were modelled
as a new `SurfaceID`, its area would be *added* to `S_total`, and `stats.go:164-166`
would then compute

```
abar = A / S_total          # Eyring's mean absorption
Eyring = k·V / (−S_total·ln(1−abar))
```

against an `S_total` larger than the room actually has, while Sabine's
`RT60 = k·V/A` would also count the covered wall and the panel over it as two
separate absorbing areas. Both figures would be confidently wrong, and — as with
overlapping apertures — the arithmetic would still look balanced.

So a panel is expressed with the machinery ADR 0009 already defines: a partial
`Assignment` of `mineralwool_panel_50` over `n` m² of `WALL_A`, with the
remainder falling back to the base material. The resolver tiles the surface, the
tiling is asserted (`Σ patch areas == S_total`), and the panel absorbs exactly
the wall area it covers. `appliesTo` therefore names the surfaces a material may
be *assigned to*; it never implies a surface of its own.

## Arguable classifications

Every call below could have gone the other way. Each is listed with the reason
it went the way it did.

**Category**

- **`cork_tiles_25` → `furnishing`.** Cork is porous and reaches α ≈ 0.6 at
  1 kHz, so `phonoabsorbent` is defensible. It is sold as a floor and wall
  finish that happens to absorb, not as an acoustic product, and the category
  line is drawn at purpose. Same reasoning as the curtains.
- **`curtain_heavy`, `curtain_medium`, `curtain_light` → `furnishing`.** Heavy
  velour is routinely sold *as* acoustic treatment, and `curtain_heavy` reaches
  0.72 at 1 kHz. It is still a furnishing: it is hung for a room's use, and a
  user asking for absorbers wants panels, not drapes.
- **`ceiling_tile_mineral`, `ceiling_tile_glasswool`,
  `ceiling_gypsum_perforated` → `phonoabsorbent`.** These *are* the ceiling
  construction, which argues for `structural`. But a mineral-fibre tile over a
  400 mm plenum is a manufactured acoustic assembly whose whole reason for
  existing is absorption; a user shopping for treatment must find them.
- **`perforated_panel_absorber` → `phonoabsorbent`.** It is 12 mm plywood, which
  reads structural, but it is perforated at 11% over 60 mm of fibreglass: a
  resonant absorber assembly, not a lining.
- **`bass_trap_membrane` → `phonoabsorbent`.** Same shape of call — 6 mm plywood
  over a cavity — resolved the same way. Its α curve is the inverse of a porous
  absorber's, which is exactly why it is a purpose-made product.
- **`woodwool_board_25`, `woodwool_board_35` → `phonoabsorbent`.**
  Cement-bonded wood wool is genuinely both a building board and an acoustic
  product. Classified by the use it is specified for here.
- **`seat_upholstered_empty`, `seat_upholstered_occupied`,
  `pew_wood_occupied` → `furnishing`.** `pew_wood_occupied` absorbs mostly
  because of the people in it rather than the timber, which makes "material" a
  stretch for all three. ADR 0014 already records that per-object absorption is
  unsupported and that an audience is modelled as an α over the seating area;
  `furnishing` is consistent with that.
- **`plasterboard_studs` → `structural`.** A stud wall with a cavity is a
  resonant panel absorber at 125 Hz (α = 0.29) whether or not anyone intended
  it. It is construction, not a product.

**appliesTo**

- **`plasterboard_studs`, `wood_panelling`, `plywood_panel`,
  `plaster_gypsum_ceiling` → `all`.** All four are named after a wall build-up
  ("on studs", "on battens"), which argues for `wall`. All four are equally used
  as ceiling linings, and the enum cannot say "wall or ceiling", so the
  permissive value was chosen: a wrongly *blocked* assignment is a bug a user
  cannot work around, while a wrongly *permitted* one is a choice they will not
  make.
- **`marble_tile` → `all`.** Floor and wall, not ceiling. Same reasoning.
- **`concrete_block_porous`, `concrete_block_painted`, `brick_bare`,
  `brick_painted` → `wall`.** These could have been `all` by the argument above,
  but masonry is definitionally vertical: there is no brick ceiling and no brick
  floor finish. `concrete_bare` is `all` by contrast, because a bare slab really
  is a floor, a ceiling and a wall.
- **`cork_tiles_25` → `all`.** Cork tiles are laid on floors and stuck to walls
  in roughly equal measure.
- **`curtain_*` → `wall`.** A curtain hangs in front of a wall or a window, and
  a window is on a wall. Not `all`, because a curtain on the floor is not a
  thing.
- **`seat_*`, `pew_wood_occupied` → `floor`.** Seating is not a surface finish
  at all; it is modelled as a partial assignment over the floor area it stands
  on, which is how the α figures were measured (per m² of seating block).
- **`vinyl_on_concrete`, `wood_floor_joists`, `parquet_concrete` → `floor`.**
  Uncontroversial, listed for completeness of the floor family.

## Consequences

- The catalog is filterable: five categories, four surface scopes, and the API
  ships both on every row of `GET /api/materials`. No client has to
  string-match an id to decide where a material goes.
- **Every catalog override must now declare `category` and `appliesTo` on every
  entry.** That is a breaking change to the `LoadJSON` document format, taken
  deliberately — see "omission is refused" above. Four override documents inside
  this repository's tests were updated (five in `internal/material`, one in
  `internal/engine`); a site catalog written against the old format will fail to
  load with a message naming the material and listing the admissible values.
- Constructing a `material.Material` by hand now requires both fields, since
  `Upsert` validates. Four ad-hoc test materials gained them — three in
  `internal/stats`, one in `internal/material`.
- No golden was regenerated and no RT60 number moved. The only test that changed
  behaviourally is `TestV2CarriesEveryV1CoefficientUnchanged`, which now checks
  more.
- The enums are closed and case-sensitive. Widening either is an edit in three
  places — the constant, `Valid`, and the independently transcribed set in
  `taxonomy_test.go` — which is the point: a sixth category should be a decision,
  not a typo that decodes.
- `appliesTo` is not enforced by the solver. Nothing stops an API caller
  assigning a suspended ceiling tile to the floor; the field is a UI contract,
  and making it a validation rule would break the escape hatch that lets a user
  model something the catalog did not anticipate. If that becomes a real source
  of mistakes, the check belongs at the API edge (PRD §2.2), not in `stats`.
