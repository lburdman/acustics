package material_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
)

// The admissible sets, transcribed independently of the implementation so that
// widening either enum is a deliberate edit here as well (ADR 0019).
var (
	validCategories = map[material.Category]bool{
		"structural":     true,
		"door":           true,
		"window":         true,
		"aperture":       true,
		"phonoabsorbent": true,
		"furnishing":     true,
	}
	validAppliesTo = map[material.AppliesTo]bool{
		"wall":    true,
		"floor":   true,
		"ceiling": true,
		"all":     true,
	}
)

func TestTaxonomyConstantsMatchTheirWireValues(t *testing.T) {
	for got, want := range map[material.Category]string{
		material.CategoryStructural:     "structural",
		material.CategoryDoor:           "door",
		material.CategoryWindow:         "window",
		material.CategoryAperture:       "aperture",
		material.CategoryPhonoabsorbent: "phonoabsorbent",
		material.CategoryFurnishing:     "furnishing",
	} {
		if string(got) != want {
			t.Errorf("category constant = %q, want %q", got, want)
		}
	}
	for got, want := range map[material.AppliesTo]string{
		material.AppliesToWall:    "wall",
		material.AppliesToFloor:   "floor",
		material.AppliesToCeiling: "ceiling",
		material.AppliesToAll:     "all",
	} {
		if string(got) != want {
			t.Errorf("appliesTo constant = %q, want %q", got, want)
		}
	}
}

func TestValidAcceptsExactlyTheDefinedValues(t *testing.T) {
	for c := range validCategories {
		if !c.Valid() {
			t.Errorf("Category(%q).Valid() = false, want true", c)
		}
	}
	for _, c := range []material.Category{"", "Structural", "absorber", "phono", "STRUCTURAL"} {
		if c.Valid() {
			t.Errorf("Category(%q).Valid() = true; the enum is closed and case-sensitive", c)
		}
	}
	for a := range validAppliesTo {
		if !a.Valid() {
			t.Errorf("AppliesTo(%q).Valid() = false, want true", a)
		}
	}
	for _, a := range []material.AppliesTo{"", "Wall", "walls", "any", "wall|ceiling"} {
		if a.Valid() {
			t.Errorf("AppliesTo(%q).Valid() = true; the enum is closed and case-sensitive", a)
		}
	}
}

// Every shipped material, in both catalogs, must carry a usable taxonomy. An
// unclassified material would not be refused anywhere at runtime — it would
// simply drop out of every filtered list, which is the kind of absence nobody
// notices until a user asks where their carpet went.
func TestEveryCatalogedMaterialIsClassified(t *testing.T) {
	for _, set := range []*material.Set{material.Catalog(), material.CatalogV1()} {
		for _, m := range set.All() {
			t.Run(set.Version()+"/"+m.ID, func(t *testing.T) {
				if !validCategories[m.Category] {
					t.Errorf("category = %q, which is not an admissible value", m.Category)
				}
				if !validAppliesTo[m.AppliesTo] {
					t.Errorf("appliesTo = %q, which is not an admissible value", m.AppliesTo)
				}
			})
		}
	}
}

