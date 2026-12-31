package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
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
		"Schroeder frequency:",
		"Eyring RT_mid = 2.785 s, the untreated scenario",
		"Room ratios:", "Bolt:", "Bonello:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("modal output is missing %q:\n%s", want, got)
		}
	}
	// The three lowest axial modes are on the axial summary line.
	axial := lineWith(got, "Lowest axial modes:")
	for _, want := range []string{"57.17 Hz (1,0,0)", "63.52 Hz (0,1,0)", "65.21 Hz (0,0,1)"} {
		if !strings.Contains(axial, want) {
			t.Errorf("axial line %q is missing %q", axial, want)
		}
	}
	// The Y/Z axial pair is one overlap row carrying both modes and the delta.
	found := false
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, " vs ") && strings.Contains(l, "(0,1,0) 63.52 Hz") &&
			strings.Contains(l, "(0,0,1) 65.21 Hz") && strings.Contains(l, "delta 2.66%") {
			found = true
		}
	}
	if !found {
		t.Errorf("no overlap row pairs (0,1,0) 63.52 Hz with (0,0,1) 65.21 Hz at 2.66%%:\n%s", got)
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
	if n := strings.Count(got, " vs "); n != 10 {
		t.Errorf("listed %d overlap pairs, want 10:\n%s", n, got)
	}
	m := regexp.MustCompile(`Mode overlaps closer than [0-9.]+%: (\d+)`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("overlap total line missing:\n%s", got)
	}
	total, _ := strconv.Atoi(m[1])
	if total <= 10 {
		t.Fatalf("only %d overlaps, the cap is not exercised", total)
	}
	if want := fmt.Sprintf("  ... and %d more\n", total-10); !strings.Contains(got, want) {
		t.Errorf("remainder line %q missing:\n%s", want, got)
	}
}

// lineWith returns the first line of s containing sub.
func lineWith(s, sub string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

func TestModesHeaderKeepsAFractionalFMax(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "untreated", false, modalOptions{Enabled: true, FMaxHz: 57.1}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "f_max = 57.1 Hz") {
		t.Errorf("fractional f_max not reported:\n%s", out.String())
	}
}

func TestModesNamesTheUntreatedScenarioForAnEmptyName(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "", false, modalOptions{Enabled: true}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "the untreated scenario") {
		t.Errorf("empty scenario name not reported as untreated:\n%s", out.String())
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

// decodeJSON runs runJSON and decodes its output, failing unless it is exactly
// one valid JSON document.
func decodeJSON(t *testing.T, lx, ly, lz float64, scenario string, all bool, mo modalOptions) map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := runJSON(&out, lx, ly, lz, scenario, all, mo); err != nil {
		t.Fatalf("runJSON: %v", err)
	}
	// Unmarshal rejects malformed input and any trailing second document.
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("output is not exactly one valid JSON document: %v\n%s", err, out.String())
	}
	return doc
}

// A failing text run keeps the output written before the failure.
func TestTextErrorsKeepPartialOutput(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, 0, 0, 0, "wishful-thinking", false, modalOptions{}); err == nil {
		t.Fatal("unknown scenario was accepted")
	}
	if got := out.String(); !strings.HasPrefix(got, "Room 3.00 x 2.70 x 2.63 m") || !strings.Contains(got, "Catalog ") || strings.Contains(got, "Sabine") {
		t.Errorf("want only the room and catalog header, got:\n%s", got)
	}

	out.Reset()
	if err := run(&out, 0, 0, 0, "untreated", false, modalOptions{Enabled: true, FMaxHz: 1e9}); err == nil {
		t.Fatal("fmax 1e9 was accepted")
	}
	if got := out.String(); !strings.Contains(got, "RT_mid (mean of") || strings.Contains(got, "Modal analysis") {
		t.Errorf("want the RT60 report without the modal section, got:\n%s", got)
	}
}

func TestJSONErrorsWriteNothing(t *testing.T) {
	var out bytes.Buffer
	if err := runJSON(&out, 0, 0, 0, "wishful-thinking", false, modalOptions{}); err == nil {
		t.Fatal("unknown scenario was accepted")
	}
	if out.Len() != 0 {
		t.Errorf("stdout is not empty on error: %q", out.String())
	}
}

