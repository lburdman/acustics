package compare_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

func prdScenarios() []compare.Scenario {
	return []compare.Scenario{
		{Name: "no treatment", Plan: reference.Untreated()},
		{Name: "carpet + 6 panels", Plan: reference.CarpetAndPanels()},
		{Name: "optimal", Plan: reference.Optimal()},
	}
}

func compareRef(t *testing.T, scenarios []compare.Scenario) compare.Table {
	t.Helper()
	table, err := compare.Compare(reference.Geometry(), scenarios, material.Catalog())
	if err != nil {
		t.Fatalf("compare.Compare: %v", err)
	}
	return table
}

func TestTableHasOneRowPerScenarioInRequestOrder(t *testing.T) {
	table := compareRef(t, prdScenarios())
	want := []string{"no treatment", "carpet + 6 panels", "optimal"}
	if len(table.Rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(table.Rows), len(want))
	}
	for i, w := range want {
		if table.Rows[i].Scenario != w {
			t.Errorf("row %d is %q, want %q", i, table.Rows[i].Scenario, w)
		}
	}
}

func TestTableCarriesTheSharedGeometryOnce(t *testing.T) {
	table := compareRef(t, prdScenarios())
	g := reference.Geometry()
	if math.Abs(table.VolumeM3-g.Volume()) > 1e-12 {
		t.Errorf("VolumeM3 = %v, want %v", table.VolumeM3, g.Volume())
	}
	if math.Abs(table.TotalAreaM2-g.TotalArea()) > 1e-12 {
		t.Errorf("TotalAreaM2 = %v, want %v", table.TotalAreaM2, g.TotalArea())
	}
	if table.CatalogVersion != material.CatalogVersion {
		t.Errorf("CatalogVersion = %q, want %q", table.CatalogVersion, material.CatalogVersion)
	}
}

// Each row must be exactly what stats.Compute produces for that plan. The
// comparator tabulates; it must not introduce a second, subtly different
// calculation path.
func TestEachRowMatchesTheStandaloneComputation(t *testing.T) {
	table := compareRef(t, prdScenarios())
	for i, sc := range prdScenarios() {
		want, err := stats.Compute(reference.Geometry(), sc.Plan, material.Catalog())
		if err != nil {
			t.Fatalf("scenario %q: %v", sc.Name, err)
		}
		got := table.Rows[i]
		if got.Eyring != want.Eyring || got.Sabine != want.Sabine {
			t.Errorf("row %q spectra differ from stats.Compute", sc.Name)
		}
		if math.Abs(got.EyringMid-want.EyringMid) > 1e-12 || math.Abs(got.SabineMid-want.SabineMid) > 1e-12 {
			t.Errorf("row %q RT_mid differs: got (%v, %v), want (%v, %v)",
				sc.Name, got.SabineMid, got.EyringMid, want.SabineMid, want.EyringMid)
		}
	}
}

func TestEmptyScenarioListIsAnEmptyTableNotAnError(t *testing.T) {
	table, err := compare.Compare(reference.Geometry(), nil, material.Catalog())
	if err != nil {
		t.Fatalf("comparing nothing should not be an error: %v", err)
	}
	if len(table.Rows) != 0 {
		t.Errorf("got %d rows, want 0", len(table.Rows))
	}
}

// A nil catalog is a caller bug, but Compare reads its version before any
// scenario runs, so it must not be a panic: the calculation path never panics
// (PRD 2.2).
func TestCompareWithANilCatalogDoesNotPanic(t *testing.T) {
	_, err := compare.Compare(reference.Geometry(),
		[]compare.Scenario{{Name: "untreated", Plan: reference.Untreated()}}, nil)
	var ue *stats.UnknownMaterialError
	if !errors.As(err, &ue) {
		t.Fatalf("got %T (%v), want *stats.UnknownMaterialError", err, err)
	}
}

