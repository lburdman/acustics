package material_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
)

func TestCatalogVersionIsPinned(t *testing.T) {
	// ADR 0004: the goldens are the arithmetic consequence of these alpha
	// values. The version is asserted so a catalog edit cannot silently
	// invalidate every RT60 golden in the repository.
	if got, want := material.CatalogVersion, "v2"; got != want {
		t.Fatalf("CatalogVersion = %q, want %q", got, want)
	}
	if got := material.Catalog().Version(); got != material.CatalogVersion {
		t.Fatalf("Catalog().Version() = %q, want %q", got, material.CatalogVersion)
	}
	if got := material.CatalogV1().Version(); got != "v1" {
		t.Fatalf("CatalogV1().Version() = %q, want %q", got, "v1")
	}
}

// The load-bearing guarantee of ADR 0014: v2 ADDS materials and alters none.
//
// Every RT60 golden in this repository is the arithmetic consequence of the v1
// coefficients. If v2 moved even one of them by 0.01 the goldens would be
// silently measuring a different room, and the failure would look like a
// physics regression rather than a data edit. This test is what makes "v2
// extends v1" a checked fact instead of a claim in a commit message.
func TestV2CarriesEveryV1CoefficientUnchanged(t *testing.T) {
	v1, v2 := material.CatalogV1(), material.Catalog()

	for _, want := range v1.All() {
		got, ok := v2.Get(want.ID)
		if !ok {
			t.Errorf("material %q present in v1 is missing from v2", want.ID)
			continue
		}
		if got.Alpha != want.Alpha {
			t.Errorf("material %q: v1 alpha %v, v2 alpha %v — v2 must not alter a published coefficient",
				want.ID, want.Alpha, got.Alpha)
		}
		if got.Name != want.Name {
			t.Errorf("material %q: v1 name %q, v2 name %q", want.ID, want.Name, got.Name)
		}
		// Taxonomy travels with the material, so v2 must not quietly reclassify
		// one of the seven either (ADR 0019).
		if got.Category != want.Category || got.AppliesTo != want.AppliesTo {
			t.Errorf("material %q: v1 is %s/%s, v2 is %s/%s — v2 must not reclassify a v1 material",
				want.ID, want.Category, want.AppliesTo, got.Category, got.AppliesTo)
		}
	}

	// v1 must also remain exactly seven materials: it is a frozen reference for
	// reproducing archived results, not a living document.
	if got := len(v1.All()); got != 7 {
		t.Errorf("v1 holds %d materials, want exactly the 7 of PRD §7", got)
	}
}

// Every material in the catalog, at every band, must be a usable absorption
// fraction. Published reverberation-room tables routinely exceed 1.0 through
// edge diffraction, so this is the guard that those artefacts were clamped
// before ingestion rather than carried in (ADR 0014).
func TestEveryCatalogedMaterialIsPhysicallyValid(t *testing.T) {
	for _, set := range []*material.Set{material.Catalog(), material.CatalogV1()} {
		for _, m := range set.All() {
			if err := m.Validate(); err != nil {
				t.Errorf("catalog %s: %v", set.Version(), err)
			}
			if m.Name == "" || m.Name == m.ID {
				t.Errorf("catalog %s: material %q has no human-readable name", set.Version(), m.ID)
			}
		}
	}
}

// A catalog this size is easy to extend carelessly. Absorption is a fraction,
// so a value of exactly 0 across every band would be a perfect mirror and
// almost certainly a data-entry hole rather than a measurement — most often the
// literal 0.00 placeholders that some published tables use for bands they never
// measured (see docs/CATALOG_SOURCES.md).
func TestNoCatalogedMaterialIsSilentlyAllZero(t *testing.T) {
	for _, m := range material.Catalog().All() {
		allZero := true
		for _, b := range octave.Bands() {
			if m.Alpha[b] != 0 {
				allZero = false
			}
		}
		if allZero {
			t.Errorf("material %q absorbs nothing in any band; that is a placeholder, not a measurement", m.ID)
		}
	}
}

