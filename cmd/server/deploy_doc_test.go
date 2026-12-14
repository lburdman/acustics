package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"testing"
)

const (
	deployDocPath = "../../docs/DEPLOY.md"
	serverSrcPath = "main.go"
)

type declaredFlag struct {
	name string
	def  string // the default as it should be written in the doc
}

// flagFuncs maps each registering function of package flag to the argument
// indexes of its name and of its default value. The *Var forms take the
// destination pointer first, so both indexes shift by one.
var flagFuncs = map[string]struct{ name, def int }{
	"String": {0, 1}, "Bool": {0, 1}, "Int": {0, 1}, "Int64": {0, 1},
	"Uint": {0, 1}, "Uint64": {0, 1}, "Float64": {0, 1}, "Duration": {0, 1},
	"StringVar": {1, 2}, "BoolVar": {1, 2}, "IntVar": {1, 2}, "Int64Var": {1, 2},
	"UintVar": {1, 2}, "Uint64Var": {1, 2}, "Float64Var": {1, 2},
	"DurationVar": {1, 2}, "TextVar": {1, 2},
}

// flagNonRegistering lists package-level flag identifiers known not to
// register a flag. Any other flag.X(...) call is reported as an error, so a
// registration form this test cannot interpret (flag.Var, flag.Func, ...)
// fails loudly instead of being silently skipped.
var flagNonRegistering = map[string]bool{
	"Parse": true, "Parsed": true, "Args": true, "NArg": true, "NFlag": true,
	"Arg": true, "PrintDefaults": true, "Usage": true, "Set": true,
	"Lookup": true, "Visit": true, "VisitAll": true,
}

// parseFlagDecls finds every flag registration in Go source. The default is
// returned unquoted for string literals and as the source text of the
// expression otherwise (for example `5 * time.Second`).
func parseFlagDecls(src string) ([]declaredFlag, []string) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", src, 0)
	if err != nil {
		return nil, []string{"parsing source: " + err.Error()}
	}
	text := func(e ast.Expr) string {
		return src[fset.Position(e.Pos()).Offset:fset.Position(e.End()).Offset]
	}

	var out []declaredFlag
	var errs []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "flag" {
			return true
		}
		fn := sel.Sel.Name
		if flagNonRegistering[fn] {
			return true
		}
		idx, known := flagFuncs[fn]
		if !known || len(call.Args) <= idx.def {
			errs = append(errs, fmt.Sprintf("cannot interpret flag.%s call %q; extend flagFuncs in deploy_doc_test.go", fn, text(call)))
			return true
		}
		nameLit, ok := call.Args[idx.name].(*ast.BasicLit)
		if !ok || nameLit.Kind != token.STRING {
			errs = append(errs, fmt.Sprintf("flag.%s name %q is not a string literal", fn, text(call.Args[idx.name])))
			return true
		}
		name, err := strconv.Unquote(nameLit.Value)
		if err != nil {
			errs = append(errs, fmt.Sprintf("flag.%s name %s: %v", fn, nameLit.Value, err))
			return true
		}
		def := text(call.Args[idx.def])
		if lit, ok := call.Args[idx.def].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				errs = append(errs, fmt.Sprintf("flag -%s default %s: %v", name, lit.Value, err))
				return true
			}
			def = s
		}
		out = append(out, declaredFlag{name: name, def: def})
		return true
	})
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

// The parser must handle non-literal defaults and *Var forms, and must reject
// registrations it cannot interpret rather than skip them.
func TestParseFlagDecls(t *testing.T) {
	src := `package main

import (
	"flag"
	"time"
)

var n int

func main() {
	_ = flag.String("addr", ":8080", "x")
	_ = flag.Duration("timeout", 5 * time.Second, "x")
	flag.IntVar(&n, "count", 3, "x")
	flag.Parse()
}`
	got, errs := parseFlagDecls(src)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := []declaredFlag{{"addr", ":8080"}, {"timeout", "5 * time.Second"}, {"count", "3"}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("flag %d: got %v, want %v", i, got[i], want[i])
		}
	}

	bad := "package main\nimport \"flag\"\nfunc main() { flag.Var(nil, \"v\", \"x\"); flag.String(name, \"\", \"x\") }"
	if _, errs := parseFlagDecls(bad); len(errs) != 2 {
		t.Errorf("want 2 errors for uninterpretable registrations, got %v", errs)
	}
}

// Adding a flag, or changing a default, without updating docs/DEPLOY.md fails
// here. Each flag needs a table row "| `-name` | `default` | ... |"; an empty
// default is written as `""`.
func TestDeployDocListsEveryFlagWithItsDefault(t *testing.T) {
	b, err := os.ReadFile(deployDocPath)
	if err != nil {
		t.Fatalf("reading %s: %v", deployDocPath, err)
	}
	doc := string(b)

	for _, f := range declaredFlags(t) {
		def := f.def
		if def == "" {
			def = `""`
		}
		row := regexp.MustCompile("(?m)^\\| `-" + regexp.QuoteMeta(f.name) + "` \\| `" + regexp.QuoteMeta(def) + "` \\|")
		if !row.MatchString(doc) {
			t.Errorf("docs/DEPLOY.md has no table row for flag -%s with default `%s`", f.name, def)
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
