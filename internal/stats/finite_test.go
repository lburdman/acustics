package stats_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

// uniformCatalog is a catalog holding every default material at one alpha.
func uniformCatalog(t *testing.T, alpha string) *material.Set {
	t.Helper()
	var entries []string
	for _, id := range []string{"concrete_painted", "door_wood", "glass_single"} {
		bands := strings.TrimSuffix(strings.Repeat(alpha+",", 6), ",")
		entries = append(entries, `{"id":"`+id+`","name":"x","alpha":[`+bands+
			`],"category":"structural","appliesTo":"all"}`)
	}
	cat, err := material.LoadJSON(strings.NewReader(
		`{"version":"test","materials":[` + strings.Join(entries, ",") + `]}`))
	if err != nil {
		t.Fatalf("material.LoadJSON: %v", err)
	}
	return cat
}

func TestComputeRefusesARoomItCannotCompute(t *testing.T) {
	cases := []struct {
		name     string
		room     geom.Room
		quantity string
	}{
		{"volume overflows", geom.Room{Lx: 1e200, Ly: 1e200, Lz: 1}, "volume"},
		{"volume underflows", geom.Room{Lx: 3, Ly: 1e-200, Lz: 1e-200}, "volume"},
		{"area overflows under a finite volume", geom.Room{Lx: 1e308, Ly: 1, Lz: 1}, "total area"},
		// Every surface is inside the area tolerance, so none is left to absorb.
		{"surfaces too small to resolve", geom.Room{Lx: 1e-6, Ly: 1e-6, Lz: 1e-6}, "absorption area at 125 Hz"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g, err := geom.New(c.room, nil)
			if err != nil {
				t.Fatalf("geom.New: %v", err)
			}
			_, err = stats.Compute(g, stats.Plan{}, material.Catalog())
			var nce *stats.NotComputableError
			if !errors.As(err, &nce) {
				t.Fatalf("got %T (%v), want *stats.NotComputableError", err, err)
			}
			if nce.Quantity != c.quantity {
				t.Errorf("quantity = %q (value %v), want %q", nce.Quantity, nce.Value, c.quantity)
			}
		})
	}
}

// An absorption so slight that the reverberation time itself is unrepresentable:
// only a custom catalog can express it.
func TestComputeRefusesAnUnrepresentableRT60(t *testing.T) {
	cases := []struct{ name, alpha, quantity string }{
		{"Sabine overflows", "1e-320", "Sabine RT60 at 125 Hz"},
		// ln(1−ᾱ) rounds to zero although Sabine is still finite.
		{"Eyring overflows", "1e-20", "Eyring RT60 at 125 Hz"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := stats.Compute(reference.Geometry(), stats.Plan{}, uniformCatalog(t, c.alpha))
			var nce *stats.NotComputableError
			if !errors.As(err, &nce) {
				t.Fatalf("got %T (%v), want *stats.NotComputableError", err, err)
			}
			if nce.Quantity != c.quantity {
				t.Errorf("quantity = %q (value %v), want %q", nce.Quantity, nce.Value, c.quantity)
			}
		})
	}
}

// The volume and every area are representable, and the material does absorb, but
// each area times α rounds to zero. That is the arithmetic failing, not a room
// that absorbs nothing.
func TestComputeDoesNotReportAnUnderflowedAbsorptionAsNone(t *testing.T) {
	g, err := geom.New(geom.Room{Lx: 0.1, Ly: 0.1, Lz: 0.1}, nil)
	if err != nil {
		t.Fatalf("geom.New: %v", err)
	}
	_, err = stats.Compute(g, stats.Plan{}, uniformCatalog(t, "1e-323"))
	var nce *stats.NotComputableError
	if !errors.As(err, &nce) {
		t.Fatalf("got %T (%v), want *stats.NotComputableError", err, err)
	}
	if want := "absorption area at 125 Hz"; nce.Quantity != want {
		t.Errorf("quantity = %q (value %v), want %q", nce.Quantity, nce.Value, want)
	}
}

// A room that absorbs nothing is still reported as that, not as uncomputable.
func TestComputeStillReportsNoAbsorption(t *testing.T) {
	_, err := stats.Compute(reference.Geometry(), stats.Plan{}, uniformCatalog(t, "0"))
	var nae *stats.NoAbsorptionError
	if !errors.As(err, &nae) {
		t.Fatalf("got %T (%v), want *stats.NoAbsorptionError", err, err)
	}
}