// The full PRD 7 table, transcribed independently of the implementation.
func TestSeedCatalogMatchesThePRDTable(t *testing.T) {
	want := map[string]octave.Values{
		"concrete_painted":     {0.01, 0.01, 0.02, 0.02, 0.02, 0.03},
		"glass_single":         {0.35, 0.25, 0.18, 0.12, 0.07, 0.04},
		"door_wood":            {0.14, 0.10, 0.08, 0.08, 0.08, 0.08},
		"carpet_thin":          {0.02, 0.03, 0.05, 0.10, 0.30, 0.40},
		"foam_50":              {0.10, 0.25, 0.60, 0.85, 0.95, 0.98},
		"mineralwool_panel_50": {0.20, 0.55, 0.85, 0.95, 0.90, 0.85},
		"curtain_medium":       {0.07, 0.31, 0.49, 0.75, 0.70, 0.60},
	}
	c := material.Catalog()
	for id, alpha := range want {
		m, ok := c.Get(id)
		if !ok {
			t.Errorf("material %q missing from the seed catalog", id)
			continue
		}
		if m.Alpha != alpha {
			t.Errorf("material %q alpha = %v, want %v", id, m.Alpha, alpha)
		}
		if m.Name == "" {
			t.Errorf("material %q has no display name", id)
		}
	}
	// The PRD §7 seven must still be present in the default catalog, unchanged.
	if len(c.All()) < len(want) {
		t.Errorf("catalog holds %d materials, want at least the %d of PRD §7", len(c.All()), len(want))
	}
}

func TestDefaultCatalogHoldsTheResearchedAdditions(t *testing.T) {
	c := material.Catalog()
	if got, want := len(c.All()), 47; got != want {
		t.Fatalf("catalog holds %d materials, want %d (7 from PRD §7 + 39 researched + the open aperture)", got, want)
	}
	// Spot-check one addition per category against its published row.
	for id, want := range map[string]octave.Values{
		"carpet_heavy":          {0.02, 0.06, 0.14, 0.37, 0.60, 0.65},
		"brick_bare":            {0.03, 0.03, 0.03, 0.04, 0.05, 0.07},
		"glass_double":          {0.15, 0.05, 0.03, 0.03, 0.02, 0.02},
		"ceiling_tile_mineral":  {0.32, 0.33, 0.67, 0.97, 0.96, 0.93},
		"curtain_heavy":         {0.14, 0.35, 0.55, 0.72, 0.70, 0.65},
		"bass_trap_membrane":    {0.60, 0.30, 0.10, 0.09, 0.09, 0.09},
		"mineralwool_panel_100": {0.66, 0.85, 1.00, 0.96, 1.00, 1.00},
	} {
		m, ok := c.Get(id)
		if !ok {
			t.Errorf("material %q missing", id)
			continue
		}
		if m.Alpha != want {
			t.Errorf("material %q alpha = %v, want %v", id, m.Alpha, want)
		}
	}
}

// A membrane absorber works by resonance, not porosity: it absorbs at LOW
// frequency and reflects above. Getting this backwards is the classic
// data-entry error for bass traps, and it would make the tool recommend the
// exact opposite treatment for a boomy room.
func TestBassTrapAbsorbsLowFrequenciesNotHigh(t *testing.T) {
	m, ok := material.Catalog().Get("bass_trap_membrane")
	if !ok {
		t.Fatal("bass_trap_membrane missing")
	}
	if m.Alpha[octave.B125] <= m.Alpha[octave.B4k] {
		t.Fatalf("bass trap absorbs %v at 125 Hz and %v at 4 kHz; a membrane absorber must do the reverse",
			m.Alpha[octave.B125], m.Alpha[octave.B4k])
	}
}

