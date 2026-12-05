package reference

import (
	"reflect"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/stats"
)

// clonePlan is an independent deep copy: new assignment slice and new AreaM2
// pointers, so a snapshot cannot alias state a later call might mutate.
func clonePlan(p stats.Plan) stats.Plan {
	out := stats.Plan{BaseMaterialID: p.BaseMaterialID}
	if p.Assignments != nil {
		out.Assignments = make([]stats.Assignment, len(p.Assignments))
		for i, a := range p.Assignments {
			if a.AreaM2 != nil {
				a.AreaM2 = stats.Area(*a.AreaM2)
			}
			if a.Position != nil {
				pos := *a.Position
				a.Position = &pos
			}
			out.Assignments[i] = a
		}
	}
	return out
}

func carpetAndPanelsAssignments() []stats.Assignment {
	return []stats.Assignment{
		{Surface: geom.Floor, MaterialID: "carpet_thin"},
		{Surface: geom.Ceiling, MaterialID: "mineralwool_panel_50", AreaM2: stats.Area(2.5)},
		{Surface: geom.WallC, MaterialID: "mineralwool_panel_50", AreaM2: stats.Area(1.83)},
	}
}

func optimalAssignments() []stats.Assignment {
	return append(carpetAndPanelsAssignments(),
		stats.Assignment{Surface: geom.Window, MaterialID: "curtain_medium"})
}

func TestUntreatedIsTheEmptyPlan(t *testing.T) {
	p := Untreated()
	if len(p.Assignments) != 0 {
		t.Errorf("Untreated() has assignments: %+v", p.Assignments)
	}
	if p.BaseMaterialID != "" {
		t.Errorf("Untreated() BaseMaterialID = %q, want empty", p.BaseMaterialID)
	}
}

func TestCarpetAndPanels(t *testing.T) {
	p := CarpetAndPanels()
	if p.BaseMaterialID != "" {
		t.Errorf("BaseMaterialID = %q, want empty", p.BaseMaterialID)
	}
	if want := carpetAndPanelsAssignments(); !reflect.DeepEqual(p.Assignments, want) {
		t.Errorf("assignments = %+v, want %+v", p.Assignments, want)
	}
}

func TestOptimalIsCarpetAndPanelsPlusACurtainOnTheWindow(t *testing.T) {
	base := CarpetAndPanels()
	p := Optimal()

	if p.BaseMaterialID != base.BaseMaterialID {
		t.Errorf("BaseMaterialID = %q, want %q (unchanged from CarpetAndPanels)",
			p.BaseMaterialID, base.BaseMaterialID)
	}
	if want := optimalAssignments(); !reflect.DeepEqual(p.Assignments, want) {
		t.Errorf("assignments = %+v, want %+v", p.Assignments, want)
	}
}

func TestOptimalDoesNotMutateLaterCarpetAndPanelsPlans(t *testing.T) {
	// Independent snapshot, taken before Optimal runs, sharing nothing with it.
	before := clonePlan(CarpetAndPanels())

	opt := Optimal()
	// Scribble over everything Optimal returned, including the pointees.
	for i := range opt.Assignments {
		opt.Assignments[i].MaterialID = "scribbled"
		if opt.Assignments[i].AreaM2 != nil {
			*opt.Assignments[i].AreaM2 = -1
		}
	}
	opt.BaseMaterialID = "scribbled"

	after := CarpetAndPanels()
	if !reflect.DeepEqual(after, before) {
		t.Errorf("CarpetAndPanels() changed after Optimal() was called and modified:\n got %+v\nwant %+v",
			after, before)
	}

	// A fresh Optimal is unaffected by the scribbling too.
	if got := Optimal().Assignments; !reflect.DeepEqual(got, optimalAssignments()) {
		t.Errorf("Optimal() was affected by an earlier caller's mutation: %+v", got)
	}
}

func scenarios() map[string]stats.Plan {
	return map[string]stats.Plan{
		"Untreated":       Untreated(),
		"CarpetAndPanels": CarpetAndPanels(),
		"Optimal":         Optimal(),
	}
}

func TestScenarioMaterialsExistInTheCatalog(t *testing.T) {
	cat := material.Catalog()
	for name, p := range scenarios() {
		t.Run(name, func(t *testing.T) {
			if p.BaseMaterialID != "" {
				if _, ok := cat.Get(p.BaseMaterialID); !ok {
					t.Errorf("base material %q is not in the catalog", p.BaseMaterialID)
				}
			}
			for _, a := range p.Assignments {
				if _, ok := cat.Get(a.MaterialID); !ok {
					t.Errorf("material %q (on %s) is not in the catalog", a.MaterialID, a.Surface)
				}
			}
		})
	}
}

func TestScenariosEvaluateWithoutError(t *testing.T) {
	cat := material.Catalog()
	g := Geometry()
	for name, p := range scenarios() {
		t.Run(name, func(t *testing.T) {
			res, err := stats.Compute(g, p, cat)
			if err != nil {
				t.Fatalf("stats.Compute: %v", err)
			}
			if !(res.EyringMid > 0) || !(res.SabineMid > 0) {
				t.Errorf("non-positive RT: eyring %v, sabine %v", res.EyringMid, res.SabineMid)
			}
		})
	}
}

func TestTreatmentShortensTheReverberation(t *testing.T) {
	cat := material.Catalog()
	rt := func(p stats.Plan) float64 {
		res, err := stats.Compute(Geometry(), p, cat)
		if err != nil {
			t.Fatal(err)
		}
		return res.EyringMid
	}
	u, c, o := rt(Untreated()), rt(CarpetAndPanels()), rt(Optimal())
	if !(u > c && c > o) {
		t.Errorf("want untreated > carpet+panels > optimal, got %v, %v, %v", u, c, o)
	}
}

// PRD §B2 / ADR 0010: RT_mid(optimal) ≈ 0.448 s within 8%.
func TestOptimalMidBandRT60MatchesThePRD(t *testing.T) {
	const want, tolPct = 0.448, 8.0
	res, err := stats.Compute(Geometry(), Optimal(), material.Catalog())
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := want*(1-tolPct/100), want*(1+tolPct/100)
	if res.EyringMid < lo || res.EyringMid > hi {
		t.Errorf("RT_mid = %v s, want %v s ±%v%% (%v..%v)", res.EyringMid, want, tolPct, lo, hi)
	}
}
