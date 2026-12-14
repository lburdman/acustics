package main

import (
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

// flagDecl matches a flag declaration such as
//
//	addr := flag.String("addr", ":8080", "listen address")
//
// capturing the flag name and its default literal.
var flagDecl = regexp.MustCompile(`flag\.\w+\(\s*"([^"]+)"\s*,\s*("(?:[^"\\]|\\.)*"|[^,\s]+)\s*,`)

type declaredFlag struct {
	name string
	def  string // the default as it should be written in the doc
}

func declaredFlags(t *testing.T) []declaredFlag {
	t.Helper()
	src, err := os.ReadFile(serverSrcPath)
	if err != nil {
		t.Fatalf("reading %s: %v", serverSrcPath, err)
	}

	var out []declaredFlag
	for _, m := range flagDecl.FindAllStringSubmatch(string(src), -1) {
		def := m[2]
		if strings.HasPrefix(def, `"`) {
			s, err := strconv.Unquote(def)
			if err != nil {
				t.Fatalf("flag -%s: unquoting default %s: %v", m[1], def, err)
			}
			def = s
		}
		out = append(out, declaredFlag{name: m[1], def: def})
	}
	if len(out) == 0 {
		t.Fatalf("found no flag declarations in %s; has the file's layout changed?", serverSrcPath)
	}
	return out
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
