package material_test

import (
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
)

func TestCatalogVersionIsPinnedToV1(t *testing.T) {
	// ADR 0004: the goldens are the arithmetic consequence of these alpha
	// values. The version is asserted so a catalog edit cannot silently
	// invalidate every RT60 golden in the repository.
	if got, want := material.CatalogVersion, "v1"; got != want {
		t.Fatalf("CatalogVersion = %q, want %q", got, want)
	}
	if got := material.Catalog().Version(); got != material.CatalogVersion {
		t.Fatalf("Catalog().Version() = %q, want %q", got, material.CatalogVersion)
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
	if got, want := len(c.All()), len(want); got != want {
		t.Errorf("catalog holds %d materials, want exactly %d", got, want)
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
	if err := a.Upsert(material.Material{ID: "test_only", Name: "T", Alpha: octave.Uniform(0.5)}); err != nil {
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
	     "alpha": [0.03, 0.05, 0.08, 0.15, 0.35, 0.45]},
	    {"id": "bass_trap_custom", "name": "Custom corner trap",
	     "alpha": [0.60, 0.70, 0.55, 0.40, 0.35, 0.30]}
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

func TestLoadJSONDoesNotMutateThePinnedSeed(t *testing.T) {
	const doc = `{"version":"x","materials":[
	  {"id":"carpet_thin","name":"changed","alpha":[0.9,0.9,0.9,0.9,0.9,0.9]}]}`
	if _, err := material.LoadJSON(strings.NewReader(doc)); err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	seed, _ := material.Catalog().Get("carpet_thin")
	if seed.Alpha[octave.B125] != 0.02 {
		t.Fatalf("the pinned v1 catalog was mutated by an override: alpha125 = %v", seed.Alpha[octave.B125])
	}
}

func TestLoadJSONRejectsInvalidDocuments(t *testing.T) {
	cases := []struct{ name, doc string }{
		{"malformed", `{"materials": [`},
		{"empty id", `{"materials":[{"id":"","name":"x","alpha":[0,0,0,0,0,0]}]}`},
		{"alpha above one", `{"materials":[{"id":"x","name":"x","alpha":[1.2,0,0,0,0,0]}]}`},
		{"negative alpha", `{"materials":[{"id":"x","name":"x","alpha":[-0.1,0,0,0,0,0]}]}`},
		{"too few bands", `{"materials":[{"id":"x","name":"x","alpha":[0.1,0.1,0.1]}]}`},
		{"too many bands", `{"materials":[{"id":"x","name":"x","alpha":[0.1,0.1,0.1,0.1,0.1,0.1,0.1]}]}`},
		{"duplicate id", `{"materials":[
		    {"id":"x","name":"a","alpha":[0.1,0.1,0.1,0.1,0.1,0.1]},
		    {"id":"x","name":"b","alpha":[0.2,0.2,0.2,0.2,0.2,0.2]}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := material.LoadJSON(strings.NewReader(c.doc)); err == nil {
				t.Fatalf("LoadJSON accepted an invalid document (%s)", c.name)
			}
		})
	}
}

// alpha == 1.0 is physically meaningful (a perfectly absorbing opening), so it
// must be accepted even though anything above it is rejected.
func TestLoadJSONAcceptsFullyAbsorbingMaterial(t *testing.T) {
	const doc = `{"materials":[{"id":"open_window","name":"Open window","alpha":[1,1,1,1,1,1]}]}`
	if _, err := material.LoadJSON(strings.NewReader(doc)); err != nil {
		t.Fatalf("alpha = 1.0 must be accepted, got %v", err)
	}
}

func TestUpsertValidatesTheMaterial(t *testing.T) {
	c := material.Catalog()
	if err := c.Upsert(material.Material{ID: "", Name: "x", Alpha: octave.Uniform(0.1)}); err == nil {
		t.Error("Upsert accepted a material with no id")
	}
	if err := c.Upsert(material.Material{ID: "y", Name: "y", Alpha: octave.Uniform(2)}); err == nil {
		t.Error("Upsert accepted an out-of-range alpha")
	}
}