// Porous absorbers do the opposite, and thicker ones reach lower. Anything that
// violates this ordering is almost certainly a transcription slip.
func TestPorousAbsorbersImproveWithThickness(t *testing.T) {
	for _, family := range [][2]string{
		{"foam_25", "foam_100"},
		{"mineralwool_panel_25", "mineralwool_panel_100"},
		{"polyester_panel_25", "polyester_panel_50"},
		{"woodwool_board_25", "woodwool_board_35"},
	} {
		thin, ok1 := material.Catalog().Get(family[0])
		thick, ok2 := material.Catalog().Get(family[1])
		if !ok1 || !ok2 {
			t.Errorf("family %v: missing material", family)
			continue
		}
		// Low frequency is where thickness buys the most.
		if thick.Alpha[octave.B125] < thin.Alpha[octave.B125] {
			t.Errorf("%s absorbs %v at 125 Hz but the thinner %s absorbs %v",
				family[1], thick.Alpha[octave.B125], family[0], thin.Alpha[octave.B125])
		}
	}
}

func TestGetOnUnknownIDReportsMissing(t *testing.T) {
	if _, ok := material.Catalog().Get("unobtainium"); ok {
		t.Fatal("Get on an unknown id reported success")
	}
}

func TestAllReturnsMaterialsInStableOrder(t *testing.T) {
	c := material.Catalog()
	first, second := c.All(), c.All()
	if len(first) != len(second) {
		t.Fatalf("unstable catalog length")
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("All() is not deterministic at %d: %q vs %q", i, first[i].ID, second[i].ID)
		}
	}
}

func TestCatalogIsNotMutableThroughAll(t *testing.T) {
	c := material.Catalog()
	got := c.All()
	got[0].Alpha[0] = 0.99
	if again, _ := c.Get(got[0].ID); again.Alpha[0] == 0.99 {
		t.Fatal("All() exposes shared state; a caller mutated the pinned catalog")
	}
}