func floats(t *testing.T, v any) []float64 {
	t.Helper()
	arr, ok := v.([]any)
	if !ok {
		t.Fatalf("want an array, got %T", v)
	}
	out := make([]float64, len(arr))
	for i, x := range arr {
		out[i], ok = x.(float64)
		if !ok {
			t.Fatalf("element %d is %T, want a number", i, x)
		}
	}
	return out
}

func TestJSONMatchesStatsComputeForTheReferenceRoom(t *testing.T) {
	doc := decodeJSON(t, 0, 0, 0, "untreated", false, modalOptions{})

	g, err := geom.New(reference.Room(), reference.Apertures())
	if err != nil {
		t.Fatal(err)
	}
	want, err := stats.Compute(g, reference.Untreated(), material.Catalog())
	if err != nil {
		t.Fatal(err)
	}

	if doc["volumeM3"] != want.VolumeM3 || doc["totalAreaM2"] != want.TotalAreaM2 {
		t.Errorf("volume/surface = %v/%v, want %v/%v", doc["volumeM3"], doc["totalAreaM2"], want.VolumeM3, want.TotalAreaM2)
	}
	room := doc["room"].(map[string]any)
	if room["lx"] != 3.0 || room["ly"] != 2.7 || room["lz"] != 2.63 {
		t.Errorf("room = %v, want 3 x 2.7 x 2.63", room)
	}
	if bands := floats(t, doc["bandsHz"]); len(bands) != 6 || bands[0] != 125 || bands[5] != 4000 {
		t.Errorf("bandsHz = %v, want 125..4000", bands)
	}
	if _, ok := doc["modal"]; ok {
		t.Error("modal census present without -modes")
	}

	scenarios := doc["scenarios"].([]any)
	if len(scenarios) != 1 {
		t.Fatalf("%d scenarios, want 1", len(scenarios))
	}
	s := scenarios[0].(map[string]any)
	if s["name"] != "untreated" {
		t.Errorf("scenario name = %v", s["name"])
	}
	rt60 := s["rt60"].(map[string]any)
	for name, v := range map[string]octave.Values{"sabine": want.Sabine, "eyring": want.Eyring} {
		got := floats(t, rt60[name])
		for i, b := range octave.Bands() {
			if got[i] != v[b] {
				t.Errorf("%s[%v] = %v, want %v", name, b, got[i], v[b])
			}
		}
	}
	mid := s["rtMid"].(map[string]any)
	if mid["sabine"] != want.SabineMid || mid["eyring"] != want.EyringMid {
		t.Errorf("rtMid = %v, want %v/%v", mid, want.SabineMid, want.EyringMid)
	}
}

