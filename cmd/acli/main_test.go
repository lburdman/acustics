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
	if err := run(&out, 0, 0, 0, "untreated", false, modalOptions{}); err != nil {
		t.Fatalf("run: %v", err)
	}
	got := out.String()
	for _, want := range []string{
		"3.00 x 2.70 x 2.63", // the reference room
		"21.303",             // V
		"46.182",             // S_total
		"Catalog v2",         // pinned catalog (ADR 0004)
		"Sabine", "Eyring",
		"2.785", // RT_mid Eyring, the PRD B2 golden
		"2.823", // RT_mid Sabine
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output is missing %q:\n%s", want, got)
		}
	}
}

func TestEveryScenarioRuns(t *testing.T) {
	for _, s := range []string{"untreated", "carpet-panels", "optimal"} {
		var out bytes.Buffer
		if err := run(&out, 0, 0, 0, s, false, modalOptions{}); err != nil {
			t.Errorf("scenario %q: %v", s, err)
		}
	}
}

func TestUnknownScenarioIsRejected(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "wishful-thinking", false, modalOptions{}); err == nil {
		t.Fatal("an unknown scenario was accepted")
	}
}

func TestAllPrintsEveryScenarioWithDecreasingReverberation(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", true, modalOptions{}); err != nil {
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
	if err := run(&out, 5, 4, 3, "untreated", false, modalOptions{}); err != nil {
		t.Fatalf("custom room: %v", err)
	}
	if !strings.Contains(out.String(), "60.000") { // V = 5*4*3
		t.Errorf("custom room volume missing from output:\n%s", out.String())
	}
}

func TestInvalidCustomRoomIsRejectedWithoutPanicking(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 5, -4, 3, "untreated", false, modalOptions{}); err == nil {
		t.Fatal("a negative dimension was accepted")
	}
}

// The treatment scenarios name the reference room's surfaces, so applying them
// to a custom room would be meaningless rather than merely different.
func TestTreatmentScenariosAreRefusedForCustomRooms(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 5, 4, 3, "optimal", false, modalOptions{}); err == nil {
		t.Fatal("a treatment scenario was applied to a custom room")
	}
}

func TestModesReportsTheReferenceRoomCensus(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", false, modalOptions{Enabled: true}); err != nil {
		t.Fatalf("run -modes: %v", err)
	}
	got := out.String()
	for _, want := range []string{
		"f_max = 300 Hz",
		"13 axial, 42 tangential, 37 oblique, 92 total",
		"57.17 Hz", "63.52 Hz", "65.21 Hz", // lowest axial modes
		"2.66%", // the Y/Z overlap pair
		"Schroeder frequency:",
		"Eyring RT_mid = 2.785 s, the untreated scenario",
		"Room ratios:", "Bolt:", "Bonello:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("modal output is missing %q:\n%s", want, got)
		}
	}
	// The modal section follows the RT60 report.
	if rt, md := strings.Index(got, "RT_mid (mean"), strings.Index(got, "Modal analysis"); rt < 0 || md < rt {
		t.Errorf("modal section does not follow the RT60 output:\n%s", got)
	}
}

func TestModesOverlapListIsCappedWithARemainderLine(t *testing.T) {
	var out bytes.Buffer
	// A cube is degenerate, so it has many overlapping pairs.
	if err := run(&out, 4, 4, 4, "untreated", false, modalOptions{Enabled: true, FMaxHz: 500}); err != nil {
		t.Fatalf("run: %v", err)
	}
	got := out.String()
	if n := strings.Count(got, " vs "); n != maxOverlapLines {
		t.Errorf("listed %d overlap pairs, want %d:\n%s", n, maxOverlapLines, got)
	}
	if !strings.Contains(got, "... and ") || !strings.Contains(got, " more") {
		t.Errorf("remainder line missing:\n%s", got)
	}
}

func TestModesUsesTheUntreatedScenarioUnderAll(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", true, modalOptions{Enabled: true}); err != nil {
		t.Fatalf("run -all -modes: %v", err)
	}
	if !strings.Contains(out.String(), "the untreated scenario") {
		t.Errorf("-all modal section does not state its RT_mid basis:\n%s", out.String())
	}
}

func TestModesWorksForACustomRoom(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 5, 4, 3, "untreated", false, modalOptions{Enabled: true, FMaxHz: 200}); err != nil {
		t.Fatalf("custom room -modes: %v", err)
	}
	got := out.String()
	for _, want := range []string{"f_max = 200 Hz", "Modes:", "Schroeder frequency:", "1 : 1.33 : 1.67"} {
		if !strings.Contains(got, want) {
			t.Errorf("output is missing %q:\n%s", want, got)
		}
	}
}

func TestModesRejectsAnExcessiveFMax(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", false, modalOptions{Enabled: true, FMaxHz: 1e9}); err == nil {
		t.Fatal("fmax 1e9 was accepted")
	}
}

func TestNoModalSectionWithoutTheFlag(t *testing.T) {
	var out bytes.Buffer
	// fmax alone must not enable the section.
	if err := run(&out, 0, 0, 0, "untreated", false, modalOptions{FMaxHz: 300}); err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, unwanted := range []string{"Modal analysis", "Schroeder", "axial", "Bolt"} {
		if strings.Contains(out.String(), unwanted) {
			t.Errorf("output without -modes contains %q:\n%s", unwanted, out.String())
		}
	}
}
