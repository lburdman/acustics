package golden

import "github.com/mburdman/acustics/internal/octave"

// The shapes of the JSON fixtures under /testdata/golden.
//
// They live here, once, because both the test suite and cmd/validate decode the
// same files. [Unmarshal] rejects unknown fields, so a partial struct fails
// loudly rather than silently reading zeros — which means these definitions have
// to be complete, and sharing them is the only way to keep two copies from
// drifting into two different ideas of what a fixture contains.

// RT60Fixture is one scenario's expected reverberation times.
type RT60Fixture struct {
	Scenario       string        `json:"scenario"`
	Note           string        `json:"note"`
	CatalogVersion string        `json:"catalogVersion"`
	Eyring         octave.Values `json:"eyringRT60"`
	Sabine         octave.Values `json:"sabineRT60"`
	EyringMid      float64       `json:"eyringRTMid"`
	SabineMid      float64       `json:"sabineRTMid"`
	TolerancePct   float64       `json:"tolerancePct"`
}

// CompareRow is one row of a stored comparison table.
type CompareRow struct {
	Scenario  string        `json:"scenario"`
	Eyring    octave.Values `json:"eyringRT60"`
	Sabine    octave.Values `json:"sabineRT60"`
	EyringMid float64       `json:"eyringRTMid"`
	SabineMid float64       `json:"sabineRTMid"`
}

// CompareFixture is an expected multi-scenario comparison table.
type CompareFixture struct {
	Note           string       `json:"note"`
	CatalogVersion string       `json:"catalogVersion"`
	TolerancePct   float64      `json:"tolerancePct"`
	Rows           []CompareRow `json:"rows"`
}

// ModeFixture is one expected eigenmode.
type ModeFixture struct {
	NX     int     `json:"nx"`
	NY     int     `json:"ny"`
	NZ     int     `json:"nz"`
	FreqHz float64 `json:"freqHz"`
	Type   string  `json:"type"`
}

// ModalFixture is the expected modal analysis of a room.
type ModalFixture struct {
	Note            string        `json:"note"`
	SpeedOfSound    float64       `json:"speedOfSoundMps"`
	FMaxHz          float64       `json:"fMaxHz"`
	TotalModes      int           `json:"totalModes"`
	AxialModes      int           `json:"axialModes"`
	TangentialModes int           `json:"tangentialModes"`
	ObliqueModes    int           `json:"obliqueModes"`
	FirstModes      []ModeFixture `json:"firstModes"`
	ToleranceHz     float64       `json:"toleranceHz"`

	// ExpectedOverlap is the mode pair the PRD requires to be flagged.
	ExpectedOverlap struct {
		AFreqHz  float64 `json:"aFreqHz"`
		BFreqHz  float64 `json:"bFreqHz"`
		DeltaPct float64 `json:"deltaPct"`
	} `json:"expectedOverlap"`

	Schroeder []struct {
		RTMid  float64 `json:"rtMid"`
		FreqHz float64 `json:"freqHz"`
	} `json:"schroeder"`
}
