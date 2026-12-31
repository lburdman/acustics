// Package material holds the absorption-coefficient catalog: for each material,
// one absorption coefficient alpha per octave band.
//
// The catalog is versioned and pinned (ADR 0004). v1 is PRD §7 verbatim — seven
// materials. v2 is the default: the same seven, coefficient for coefficient,
// plus 39 researched additions (ADR 0014). Both are embedded, so the core has no
// network or filesystem dependency at rest, and both are stored as JSON rather
// than as Go literals so the seeds and any external override travel the same
// decoding and validation path.
//
// Each material also carries a taxonomy — what kind of object it is, and which
// surface classes it may be assigned to — so a client can filter a catalog this
// size into something usable. Taxonomy is metadata: it enters no arithmetic, and
// adding it moved no coefficient (ADR 0019).
//
// A published alpha value is not editable in place. Changing one changes every
// RT60 golden derived from it, so it is a deliberate, versioned act — mint a new
// version, leave the old one embedded — rather than a tweak. Provenance for
// every coefficient is in docs/CATALOG_SOURCES.md.
package material

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"

	"github.com/mburdman/acustics/internal/octave"
)

// CatalogVersion is the pinned version of the default embedded catalog.
const CatalogVersion = "v2"

// CatalogVersionV1 is the original pinned catalog: the seven materials of PRD
// §7 and nothing else. It stays embedded and reachable through [CatalogV1] so a
// result recorded against v1 can still be reproduced exactly, and so the claim
// that v2 extends v1 without altering it is machine-checked rather than
// asserted (ADR 0014).
const CatalogVersionV1 = "v1"

//go:embed catalog_v2.json
var seedJSON []byte

//go:embed catalog_v1.json
var seedV1JSON []byte

// Material is one surface finish and its absorption per octave band, plus the
// taxonomy that says what kind of object it is and where it may go.
//
// Category and AppliesTo are metadata: they let a client filter the catalog, and
// they take no part in any RT60 arithmetic. See taxonomy.go and ADR 0019.
type Material struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Alpha     octave.Values `json:"alpha"`
	Category  Category      `json:"category"`
	AppliesTo AppliesTo     `json:"appliesTo"`
}

// Validate reports whether the material is physically usable.
//
// alpha is an absorption *fraction*: 0 reflects everything, 1 absorbs
// everything. 1.0 is admissible — it is what an open window is — but anything
// above it would mean a surface absorbing more energy than reaches it, which
// drives Eyring's logarithm towards a negative argument.
func (m Material) Validate() error {
	if m.ID == "" {
		return &ValidationError{Reason: "material id must not be empty"}
	}
	for _, b := range octave.Bands() {
		a := m.Alpha[b]
		if math.IsNaN(a) || math.IsInf(a, 0) {
			return &ValidationError{ID: m.ID, Reason: fmt.Sprintf("alpha at %s Hz is not a finite number", b)}
		}
		if a < 0 || a > 1 {
			return &ValidationError{ID: m.ID, Reason: fmt.Sprintf("alpha at %s Hz = %v, must be within [0, 1]", b, a)}
		}
	}
	// Taxonomy is required rather than defaulted, for the same reason a catalog
	// override must declare its own version: a silently supplied value is a
	// wrong label nobody was told about. An unclassified material would either
	// vanish from every filtered list or turn up under a heading it does not
	// belong to, and neither failure announces itself (ADR 0019).
	if !m.Category.Valid() {
		return &ValidationError{ID: m.ID, Reason: fmt.Sprintf("category %q must be one of %s", m.Category, categoryList)}
	}
	if !m.AppliesTo.Valid() {
		return &ValidationError{ID: m.ID, Reason: fmt.Sprintf("appliesTo %q must be one of %s", m.AppliesTo, appliesToList)}
	}
	return nil
}

// Set is a collection of materials addressable by id.
//
// A Set has reference-typed internals, so it is always obtained from [Catalog]
// or [LoadJSON] — both of which return an independent copy — and never shared
// between requests.
type Set struct {
	version string
	byID    map[string]Material
	order   []string // declaration order; see All
}

// Version returns the catalog version this set came from, or "" for a nil set.
//
// The nil case is guarded like its siblings below. A nil catalog is a caller
// bug, but the calculation path never panics (PRD 2.2), and Version sits on that
// path: stats.Compute reads it before anything else would have rejected the nil.
func (s *Set) Version() string {
	if s == nil {
		return ""
	}
	return s.version
}

// Get returns the material with the given id.
func (s *Set) Get(id string) (Material, bool) {
	if s == nil || s.byID == nil {
		return Material{}, false
	}
	m, ok := s.byID[id]
	return m, ok
}

// All returns every material in declaration order — the order of the PRD §7
// table, not alphabetical, so the two can be read side by side. Material is a
// value type whose only compound field is a fixed array, so the returned slice
// shares nothing with the catalog.
func (s *Set) All() []Material {
	if s == nil {
		return nil
	}
	out := make([]Material, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.byID[id])
	}
	return out
}

// IDs returns every material id in declaration order.
func (s *Set) IDs() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.order...)
}

// Upsert validates m and adds or replaces it. Replacing keeps the material's
// original position in the declaration order.
func (s *Set) Upsert(m Material) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if s.byID == nil {
		s.byID = map[string]Material{}
	}
	if _, exists := s.byID[m.ID]; !exists {
		s.order = append(s.order, m.ID)
	}
	s.byID[m.ID] = m
	return nil
}