// The taxonomy has to survive a round trip through the decoder, not merely exist
// on the struct: these are the exact assignments the UI filters on.
func TestCatalogTaxonomyIsAsClassified(t *testing.T) {
	want := map[string]struct {
		category  material.Category
		appliesTo material.AppliesTo
	}{
		// One per category, plus the surface-scoped edges.
		"concrete_painted":     {material.CategoryStructural, material.AppliesToAll},
		"brick_bare":           {material.CategoryStructural, material.AppliesToWall},
		"parquet_concrete":     {material.CategoryStructural, material.AppliesToFloor},
		"door_wood":            {material.CategoryDoor, material.AppliesToWall},
		"glass_double":         {material.CategoryWindow, material.AppliesToWall},
		"aperture_open":        {material.CategoryAperture, material.AppliesToWall},
		"mineralwool_panel_50": {material.CategoryPhonoabsorbent, material.AppliesToAll},
		"ceiling_tile_mineral": {material.CategoryPhonoabsorbent, material.AppliesToCeiling},
		"carpet_heavy":         {material.CategoryFurnishing, material.AppliesToFloor},
		"curtain_heavy":        {material.CategoryFurnishing, material.AppliesToWall},
		"cork_tiles_25":        {material.CategoryFurnishing, material.AppliesToAll},
	}
	c := material.Catalog()
	for id, w := range want {
		m, ok := c.Get(id)
		if !ok {
			t.Errorf("material %q missing from the catalog", id)
			continue
		}
		if m.Category != w.category {
			t.Errorf("material %q category = %q, want %q", id, m.Category, w.category)
		}
		if m.AppliesTo != w.appliesTo {
			t.Errorf("material %q appliesTo = %q, want %q", id, m.AppliesTo, w.appliesTo)
		}
	}
}

// Category is a claim about what a material *is*, so it has to agree with what
// the material *does*. A purpose-made absorber that absorbs nothing anywhere is
// either mislabelled or mistyped, and both look identical in a dropdown.
func TestEveryPhonoabsorbentActuallyAbsorbs(t *testing.T) {
	const floor = 0.5 // in at least one band; a membrane trap only reaches it low
	for _, m := range material.Catalog().All() {
		if m.Category != material.CategoryPhonoabsorbent {
			continue
		}
		peak := 0.0
		for _, b := range octave.Bands() {
			if m.Alpha[b] > peak {
				peak = m.Alpha[b]
			}
		}
		if peak < floor {
			t.Errorf("material %q is classified phonoabsorbent but peaks at alpha = %v; "+
				"a purpose-made absorber reaches at least %v somewhere", m.ID, peak, floor)
		}
	}
}

// Surface scope is a permission. Carpet on a ceiling and a suspended ceiling
// tile on a floor are not modelling choices, they are mistakes, so the two
// families that genuinely belong to one surface must say so.
func TestSurfaceBoundMaterialsAreNotUniversal(t *testing.T) {
	for _, id := range []string{"carpet_thin", "carpet_heavy", "carpet_thick_underlay"} {
		m, ok := material.Catalog().Get(id)
		if !ok {
			t.Errorf("material %q missing", id)
			continue
		}
		if m.AppliesTo != material.AppliesToFloor {
			t.Errorf("carpet %q applies to %q; carpet goes on the floor", id, m.AppliesTo)
		}
	}
	for _, id := range []string{"ceiling_tile_mineral", "ceiling_tile_glasswool", "ceiling_gypsum_perforated"} {
		m, ok := material.Catalog().Get(id)
		if !ok {
			t.Errorf("material %q missing", id)
			continue
		}
		if m.AppliesTo != material.AppliesToCeiling {
			t.Errorf("suspended ceiling tile %q applies to %q; it needs a plenum above it", id, m.AppliesTo)
		}
	}
}

// A door leaf, a pane of glass and the empty hole where either of them would go
// all live in a wall: geom relocates their area out of the wall that contains
// them rather than adding new enclosing area, so the wall is the only surface
// any of them can be assigned to.
func TestOpeningsBelongToWalls(t *testing.T) {
	for _, m := range material.Catalog().All() {
		if m.Category != material.CategoryDoor && m.Category != material.CategoryWindow &&
			m.Category != material.CategoryAperture {
			continue
		}
		if m.AppliesTo != material.AppliesToWall {
			t.Errorf("material %q is a %s but applies to %q; an opening is cut out of a wall",
				m.ID, m.Category, m.AppliesTo)
		}
	}
}

