package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	deployDocPath = "../../docs/DEPLOY.md"
	serverSrcPath = "main.go"
)

type declaredFlag struct {
	name string
	def  string // as written in the doc: strconv.Quote for strings, source text otherwise
}

// flagCall finds every flag.X( call on the package-level set and every fs.X(
// call on a FlagSet named fs, which is how run registers its flags.
var flagCall = regexp.MustCompile(`\b(?:flag|fs)\.(\w+)\(`)

// flagNonRegistering lists package-level flag identifiers known not to
// register a flag. Any other flag.X(...) call must match flagPlain or flagVar,
// otherwise it is reported as an error, so a registration form this test
// cannot interpret (flag.Var, flag.Func, a non-literal name...) fails loudly
// instead of being silently skipped.
var flagNonRegistering = map[string]bool{
	"Parse": true, "Parsed": true, "Args": true, "NArg": true, "NFlag": true,
	"Arg": true, "PrintDefaults": true, "Usage": true, "Set": true,
	"Lookup": true, "Visit": true, "VisitAll": true,
	"NewFlagSet": true, "SetOutput": true, "Output": true, "Name": true,
}

const (
	flagNameRe = `"([^"\\]*)"`
	// A default is a string literal or a plain expression such as `3`,
	// `0.5` or `5 * time.Second`.
	flagDefRe = `("(?:[^"\\]|\\.)*"|[\w.]+(?:\s*[*+/-]\s*[\w.]+)*)`
	flagTypes = `(?:String|Bool|Int|Int64|Uint|Uint64|Float64|Duration)`
)

// flag.String("name", default, ...) and the like.
var flagPlain = regexp.MustCompile(`^` + flagTypes + `\(\s*` + flagNameRe + `\s*,\s*` + flagDefRe + `\s*,`)

// flag.StringVar(&dst, "name", default, ...) and the like.
var flagVar = regexp.MustCompile(`^` + flagTypes + `Var\(\s*[^,]+,\s*` + flagNameRe + `\s*,\s*` + flagDefRe + `\s*,`)

// parseFlagDecls finds every flag registration in Go source with regexps.
// String defaults are returned in strconv.Quote form, so that "" and "\"\""
// are distinguishable; other defaults are returned as their source text.
func parseFlagDecls(src string) ([]declaredFlag, []string) {
	var out []declaredFlag
	var errs []string
	for _, loc := range flagCall.FindAllStringSubmatchIndex(src, -1) {
		fn := src[loc[2]:loc[3]]
		if flagNonRegistering[fn] {
			continue
		}
		rest := src[loc[2]:]
		m := flagPlain.FindStringSubmatch(rest)
		if m == nil {
			m = flagVar.FindStringSubmatch(rest)
		}
		if m == nil {
			end := min(len(rest), 80)
			errs = append(errs, fmt.Sprintf("cannot interpret flag registration %q; extend the regexps in deploy_doc_test.go", "flag."+rest[:end]))
			continue
		}
		name, def := m[1], m[2]
		if strings.HasPrefix(def, `"`) {
			s, err := strconv.Unquote(def)
			if err != nil {
				errs = append(errs, fmt.Sprintf("flag -%s default %s: %v", name, def, err))
				continue
			}
			def = strconv.Quote(s)
		}
		out = append(out, declaredFlag{name: name, def: def})
	}
	return out, errs
}

func declaredFlags(t *testing.T) []declaredFlag {
	t.Helper()
	src, err := os.ReadFile(serverSrcPath)
	if err != nil {
		t.Fatalf("reading %s: %v", serverSrcPath, err)
	}
	out, errs := parseFlagDecls(string(src))
	for _, e := range errs {
		t.Errorf("%s: %s", serverSrcPath, e)
	}
	if len(out) == 0 {
		t.Fatalf("found no flag declarations in %s; has the file's layout changed?", serverSrcPath)
	}
	return out
}

// The parser must handle non-literal defaults, *Var forms and distinguish an
// empty string from a string of two quote characters, and must reject
// registrations it cannot interpret rather than skip them.
func TestParseFlagDecls(t *testing.T) {
	src := `package main

func main() {
	_ = flag.String("addr", ":8080", "x")
	_ = flag.Duration("timeout", 5 * time.Second, "x")
	flag.IntVar(&n, "count", 3, "x")
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	fs.SetOutput(w)
	_ = fs.Bool("flagset", true, "x")
	_ = flag.String("empty", "", "x")
	_ = flag.String("quotes", "\"\"", "x")
	flag.Parse()
}`
	got, errs := parseFlagDecls(src)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := []declaredFlag{
		{"addr", `":8080"`}, {"timeout", "5 * time.Second"}, {"count", "3"}, {"flagset", "true"},
		{"empty", `""`}, {"quotes", `"\"\""`},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("flag %d: got %v, want %v", i, got[i], want[i])
		}
	}

	bad := "package main\nfunc main() { flag.Var(nil, \"v\", \"x\"); flag.String(name, \"\", \"x\"); fs.Func(\"f\", \"x\", nil) }"
	if _, errs := parseFlagDecls(bad); len(errs) != 3 {
		t.Errorf("want 3 errors for uninterpretable registrations, got %v", errs)
	}
}

// Adding a flag, or changing a default, without updating docs/DEPLOY.md fails
// here. Each flag needs a table row "| `-name` | `default` | ... |"; string
// defaults are written as Go literals (`":8080"`, `""`).
func TestDeployDocListsEveryFlagWithItsDefault(t *testing.T) {
	b, err := os.ReadFile(deployDocPath)
	if err != nil {
		t.Fatalf("reading %s: %v", deployDocPath, err)
	}
	doc := string(b)

	for _, f := range declaredFlags(t) {
		row := regexp.MustCompile("(?m)^\\| `-" + regexp.QuoteMeta(f.name) + "` \\| `" + regexp.QuoteMeta(f.def) + "` \\|")
		if !row.MatchString(doc) {
			t.Errorf("docs/DEPLOY.md has no table row for flag -%s with default `%s`", f.name, f.def)
		}
	}
}

// The doc must not describe flags the server does not have.
func TestDeployDocDocumentsNoUnknownFlags(t *testing.T) {
	b, err := os.ReadFile(deployDocPath)
	if err != nil {
		t.Fatalf("reading %s: %v", deployDocPath, err)
	}

	declared := map[string]bool{}
	for _, f := range declaredFlags(t) {
		declared[f.name] = true
	}

	row := regexp.MustCompile("(?m)^\\| `-(\\w+)` \\|")
	for _, m := range row.FindAllStringSubmatch(string(b), -1) {
		if !declared[m[1]] {
			t.Errorf("docs/DEPLOY.md documents flag -%s, which cmd/server/main.go does not declare", m[1])
		}
	}
}
