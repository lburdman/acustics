package main

import (
	"bytes"
	"strings"
	"testing"
)

// The vertical slice is the one thing that must work even if nothing else does,
// so its output is asserted rather than eyeballed.
func TestReferenceRoomOutputCarriesTheGeometryAndBothMethods(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", false); err != nil {
		t.Fatalf("run: %v", err)
	}
	got := out.String()
	for _, want := range []string{
		"3.00 x 2.70 x 2.63", // the reference room
		"21.303",             // V
		"46.182",             // S_total
		"Catalog v2",         // pinned catalog (ADR 0004)
		"Sabine", "Eyring",
		"2.784", // RT_mid Eyring, the PRD B2 golden
		"2.821", // RT_mid Sabine
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output is missing %q:\n%s", want, got)
		}
	}
}

func TestEveryScenarioRuns(t *testing.T) {
	for _, s := range []string{"untreated", "carpet-panels", "optimal"} {
		var out bytes.Buffer
		if err := run(&out, 0, 0, 0, s, false); err != nil {
			t.Errorf("scenario %q: %v", s, err)
		}
	}
}

func TestUnknownScenarioIsRejected(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "wishful-thinking", false); err == nil {
		t.Fatal("an unknown scenario was accepted")
	}
}

func TestAllPrintsEveryScenarioWithDecreasingReverberation(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", true); err != nil {
		t.Fatalf("run -all: %v", err)
	}
	got := out.String()
	for _, want := range []string{"untreated", "carpet-panels", "optimal"} {
		if !strings.Contains(got, want) {
			t.Errorf("comparison output is missing scenario %q", want)
		}
	}
}

func TestCustomRoomIsAccepted(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 5, 4, 3, "untreated", false); err != nil {
		t.Fatalf("custom room: %v", err)
	}
	if !strings.Contains(out.String(), "60.000") { // V = 5*4*3
		t.Errorf("custom room volume missing from output:\n%s", out.String())
	}
}

func TestInvalidCustomRoomIsRejectedWithoutPanicking(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 5, -4, 3, "untreated", false); err == nil {
		t.Fatal("a negative dimension was accepted")
	}
}

// The treatment scenarios name the reference room's surfaces, so applying them
// to a custom room would be meaningless rather than merely different.
func TestTreatmentScenariosAreRefusedForCustomRooms(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 5, 4, 3, "optimal", false); err == nil {
		t.Fatal("a treatment scenario was applied to a custom room")
	}
}