// An open aperture is not a measurement, it is a definition: the "open window
// unit" the sabin itself derives from. Kuttruff, Room Acoustics §2.4 — an open
// window is a laterally bounded surface behind which free space extends, its
// wall impedance is Z = rho0*c/cos(theta), so R = 0 and alpha = 1 at every angle
// of incidence and therefore in every band. A value below 1 in any band would
// not be a refinement, it would be a different physical claim (ADR 0020).
func TestOpenApertureAbsorbsCompletelyInEveryBand(t *testing.T) {
	m, ok := material.Catalog().Get("aperture_open")
	if !ok {
		t.Fatal("aperture_open missing from the default catalog")
	}
	if m.Category != material.CategoryAperture {
		t.Errorf("aperture_open category = %q, want %q", m.Category, material.CategoryAperture)
	}
	for _, b := range octave.Bands() {
		if m.Alpha[b] != 1.0 {
			t.Errorf("aperture_open alpha at %s Hz = %v, want exactly 1.0", b, m.Alpha[b])
		}
	}
}

// --- decode-time rejection -------------------------------------------------

func override(entry string) string {
	return `{"version":"site","materials":[` + entry + `]}`
}

func TestLoadJSONRejectsAnUnclassifiedMaterial(t *testing.T) {
	const alpha = `"alpha":[0.1,0.1,0.1,0.1,0.1,0.1]`
	cases := []struct{ name, entry, wantIn string }{
		{
			"unknown category",
			`{"id":"x","name":"x",` + alpha + `,"category":"soundproofing","appliesTo":"wall"}`,
			`category "soundproofing"`,
		},
		{
			"unknown appliesTo",
			`{"id":"x","name":"x",` + alpha + `,"category":"structural","appliesTo":"corner"}`,
			`appliesTo "corner"`,
		},
		{
			// Omission is refused rather than defaulted: a silently supplied
			// category is a wrong label nobody was told about (ADR 0019).
			"missing category",
			`{"id":"x","name":"x",` + alpha + `,"appliesTo":"wall"}`,
			`category ""`,
		},
		{
			"missing appliesTo",
			`{"id":"x","name":"x",` + alpha + `,"category":"structural"}`,
			`appliesTo ""`,
		},
		{
			"empty category",
			`{"id":"x","name":"x",` + alpha + `,"category":"","appliesTo":"wall"}`,
			`category ""`,
		},
		{
			"category in the wrong case",
			`{"id":"x","name":"x",` + alpha + `,"category":"Structural","appliesTo":"wall"}`,
			`category "Structural"`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := material.LoadJSON(strings.NewReader(override(c.entry)))
			if err == nil {
				t.Fatalf("LoadJSON accepted a material with an invalid taxonomy (%s)", c.name)
			}
			if !strings.Contains(err.Error(), c.wantIn) {
				t.Errorf("error %q does not name the offending value %q", err, c.wantIn)
			}
			// The message has to say what would have been acceptable, or the
			// caller is left guessing at a closed enum.
			if !strings.Contains(err.Error(), "must be one of") {
				t.Errorf("error %q does not list the admissible values", err)
			}
		})
	}
}

func TestLoadJSONAcceptsEveryDefinedTaxonomyValue(t *testing.T) {
	for c := range validCategories {
		for a := range validAppliesTo {
			t.Run(fmt.Sprintf("%s/%s", c, a), func(t *testing.T) {
				entry := fmt.Sprintf(
					`{"id":"x","name":"x","alpha":[0.1,0.1,0.1,0.1,0.1,0.1],"category":%q,"appliesTo":%q}`, c, a)
				set, err := material.LoadJSON(strings.NewReader(override(entry)))
				if err != nil {
					t.Fatalf("LoadJSON: %v", err)
				}
				m, ok := set.Get("x")
				if !ok {
					t.Fatal("the added material is missing")
				}
				if m.Category != c || m.AppliesTo != a {
					t.Errorf("round trip gave %s/%s, want %s/%s", m.Category, m.AppliesTo, c, a)
				}
			})
		}
	}
}