// A failing scenario must say which one it was: in a table of ten
// configurations, "unknown material" alone is not actionable.
func TestAFailingScenarioIsReportedWithItsNameAndIndex(t *testing.T) {
	_, err := compare.Compare(reference.Geometry(), []compare.Scenario{
		{Name: "fine", Plan: reference.Untreated()},
		{Name: "broken", Plan: stats.Plan{
			Assignments: []stats.Assignment{{Surface: geom.Floor, MaterialID: "nope"}},
		}},
	}, material.Catalog())

	var se *compare.ScenarioError
	if !errors.As(err, &se) {
		t.Fatalf("got %T (%v), want *compare.ScenarioError", err, err)
	}
	if se.Name != "broken" || se.Index != 1 {
		t.Errorf("error identifies scenario %q at index %d, want %q at 1", se.Name, se.Index, "broken")
	}
	var ue *stats.UnknownMaterialError
	if !errors.As(err, &ue) {
		t.Error("the underlying stats error must stay unwrappable")
	}
}

func TestUnnamedScenariosGetAPositionalLabel(t *testing.T) {
	table := compareRef(t, []compare.Scenario{{Plan: reference.Untreated()}})
	if table.Rows[0].Scenario == "" {
		t.Fatal("an unnamed scenario produced an unlabelled row")
	}
}

// --- B3 golden check -------------------------------------------------------

// PRD B3: replicate the real room's comparison table and verify monotonic
// ordering of RT_mid — more treatment must mean a lower RT_mid.
func TestGoldenB3ComparisonTableIsMonotonicInTreatment(t *testing.T) {
	table := compareRef(t, prdScenarios())

	for i := 1; i < len(table.Rows); i++ {
		prev, cur := table.Rows[i-1], table.Rows[i]
		if cur.EyringMid >= prev.EyringMid {
			t.Errorf("Eyring RT_mid is not decreasing: %q %.4f then %q %.4f",
				prev.Scenario, prev.EyringMid, cur.Scenario, cur.EyringMid)
		}
		if cur.SabineMid >= prev.SabineMid {
			t.Errorf("Sabine RT_mid is not decreasing: %q %.4f then %q %.4f",
				prev.Scenario, prev.SabineMid, cur.Scenario, cur.SabineMid)
		}
	}
}

// Monotonicity must hold band by band too, not just on the mid average, for
// every band where the added treatment absorbs more than what it replaced.
func TestTreatmentDoesNotIncreaseAbsorptionAnywhere(t *testing.T) {
	table := compareRef(t, prdScenarios())
	untreated, optimal := table.Rows[0], table.Rows[2]
	for _, b := range octave.Bands() {
		if optimal.Eyring[b] > untreated.Eyring[b] {
			t.Errorf("band %s: the optimal treatment lengthened RT60 (%.4f > %.4f)",
				b, optimal.Eyring[b], untreated.Eyring[b])
		}
	}
}

func TestGoldenB3TableMatchesTheStoredFixture(t *testing.T) {
	var want golden.CompareFixture
	golden.Load(t, "compare_reference_table.json", &want)

	if want.CatalogVersion != material.CatalogVersion {
		t.Fatalf("fixture was computed against catalog %q, code pins %q", want.CatalogVersion, material.CatalogVersion)
	}

	table := compareRef(t, prdScenarios())
	if len(table.Rows) != len(want.Rows) {
		t.Fatalf("got %d rows, want %d", len(table.Rows), len(want.Rows))
	}
	tol := golden.RelPct(want.TolerancePct)
	for i, w := range want.Rows {
		got := table.Rows[i]
		if got.Scenario != w.Scenario {
			t.Errorf("row %d: scenario %q, want %q", i, got.Scenario, w.Scenario)
		}
		if err := tol.CheckVector(w.Eyring, got.Eyring); err != nil {
			t.Errorf("row %q Eyring: %v", w.Scenario, err)
		}
		if err := tol.CheckVector(w.Sabine, got.Sabine); err != nil {
			t.Errorf("row %q Sabine: %v", w.Scenario, err)
		}
		if err := tol.Check(w.EyringMid, got.EyringMid); err != nil {
			t.Errorf("row %q Eyring RT_mid: %v", w.Scenario, err)
		}
		if err := tol.Check(w.SabineMid, got.SabineMid); err != nil {
			t.Errorf("row %q Sabine RT_mid: %v", w.Scenario, err)
		}
	}
}