// Catalog() must hand back an independent view each call, or one request's
// override would leak into the next.
func TestCatalogCallsAreIndependent(t *testing.T) {
	a, b := material.Catalog(), material.Catalog()
	if err := a.Upsert(material.Material{ID: "test_only", Name: "T", Alpha: octave.Uniform(0.5),
		Category: material.CategoryPhonoabsorbent, AppliesTo: material.AppliesToAll}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if _, ok := b.Get("test_only"); ok {
		t.Fatal("a material added to one catalog appeared in another")
	}
}

// --- external override -----------------------------------------------------

func TestLoadJSONOverridesAndAddsMaterials(t *testing.T) {
	const doc = `{
	  "version": "site-2026",
	  "materials": [
	    {"id": "carpet_thin", "name": "Thin carpet (measured on site)",
	     "alpha": [0.03, 0.05, 0.08, 0.15, 0.35, 0.45],
	     "category": "furnishing", "appliesTo": "floor"},
	    {"id": "bass_trap_custom", "name": "Custom corner trap",
	     "alpha": [0.60, 0.70, 0.55, 0.40, 0.35, 0.30],
	     "category": "phonoabsorbent", "appliesTo": "all"}
	  ]
	}`
	c, err := material.LoadJSON(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	if got, want := c.Version(), "site-2026"; got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}
	overridden, ok := c.Get("carpet_thin")
	if !ok {
		t.Fatal("overridden material missing")
	}
	if overridden.Alpha[octave.B125] != 0.03 {
		t.Errorf("override did not take effect: alpha125 = %v", overridden.Alpha[octave.B125])
	}
	if _, ok := c.Get("bass_trap_custom"); !ok {
		t.Error("added material missing")
	}
	// Seed entries not mentioned in the override survive.
	if _, ok := c.Get("concrete_painted"); !ok {
		t.Error("LoadJSON dropped a seed material that the override did not mention")
	}
}

// An override that omits its version would silently inherit the seed's, and the
// result would then be stamped v2 while being unreproducible from v2 — the exact
// failure the pinned version exists to prevent (ADR 0004).
func TestLoadJSONRequiresAnOverrideToDeclareItsVersion(t *testing.T) {
	const material0 = `{"id":"carpet_thin","name":"Measured","alpha":[0.5,0.5,0.5,0.5,0.5,0.5],` +
		`"category":"furnishing","appliesTo":"floor"}`

	if _, err := material.LoadJSON(strings.NewReader(`{"materials":[` + material0 + `]}`)); err == nil {
		t.Fatal("an override with no version was accepted")
	}
	if _, err := material.LoadJSON(strings.NewReader(`{"version":"","materials":[` + material0 + `]}`)); err == nil {
		t.Fatal("an override with an empty version was accepted")
	}

	c, err := material.LoadJSON(strings.NewReader(`{"version":"site-a","materials":[` + material0 + `]}`))
	if err != nil {
		t.Fatalf("an override that declares its version must be accepted: %v", err)
	}
	if got := c.Version(); got != "site-a" {
		t.Errorf("Version() = %q, want %q: the override's version must replace the seed's", got, "site-a")
	}
}

// Version guards its nil receiver like Get, All and IDs do. Without it
// stats.Compute and compare.Compare panic on a nil catalog, and the calculation
// path never panics (PRD 2.2).
func TestVersionOnANilSetIsEmpty(t *testing.T) {
	var s *material.Set
	if got := s.Version(); got != "" {
		t.Fatalf("(*Set)(nil).Version() = %q, want the empty string", got)
	}
}

func TestLoadJSONDoesNotMutateThePinnedSeed(t *testing.T) {
	const doc = `{"version":"x","materials":[
	  {"id":"carpet_thin","name":"changed","alpha":[0.9,0.9,0.9,0.9,0.9,0.9],
	   "category":"furnishing","appliesTo":"floor"}]}`
	if _, err := material.LoadJSON(strings.NewReader(doc)); err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	seed, _ := material.Catalog().Get("carpet_thin")
	if seed.Alpha[octave.B125] != 0.02 {
		t.Fatalf("the pinned v1 catalog was mutated by an override: alpha125 = %v", seed.Alpha[octave.B125])
	}
}

func TestLoadJSONRejectsInvalidDocuments(t *testing.T) {
	// Every case but the first declares a version and a taxonomy, so that each is
	// rejected for the reason it is named after rather than for a missing version
	// — which TestLoadJSONRequiresAnOverrideToDeclareItsVersion covers on its own
	// — or a missing category, which TestLoadJSONRejectsAnUnclassifiedMaterial
	// covers on its own.
	const tax = `"category":"structural","appliesTo":"all"`
	cases := []struct{ name, doc string }{
		{"malformed", `{"materials": [`},
		{"empty id", `{"version":"t","materials":[{"id":"","name":"x","alpha":[0,0,0,0,0,0],` + tax + `}]}`},
		{"alpha above one", `{"version":"t","materials":[{"id":"x","name":"x","alpha":[1.2,0,0,0,0,0],` + tax + `}]}`},
		{"negative alpha", `{"version":"t","materials":[{"id":"x","name":"x","alpha":[-0.1,0,0,0,0,0],` + tax + `}]}`},
		{"too few bands", `{"version":"t","materials":[{"id":"x","name":"x","alpha":[0.1,0.1,0.1],` + tax + `}]}`},
		{"too many bands", `{"version":"t","materials":[{"id":"x","name":"x","alpha":[0.1,0.1,0.1,0.1,0.1,0.1,0.1],` + tax + `}]}`},
		{"duplicate id", `{"version":"t","materials":[
		    {"id":"x","name":"a","alpha":[0.1,0.1,0.1,0.1,0.1,0.1],` + tax + `},
		    {"id":"x","name":"b","alpha":[0.2,0.2,0.2,0.2,0.2,0.2],` + tax + `}]}`},
		{"unknown field", `{"version":"t","materials":[{"id":"x","name":"x","alpha":[0.1,0.1,0.1,0.1,0.1,0.1],` +
			tax + `,"colour":"beige"}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := material.LoadJSON(strings.NewReader(c.doc)); err == nil {
				t.Fatalf("LoadJSON accepted an invalid document (%s)", c.name)
			}
		})
	}
}

// A badly concatenated override file must be refused whole. Applying its first
// document and ignoring the rest would silently drop the other overrides.
func TestLoadJSONRejectsContentAfterTheDocument(t *testing.T) {
	const doc = `{"version":"site","materials":[{"id":"carpet_thin","name":"Measured",` +
		`"alpha":[0.5,0.5,0.5,0.5,0.5,0.5],"category":"furnishing","appliesTo":"floor"}]}`

	cases := []struct{ name, trailer string }{
		{"second object", doc},
		{"second object on a new line", "\n" + doc + "\n"},
		{"empty object", `{}`},
		{"null", ` null`},
		{"garbage", ` garbage`},
		{"stray closing brace", `}`},
		{"stray closing bracket", `]`},
		{"stray closing brace after newline", "\n}\n"},
		{"comma", `,`},
		{"truncated object", `{"version":`},
		// Unicode whitespace that JSON does not count as whitespace.
		{"form feed", "\f"},
		{"no-break space", "\u00a0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			set, err := material.LoadJSON(strings.NewReader(doc + c.trailer))
			var verr *material.ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("LoadJSON error = %v, want a *ValidationError", err)
			}
			if want := "only whitespace may follow"; !strings.Contains(verr.Reason, want) {
				t.Errorf("Reason = %q, want it to contain %q", verr.Reason, want)
			}
			if set != nil {
				t.Error("LoadJSON returned a set alongside the rejection")
			}
		})
	}
}

func TestLoadJSONAcceptsTrailingWhitespace(t *testing.T) {
	const doc = `{"version":"site","materials":[]}`

	cases := []struct{ name, trailer string }{
		{"nothing", ""},
		{"newline", "\n"},
		{"CRLF", "\r\n"},
		{"all JSON whitespace", " \t\r\n\n  "},
		// Longer than the decoder's read buffer, so the check has to refill it.
		{"long run", strings.Repeat("\n", 1<<16)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			set, err := material.LoadJSON(strings.NewReader(doc + c.trailer))
			if err != nil {
				t.Fatalf("LoadJSON: %v", err)
			}
			if got := set.Version(); got != "site" {
				t.Errorf("Version() = %q, want %q", got, "site")
			}
		})
	}
}

// alpha == 1.0 is physically meaningful (a perfectly absorbing opening), so it
// must be accepted even though anything above it is rejected.
func TestLoadJSONAcceptsFullyAbsorbingMaterial(t *testing.T) {
	const doc = `{"version":"site","materials":[{"id":"open_window","name":"Open window","alpha":[1,1,1,1,1,1],` +
		`"category":"window","appliesTo":"wall"}]}`
	if _, err := material.LoadJSON(strings.NewReader(doc)); err != nil {
		t.Fatalf("alpha = 1.0 must be accepted, got %v", err)
	}
}

func TestUpsertValidatesTheMaterial(t *testing.T) {
	c := material.Catalog()
	full := material.Material{ID: "y", Name: "y", Alpha: octave.Uniform(0.1),
		Category: material.CategoryStructural, AppliesTo: material.AppliesToAll}

	noID := full
	noID.ID = ""
	if err := c.Upsert(noID); err == nil {
		t.Error("Upsert accepted a material with no id")
	}
	badAlpha := full
	badAlpha.Alpha = octave.Uniform(2)
	if err := c.Upsert(badAlpha); err == nil {
		t.Error("Upsert accepted an out-of-range alpha")
	}
	noCategory := full
	noCategory.Category = ""
	if err := c.Upsert(noCategory); err == nil {
		t.Error("Upsert accepted a material with no category")
	}
	noAppliesTo := full
	noAppliesTo.AppliesTo = ""
	if err := c.Upsert(noAppliesTo); err == nil {
		t.Error("Upsert accepted a material with no appliesTo")
	}
	if err := c.Upsert(full); err != nil {
		t.Errorf("Upsert rejected a fully specified material: %v", err)
	}
}
