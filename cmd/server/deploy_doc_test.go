package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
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

// isFlagSetType reports whether e is flag.FlagSet or *flag.FlagSet.
func isFlagSetType(e ast.Expr) bool {
	if st, ok := e.(*ast.StarExpr); ok {
		e = st.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "flag" && sel.Sel.Name == "FlagSet"
}

// isFlagSetValue reports whether e evaluates to a flag set: flag.NewFlagSet(...),
// new(flag.FlagSet), a flag.FlagSet literal (optionally address-taken), or an
// identifier already known to be a flag set.
func isFlagSetValue(e ast.Expr, recv map[string]bool) bool {
	switch v := e.(type) {
	case *ast.ParenExpr:
		return isFlagSetValue(v.X, recv)
	case *ast.UnaryExpr:
		return v.Op == token.AND && isFlagSetValue(v.X, recv)
	case *ast.CompositeLit:
		return isFlagSetType(v.Type)
	case *ast.Ident:
		return recv[v.Name]
	case *ast.CallExpr:
		if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "new" && len(v.Args) == 1 {
			return isFlagSetType(v.Args[0])
		}
		if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "flag" && sel.Sel.Name == "NewFlagSet" {
				return true
			}
		}
	}
	return false
}

// flagReceivers returns the identifiers that denote a flag set in file: the
// package-level "flag", every variable, parameter or field of type
// flag.FlagSet, and every variable initialised from a flag set expression
// (including plain aliases, whatever the line layout), so a registration
// through a renamed receiver is still seen.
func flagReceivers(file *ast.File) map[string]bool {
	recv := map[string]bool{"flag": true}
	for changed := true; changed; {
		changed = false
		add := func(id *ast.Ident) {
			if id.Name != "_" && !recv[id.Name] {
				recv[id.Name] = true
				changed = true
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Field:
				if isFlagSetType(v.Type) {
					for _, id := range v.Names {
						add(id)
					}
				}
			case *ast.ValueSpec:
				for i, id := range v.Names {
					if (v.Type != nil && isFlagSetType(v.Type)) ||
						(i < len(v.Values) && isFlagSetValue(v.Values[i], recv)) {
						add(id)
					}
				}
			case *ast.AssignStmt:
				if len(v.Lhs) == len(v.Rhs) {
					for i, l := range v.Lhs {
						if id, ok := l.(*ast.Ident); ok && isFlagSetValue(v.Rhs[i], recv) {
							add(id)
						}
					}
				}
			}
			return true
		})
	}
	return recv
}

// receiverName returns the name of a method-call operand that denotes a flag
// set: a known identifier, or a selector (s.fs) whose field name is known.
func receiverName(x ast.Expr, recv map[string]bool) (string, bool) {
	switch v := x.(type) {
	case *ast.Ident:
		return v.Name, recv[v.Name]
	case *ast.SelectorExpr:
		return v.Sel.Name, recv[v.Sel.Name]
	}
	return "", false
}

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
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil, []string{fmt.Sprintf("parsing source: %v", err)}
	}
	recv := flagReceivers(file)
	var calls []*ast.SelectorExpr
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
				if _, ok := receiverName(sel.X, recv); ok {
					calls = append(calls, sel)
				}
			}
		}
		return true
	})
	for _, sel := range calls {
		recvName, _ := receiverName(sel.X, recv)
		fn := sel.Sel.Name
		if flagNonRegistering[fn] {
			continue
		}
		rest := src[fset.Position(sel.Sel.Pos()).Offset:]
		m := flagPlain.FindStringSubmatch(rest)
		if m == nil {
			m = flagVar.FindStringSubmatch(rest)
		}
		if m == nil {
			end := min(len(rest), 80)
			errs = append(errs, fmt.Sprintf("cannot interpret flag registration %q; extend the regexps in deploy_doc_test.go", recvName+"."+rest[:end]))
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

	bad := "package main\nfunc main() { fs := flag.NewFlagSet(\"x\", 0); flag.Var(nil, \"v\", \"x\"); flag.String(name, \"\", \"x\"); fs.Func(\"f\", \"x\", nil) }"
	if _, errs := parseFlagDecls(bad); len(errs) != 3 {
		t.Errorf("want 3 errors for uninterpretable registrations, got %v", errs)
	}

	// A registration through a renamed or aliased receiver must be seen too.
	alias := "package main\nfunc main() {\n\tfs := flag.NewFlagSet(\"x\", 0)\n\textra := fs\n\textra.Func(\"extra\", \"help\", nil)\n\t_ = extra.String(\"other\", \"d\", \"x\")\n}\nfunc reg(set *flag.FlagSet) { set.Int(\"n\", 1, \"x\"); set.Func(\"g\", \"x\", nil) }"
	got2, errs2 := parseFlagDecls(alias)
	if len(errs2) != 2 {
		t.Errorf("want 2 errors for Func via alias and typed param, got %v", errs2)
	}
	if len(got2) != 2 || got2[0].name != "other" || got2[1].name != "n" {
		t.Errorf("alias registrations not found: %v", got2)
	}

	// An alias and a registration on the same line, and other ways of
	// obtaining a flag set, must not hide a registration.
	oneLine := "package main\nfunc main() {\n\tfs := flag.NewFlagSet(\"x\", 0)\n\textra := fs; extra.Func(\"extra\", \"help\", nil)\n\tvar v = &flag.FlagSet{}; v.Var(nil, \"v\", \"x\")\n\tn := new(flag.FlagSet); n.Func(\"n\", \"x\", nil)\n}\ntype app struct{ set *flag.FlagSet }\nfunc (a app) reg() { a.set.Func(\"s\", \"x\", nil) }"
	if _, errs := parseFlagDecls(oneLine); len(errs) != 4 {
		t.Errorf("want 4 errors for same-line alias, literal, new and field receivers, got %v", errs)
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
