package golden

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Dir returns the absolute path of /testdata/golden.
//
// It is resolved from this source file's own location rather than from the
// working directory, because `go test` runs each package in its own directory
// and cmd/validate runs from wherever the operator happens to be. Anchoring to
// the source keeps one fixture set shared by every caller.
func Dir() string {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		// Reachable only if the binary was built without file-path information.
		return filepath.Join("testdata", "golden")
	}
	// .../internal/golden/fixture.go -> repo root -> testdata/golden
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(thisFile)))
	return filepath.Join(repoRoot, "testdata", "golden")
}

// Path returns the absolute path of the named fixture.
func Path(name string) string { return filepath.Join(Dir(), name) }

// ReadFile returns the raw bytes of the named fixture.
func ReadFile(name string) ([]byte, error) {
	b, err := os.ReadFile(Path(name))
	if err != nil {
		return nil, fmt.Errorf("golden fixture %q: %w", name, err)
	}
	return b, nil
}

// Unmarshal decodes the named fixture into v. Unknown fields are rejected: a
// fixture key that no longer matches the struct means the golden and the code
// have drifted apart, and that must surface as an error rather than as a
// silently zero-valued field.
func Unmarshal(name string, v any) error {
	b, err := ReadFile(name)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("golden fixture %q: %w", name, err)
	}
	return nil
}

// TB is the slice of *testing.T that [Load] needs.
//
// Taking an interface rather than *testing.T keeps the `testing` package out of
// this package's import graph. That matters because cmd/validate links against
// golden, and importing `testing` from a real binary registers test flags on
// the default flag set.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

// Load decodes the named fixture into v, failing the test on any error.
func Load(t TB, name string, v any) {
	t.Helper()
	if err := Unmarshal(name, v); err != nil {
		t.Fatalf("loading golden fixture: %v", err)
	}
}