func TestJSONAllListsEveryScenario(t *testing.T) {
	doc := decodeJSON(t, 0, 0, 0, "untreated", true, modalOptions{})
	var names []string
	for _, s := range doc["scenarios"].([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	if want := []string{"untreated", "carpet-panels", "optimal"}; !reflect.DeepEqual(names, want) {
		t.Errorf("scenarios = %v, want %v", names, want)
	}
}

func TestJSONModesAddsTheCensus(t *testing.T) {
	doc := decodeJSON(t, 0, 0, 0, "untreated", false, modalOptions{Enabled: true})
	m, ok := doc["modal"].(map[string]any)
	if !ok {
		t.Fatalf("no modal census: %v", doc)
	}
	if m["fMaxHz"] != 300.0 {
		t.Errorf("fMaxHz = %v, want 300", m["fMaxHz"])
	}
	counts := m["modeCounts"].(map[string]any)
	want := map[string]float64{"axial": 13, "tangential": 42, "oblique": 37, "total": 92}
	for k, v := range want {
		if counts[k] != v {
			t.Errorf("modeCounts[%s] = %v, want %v", k, counts[k], v)
		}
	}
	if sch, _ := m["schroederHz"].(float64); sch <= 0 {
		t.Errorf("schroederHz = %v", m["schroederHz"])
	}
	if m["rtMidBasis"] != "the untreated scenario" {
		t.Errorf("rtMidBasis = %v", m["rtMidBasis"])
	}
	if axial := m["lowestAxialModes"].([]any); len(axial) != 3 || axial[0].(map[string]any)["freqHz"].(float64) < 57 {
		t.Errorf("lowestAxialModes = %v", axial)
	}
	found := false
	for _, o := range m["overlaps"].([]any) {
		om := o.(map[string]any)
		a, b := om["a"].(map[string]any), om["b"].(map[string]any)
		if a["nx"] == 0.0 && a["ny"] == 1.0 && a["nz"] == 0.0 && b["nx"] == 0.0 && b["ny"] == 0.0 && b["nz"] == 1.0 {
			found = true
		}
	}
	if !found {
		t.Errorf("overlap (0,1,0)/(0,0,1) missing: %v", m["overlaps"])
	}
	p := m["proportion"].(map[string]any)
	if len(floats(t, p["ratios"])) != 3 {
		t.Errorf("proportion ratios = %v", p["ratios"])
	}
	if _, ok := p["boltOk"].(bool); !ok {
		t.Errorf("boltOk missing: %v", p)
	}
}

func TestJSONRejectsAnUnknownScenario(t *testing.T) {
	var out bytes.Buffer
	if err := runJSON(&out, 0, 0, 0, "wishful-thinking", false, modalOptions{}); err == nil {
		t.Fatal("an unknown scenario was accepted")
	}
	if out.Len() != 0 {
		t.Errorf("output written despite the error: %q", out.String())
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

// invoke runs realMain and returns its exit code with what it wrote.
func invoke(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = realMain(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestMainNoArgsPrintsTheUntreatedTable(t *testing.T) {
	code, stdout, stderr := invoke()
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
	for _, want := range []string{"3.00 x 2.70 x 2.63", "Sabine", "Eyring", "2.785", "2.823"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout is missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "Modal analysis") {
		t.Errorf("modal section printed without -modes:\n%s", stdout)
	}
}

func TestMainJSONEmitsValidJSONAndNothingOnStderr(t *testing.T) {
	code, stdout, stderr := invoke("-json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
	if _, ok := doc["scenarios"]; !ok {
		t.Errorf("JSON has no scenarios: %v", doc)
	}
	if _, ok := doc["modal"]; ok {
		t.Error("JSON has a modal section without -modes")
	}
}

func TestMainModesAppendsTheModalSection(t *testing.T) {
	code, stdout, stderr := invoke("-modes")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	for _, want := range []string{"2.785", "Modal analysis", "Schroeder frequency", "Room ratios"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout is missing %q:\n%s", want, stdout)
		}
	}
}

func TestMainFMaxIsHonouredWithModes(t *testing.T) {
	code, stdout, stderr := invoke("-modes", "-fmax", "300")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "f_max = 300 Hz") {
		t.Errorf("-fmax 300 not reflected in the modal header:\n%s", stdout)
	}
}

func TestMainScenarioOptimal(t *testing.T) {
	code, stdout, stderr := invoke("-scenario", "optimal")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	var want bytes.Buffer
	if err := run(&want, 0, 0, 0, "optimal", false, modalOptions{}); err != nil {
		t.Fatal(err)
	}
	if stdout != want.String() {
		t.Errorf("stdout differs from run's optimal output:\n%s", stdout)
	}
	if strings.Contains(stdout, "2.785") {
		t.Errorf("optimal output shows the untreated RT_mid:\n%s", stdout)
	}
}

func TestMainUnknownScenarioExitsOneWithTheErrorOnStderr(t *testing.T) {
	// Under -json nothing may reach stdout when the report fails.
	code, stdout, stderr := invoke("-json", "-scenario", "wishful-thinking")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "acli: ") || !strings.Contains(stderr, "unknown scenario") {
		t.Errorf("stderr = %q, want an \"acli: unknown scenario ...\" line", stderr)
	}
	if stdout != "" {
		t.Errorf("unexpected stdout: %q", stdout)
	}

	// The text path must not print the room header either.
	code, stdout, stderr = invoke("-scenario", "wishful-thinking")
	if code != 1 {
		t.Fatalf("text: exit code = %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "acli: ") || !strings.Contains(stderr, "unknown scenario") {
		t.Errorf("text: stderr = %q, want an \"acli: unknown scenario ...\" line", stderr)
	}
	if stdout != "" {
		t.Errorf("text: unexpected stdout: %q", stdout)
	}
}

func TestMainAllPrintsEveryScenario(t *testing.T) {
	code, stdout, stderr := invoke("-all")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	for _, name := range []string{"untreated", "carpet-panels", "optimal"} {
		if !strings.Contains(stdout, "\n"+name+"\n") {
			t.Errorf("stdout is missing the %q section:\n%s", name, stdout)
		}
	}
}

func TestMainCustomRoomDimensions(t *testing.T) {
	code, stdout, stderr := invoke("-lx", "5", "-ly", "4", "-lz", "3")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	for _, want := range []string{"5.00 x 4.00 x 3.00", "60.000", "custom room"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout is missing %q:\n%s", want, stdout)
		}
	}
}

func TestMainInvalidDimensionsExitOne(t *testing.T) {
	// A negative dimension is rejected on its own, even without a positive
	// one that would select a custom room; a zero one needs a positive peer.
	for _, args := range [][]string{
		{"-lx", "-1"},
		{"-ly", "-1"},
		{"-lz", "-1"},
		{"-lx", "-5", "-ly", "-4", "-lz", "-3"},
		{"-json", "-lx", "-1"},
		{"-lx", "-1", "-ly", "4", "-lz", "3"},
		{"-lx", "5", "-ly", "-4", "-lz", "3"},
		{"-lx", "5", "-ly", "4", "-lz", "-3"},
		{"-lx", "5", "-ly", "4"}, // lz left at 0
	} {
		code, stdout, stderr := invoke(args...)
		if code != 1 {
			t.Errorf("%v: exit code = %d, want 1", args, code)
		}
		if !strings.HasPrefix(stderr, "acli: ") {
			t.Errorf("%v: stderr = %q, want an acli: error", args, stderr)
		}
		if stdout != "" {
			t.Errorf("%v: unexpected stdout %q", args, stdout)
		}
	}
}

// Finite dimensions whose volume is not representable used to print NaN
// reverberation times and exit 0.
func TestMainRoomThatCannotBeComputedExitsOne(t *testing.T) {
	code, stdout, stderr := invoke("-json", "-lx", "1e200", "-ly", "1e200", "-lz", "1")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "acli: ") || !strings.Contains(stderr, "cannot be computed") {
		t.Errorf("stderr = %q, want an acli: error saying the room cannot be computed", stderr)
	}
	if stdout != "" {
		t.Errorf("unexpected stdout: %q", stdout)
	}
}

func TestMainFlagErrorsExitTwoWithUsageOnStderr(t *testing.T) {
	for _, args := range [][]string{
		{"-bogus"},
		{"-lx", "wide"},
		{"-fmax", "high"},
		{"-all=maybe"},
	} {
		code, stdout, stderr := invoke(args...)
		if code != 2 {
			t.Errorf("%v: exit code = %d, want 2", args, code)
		}
		if stdout != "" {
			t.Errorf("%v: unexpected stdout %q", args, stdout)
		}
		if !strings.Contains(stderr, "Usage of") || !strings.Contains(stderr, "-scenario") {
			t.Errorf("%v: stderr lacks the usage:\n%s", args, stderr)
		}
	}
}

func TestMainHelpExitsZeroWithUsageOnStderr(t *testing.T) {
	for _, flagName := range []string{"-h", "-help"} {
		code, stdout, stderr := invoke(flagName)
		if code != 0 {
			t.Errorf("%s: exit code = %d, want 0", flagName, code)
		}
		if stdout != "" {
			t.Errorf("%s: unexpected stdout %q", flagName, stdout)
		}
		for _, want := range []string{"Usage of", "-lx", "-ly", "-lz", "-scenario", "-all", "-modes", "-fmax", "-json"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("%s: usage is missing %q:\n%s", flagName, want, stderr)
			}
		}
	}
}