func (s *Set) clone() *Set {
	out := &Set{
		version: s.version,
		byID:    make(map[string]Material, len(s.byID)),
		order:   append([]string(nil), s.order...),
	}
	for k, v := range s.byID {
		out.byID[k] = v
	}
	return out
}

// The catalogs are decoded once at init and never handed out directly.
var (
	seed   = mustParseSeed(seedJSON, CatalogVersion)
	seedV1 = mustParseSeed(seedV1JSON, CatalogVersionV1)
)

// Catalog returns an independent copy of the default pinned catalog (v2).
// Mutating the returned set cannot affect the seed or any other caller.
func Catalog() *Set { return seed.clone() }

// CatalogV1 returns an independent copy of the original seven-material catalog.
//
// It exists so an analysis recorded against v1 stays reproducible, and so a
// test can prove that v2 carries every v1 coefficient unchanged.
func CatalogV1() *Set { return seedV1.clone() }

// LoadJSON reads a catalog document and returns the seed catalog with that
// document applied on top: ids already present are overridden, new ids are
// added, and unmentioned seed materials survive.
//
// The document must declare its own version, and nothing but whitespace may
// follow it. A rejected document yields a nil set. The pinned seed is never
// modified; overrides live only in the returned set.
func LoadJSON(r io.Reader) (*Set, error) {
	return apply(seed.clone(), r, versionRequired)
}

// document is the on-disk catalog format, shared by the embedded seed and by
// external overrides.
type document struct {
	Version   string `json:"version"`
	Materials []struct {
		ID        string    `json:"id"`
		Name      string    `json:"name"`
		Alpha     []float64 `json:"alpha"`
		Category  Category  `json:"category"`
		AppliesTo AppliesTo `json:"appliesTo"`
	} `json:"materials"`
}

// versionPolicy says whether the document being applied has to name its own
// version. The two callers differ: an embedded seed is the version, so it is
// only read back and checked by [mustParseSeed], while an external override is
// applied on top of one and must replace it. Passing the policy explicitly keeps
// that distinction in the signature rather than resting on the fact that the
// seeds happen to declare a version.
type versionPolicy bool

const (
	versionFromDocument versionPolicy = false
	versionRequired     versionPolicy = true
)

// apply decodes a catalog document from r onto set.
func apply(set *Set, r io.Reader, policy versionPolicy) (*Set, error) {
	var doc document
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, &ValidationError{Reason: fmt.Sprintf("decoding catalog: %v", err)}
	}
	// Decode stops at the end of the first value, so without this a badly
	// concatenated file would be half applied and nobody told. dec.More is not
	// enough: it reports false for a stray '}' or ']'.
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		reason := "only whitespace may follow the catalog document, which must be a single JSON object"
		// A nil error means a second, well-formed value was there to decode.
		if err != nil {
			reason = fmt.Sprintf("%s: %v", reason, err)
		}
		return nil, &ValidationError{Reason: reason}
	}

	// An override that omits the version would inherit the seed's, and every
	// result computed from its coefficients would then be stamped v2 while being
	// unreproducible from v2 — which is the one thing the pinned version exists
	// to rule out (ADR 0004).
	if doc.Version == "" && policy == versionRequired {
		return nil, &ValidationError{
			Reason: `must declare a non-empty "version": results are stamped with it, ` +
				`and inheriting the pinned catalog's version would make them unreproducible`,
		}
	}
	if doc.Version != "" {
		set.version = doc.Version
	}

	declared := map[string]bool{}
	for i, entry := range doc.Materials {
		if declared[entry.ID] {
			return nil, &ValidationError{ID: entry.ID, Reason: "declared more than once in the same document"}
		}
		declared[entry.ID] = true

		// The band count is checked before the copy: a short array would
		// silently leave the remaining bands at zero, i.e. perfectly
		// reflective, which is a plausible-looking wrong answer.
		if n := len(entry.Alpha); n != octave.Count {
			return nil, &ValidationError{
				ID: entry.ID,
				Reason: fmt.Sprintf("material at index %d has %d alpha values, want exactly %d (bands 125..4k)",
					i, n, octave.Count),
			}
		}

		m := Material{ID: entry.ID, Name: entry.Name, Category: entry.Category, AppliesTo: entry.AppliesTo}
		copy(m.Alpha[:], entry.Alpha)
		if m.Name == "" {
			m.Name = m.ID
		}
		if err := set.Upsert(m); err != nil {
			return nil, err
		}
	}
	return set, nil
}

func mustParseSeed(raw []byte, wantVersion string) *Set {
	set, err := apply(&Set{}, bytes.NewReader(raw), versionFromDocument)
	if err != nil {
		// Unreachable in a working build: the seed is embedded from this
		// package's own source tree and is covered by its own test.
		panic(fmt.Sprintf("material: embedded seed catalog %q is invalid: %v", wantVersion, err))
	}
	if set.version != wantVersion {
		panic(fmt.Sprintf("material: embedded seed declares version %q, want %q", set.version, wantVersion))
	}
	return set
}

// ValidationError reports a rejected material or catalog document.
type ValidationError struct {
	ID     string
	Reason string
}

func (e *ValidationError) Error() string {
	if e.ID == "" {
		return "material catalog: " + e.Reason
	}
	return fmt.Sprintf("material %q: %s", e.ID, e.Reason)
}
