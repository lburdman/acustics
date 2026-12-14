package api_test

import (
	"os"
	"regexp"
	"sort"
	"testing"

	"github.com/mburdman/acustics/internal/api"
)

const (
	apiDocPath    = "../../docs/API.md"
	errorsSrcPath = "errors.go"
)

var (
	// routeHeading matches a route section heading such as "### POST /api/analyze".
	routeHeading = regexp.MustCompile(`(?m)^### ([A-Z]+ /\S*)\s*$`)
	// codeConst matches an error-code constant such as CodeInternal = "INTERNAL".
	codeConst = regexp.MustCompile(`(?m)^\s*Code\w+\s*=\s*"([^"]+)"`)
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

func setOf(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

func missingFrom(want []string, have map[string]bool) []string {
	var out []string
	for _, s := range want {
		if !have[s] {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// Adding or removing a route without updating docs/API.md fails here.
func TestAPIDocListsExactlyTheRegisteredRoutes(t *testing.T) {
	doc := readFile(t, apiDocPath)

	var documented []string
	for _, m := range routeHeading.FindAllStringSubmatch(doc, -1) {
		documented = append(documented, m[1])
	}
	routes := api.Routes()
	if len(routes) == 0 {
		t.Fatal("api.Routes() is empty")
	}

	if undocumented := missingFrom(routes, setOf(documented)); len(undocumented) > 0 {
		t.Errorf("routes missing from docs/API.md (add a `### METHOD /path` section): %v", undocumented)
	}
	if stale := missingFrom(documented, setOf(routes)); len(stale) > 0 {
		t.Errorf("docs/API.md documents routes that are not registered: %v", stale)
	}
	if len(documented) != len(setOf(documented)) {
		t.Errorf("docs/API.md documents a route more than once: %v", documented)
	}
}

// Every Code* constant in errors.go must appear in the doc, in backticks.
func TestAPIDocListsEveryErrorCode(t *testing.T) {
	doc := readFile(t, apiDocPath)

	var codes []string
	for _, m := range codeConst.FindAllStringSubmatch(readFile(t, errorsSrcPath), -1) {
		codes = append(codes, m[1])
	}
	if len(codes) == 0 {
		t.Fatal("found no Code* constants in errors.go; has the file's layout changed?")
	}

	for _, code := range codes {
		row := regexp.MustCompile("(?m)^\\| `" + regexp.QuoteMeta(code) + "` \\|")
		if !row.MatchString(doc) {
			t.Errorf("error code %s has no row in the docs/API.md error table", code)
		}
	}
}
