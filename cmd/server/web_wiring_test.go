package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mburdman/acustics/internal/api"
)

// These tests statically guard the committed frontend in web/ against drift:
// asset references in index.html, JS import specifiers (relative and through
// the import map) and the /api paths the scripts call. They read files only:
// no browser, no Node, no network.

const webDirPath = "../../web"

var (
	htmlRefRe     = regexp.MustCompile(`(?is)\b(?:href|src)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	importMapRe   = regexp.MustCompile(`(?is)<script\b[^>]*\btype\s*=\s*["']importmap["'][^>]*>(.*?)</script>`)
	schemeRe      = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
	jsClauseRe    = `(?:\*\s*as\s+[\w$]+|[\w$]+|\{[^}]*\}|[\w$]+\s*,\s*(?:\{[^}]*\}|\*\s*as\s+[\w$]+))`
	jsImportRe    = regexp.MustCompile(`(?m)^[ \t]*import\s+(?:` + jsClauseRe + `\s+from\s+)?(?:'([^'\n]*)'|"([^"\n]*)")`)
	jsExportRe    = regexp.MustCompile(`(?m)^[ \t]*export\s+(?:\*(?:\s*as\s+[\w$]+)?|\{[^}]*\})\s+from\s+(?:'([^'\n]*)'|"([^"\n]*)")`)
	jsDynImportRe = regexp.MustCompile(`(?m)^[ \t]*(?:[^/\s][^\n]*[^\w$.])?import\s*\(`)
	jsAPILiteral  = regexp.MustCompile("['\"`](/(?:api/|healthz)[^'\"`]*)['\"`]")
)

// importMap is the parsed <script type="importmap"> imports table.
type importMap map[string]string

// parseImportMap extracts the import map from index.html source. It reports an
// error if there are several maps or the JSON is invalid; a page without one
// yields an empty map.
func parseImportMap(html string) (importMap, error) {
	ms := importMapRe.FindAllStringSubmatch(html, -1)
	if len(ms) == 0 {
		return importMap{}, nil
	}
	if len(ms) > 1 {
		return nil, fmt.Errorf("index.html has %d import maps; expected at most one", len(ms))
	}
	var doc struct {
		Imports map[string]string `json:"imports"`
	}
	if err := json.Unmarshal([]byte(ms[0][1]), &doc); err != nil {
		return nil, fmt.Errorf("import map is not valid JSON: %v", err)
	}
	if doc.Imports == nil {
		doc.Imports = map[string]string{}
	}
	return importMap(doc.Imports), nil
}

// fileExists reports whether p is an existing regular file.
func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// dirExists reports whether p is an existing directory.
func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// checkHTMLAssets verifies that every local href/src in html (served from
// webDir) and every import map target exists. It returns one problem per
// failure, in a deterministic order.
func checkHTMLAssets(html, webDir string) []string {
	var problems []string
	refs := 0
	for _, m := range htmlRefRe.FindAllStringSubmatch(html, -1) {
		ref := m[1] + m[2]
		if i := strings.IndexAny(ref, "#?"); i >= 0 {
			ref = ref[:i]
		}
		if ref == "" || schemeRe.MatchString(ref) || strings.HasPrefix(ref, "//") {
			// Same-page fragment, data:/http(s): URI or protocol-relative URL.
			continue
		}
		refs++
		target := filepath.Join(webDir, filepath.FromSlash(strings.TrimPrefix(ref, "/")))
		if !fileExists(target) {
			problems = append(problems, fmt.Sprintf("index.html references %q, which does not exist under web/", ref))
		}
	}
	if refs == 0 {
		problems = append(problems, "index.html has no local href/src references; the parser found nothing to check")
	}

	im, err := parseImportMap(html)
	if err != nil {
		return append(problems, err.Error())
	}
	keys := make([]string, 0, len(im))
	for k := range im {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		target := filepath.Join(webDir, filepath.FromSlash(im[k]))
		if strings.HasSuffix(k, "/") {
			if !strings.HasSuffix(im[k], "/") {
				problems = append(problems, fmt.Sprintf("import map key %q ends in '/' but target %q does not", k, im[k]))
			} else if !dirExists(target) {
				problems = append(problems, fmt.Sprintf("import map prefix %q maps to %q, which is not a directory under web/", k, im[k]))
			}
			continue
		}
		if !fileExists(target) {
			problems = append(problems, fmt.Sprintf("import map key %q maps to %q, which does not exist under web/", k, im[k]))
		}
	}
	return problems
}

// jsImportSpecifiers returns the static import/export-from specifiers of a
// module's source. Dynamic import() is rejected as unparseable rather than
// skipped.
func jsImportSpecifiers(src string) ([]string, error) {
	if jsDynImportRe.MatchString(src) {
		return nil, fmt.Errorf("dynamic import() found; this checker cannot resolve it, extend it or use a static import")
	}
	var specs []string
	for _, re := range []*regexp.Regexp{jsImportRe, jsExportRe} {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			specs = append(specs, m[1]+m[2])
		}
	}
	// Any remaining "from '...'" that the strict patterns missed means a
	// construct we do not understand.
	if n := len(regexp.MustCompile(`(?m)^[ \t]*(?:import|export)\b[^'"\n;]*?\bfrom\s*['"]`).FindAllString(src, -1)); n > len(specs) {
		return nil, fmt.Errorf("found %d import/export-from statements but could parse only %d; unsupported syntax", n, len(specs))
	}
	sort.Strings(specs)
	return specs, nil
}

// checkJSImports verifies that every static import specifier of the module
// named file (a path relative to webDir, slash-separated) with source src
// resolves: relative specifiers to an existing file next to the importer,
// bare ones through the import map to an existing file.
func checkJSImports(file, src, webDir string, im importMap) []string {
	specs, err := jsImportSpecifiers(src)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", file, err)}
	}
	var problems []string
	for _, spec := range specs {
		switch {
		case strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../"):
			target := filepath.Join(webDir, filepath.FromSlash(path.Join(path.Dir(file), spec)))
			if !fileExists(target) {
				problems = append(problems, fmt.Sprintf("%s: relative import %q does not resolve to a file", file, spec))
			}
		case strings.HasPrefix(spec, "/") || schemeRe.MatchString(spec):
			problems = append(problems, fmt.Sprintf("%s: import %q is absolute or a URL; unsupported by this checker", file, spec))
		default:
			mapped, ok := resolveBare(spec, im)
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: bare import %q is not covered by the import map", file, spec))
				continue
			}
			if !fileExists(filepath.Join(webDir, filepath.FromSlash(mapped))) {
				problems = append(problems, fmt.Sprintf("%s: bare import %q maps to %q, which does not exist under web/", file, spec, mapped))
			}
		}
	}
	return problems
}

// resolveBare maps a bare specifier through the import map: an exact key wins,
// otherwise the longest key ending in '/' that prefixes the specifier.
func resolveBare(spec string, im importMap) (string, bool) {
	if t, ok := im[spec]; ok {
		return t, true
	}
	best := ""
	for k := range im {
		if strings.HasSuffix(k, "/") && strings.HasPrefix(spec, k) && len(k) > len(best) {
			best = k
		}
	}
	if best == "" {
		return "", false
	}
	return im[best] + strings.TrimPrefix(spec, best), true
}

// jsAPIPaths returns the sorted, de-duplicated /api/... and /healthz paths
// that appear as string or template literals in src, with any query removed.
func jsAPIPaths(src string) ([]string, error) {
	seen := map[string]bool{}
	for _, m := range jsAPILiteral.FindAllStringSubmatch(src, -1) {
		p := m[1]
		if i := strings.Index(p, "?"); i >= 0 {
			p = p[:i]
		}
		if strings.Contains(p, "${") {
			return nil, fmt.Errorf("literal %q interpolates inside the path; cannot determine the route statically", m[1])
		}
		seen[p] = true
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// routeMethods maps each registered path to its methods, parsed from
// method-qualified patterns such as "POST /api/analyze".
func routeMethods(patterns []string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, p := range patterns {
		f := strings.Fields(p)
		if len(f) != 2 {
			return nil, fmt.Errorf("route pattern %q is not of the form \"METHOD /path\"", p)
		}
		out[f[1]] = append(out[f[1]], f[0])
	}
	return out, nil
}

// checkAPIPaths verifies that every path in used is registered.
func checkAPIPaths(file string, used []string, routes map[string][]string) []string {
	var problems []string
	for _, p := range used {
		if _, ok := routes[p]; !ok {
			problems = append(problems, fmt.Sprintf("%s: calls %q, which internal/api Routes() does not register", file, p))
		}
	}
	return problems
}

// webJSFiles lists web/js/*.js as slash-separated paths relative to webDir.
func webJSFiles(t *testing.T, webDir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(webDir, "js", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatalf("no JS files found under %s/js", webDir)
	}
	sort.Strings(matches)
	files := make([]string, len(matches))
	for i, m := range matches {
		files[i] = "js/" + filepath.Base(m)
	}
	return files
}

func readWebFile(t *testing.T, webDir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(webDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWebIndexAssetsExist(t *testing.T) {
	html := readWebFile(t, webDirPath, "index.html")
	for _, p := range checkHTMLAssets(html, webDirPath) {
		t.Error(p)
	}
	if !strings.Contains(html, `type="importmap"`) {
		t.Error("index.html has no import map; stage.js imports 'three'")
	}
}

func TestWebJSImportsResolve(t *testing.T) {
	im, err := parseImportMap(readWebFile(t, webDirPath, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, f := range webJSFiles(t, webDirPath) {
		src := readWebFile(t, webDirPath, f)
		if specs, err := jsImportSpecifiers(src); err == nil {
			total += len(specs)
		}
		for _, p := range checkJSImports(f, src, webDirPath, im) {
			t.Error(p)
		}
	}
	if total == 0 {
		t.Error("found no import specifiers in web/js; the parser is not seeing the sources")
	}
}

func TestWebAPIPathsAreRegistered(t *testing.T) {
	routes, err := routeMethods(api.Routes())
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]bool{}
	for _, f := range webJSFiles(t, webDirPath) {
		used, err := jsAPIPaths(readWebFile(t, webDirPath, f))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		for _, p := range used {
			all[p] = true
		}
		for _, p := range checkAPIPaths(f, used, routes) {
			t.Error(p)
		}
	}
	if len(all) == 0 {
		t.Error("found no /api paths in web/js; the parser is not seeing the sources")
	}
	for _, want := range []struct{ method, path string }{
		{"POST", "/api/analyze"},
		{"GET", "/api/materials"},
		{"GET", "/api/mode-field"},
	} {
		if !all[want.path] {
			t.Errorf("web/js no longer calls %s", want.path)
		}
		found := false
		for _, m := range routes[want.path] {
			found = found || m == want.method
		}
		if !found {
			t.Errorf("%s is registered as %v, api.js uses %s", want.path, routes[want.path], want.method)
		}
	}
}

// --- negative tests: the helpers must report broken wiring ---

func containsProblem(problems []string, sub string) bool {
	for _, p := range problems {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

func TestCheckHTMLAssetsReportsProblems(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"style.css", "vendor/three.js"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "vendor", "addons"), 0o755); err != nil {
		t.Fatal(err)
	}

	good := `<link rel="stylesheet" href="style.css"><a href="#x">x</a>
<link rel="icon" href="data:image/svg+xml,%3Csvg%3E"><script src="https://example.com/a.js"></script>
<script type="importmap">{"imports":{"three":"./vendor/three.js","three/addons/":"./vendor/addons/"}}</script>`
	if p := checkHTMLAssets(good, dir); len(p) != 0 {
		t.Fatalf("valid page reported problems: %v", p)
	}

	cases := []struct {
		name, html, want string
	}{
		{"missing stylesheet", `<link rel="stylesheet" href="gone.css">`, `"gone.css"`},
		{"missing script", `<link href="style.css"><script type="module" src="js/missing.js"></script>`, `"js/missing.js"`},
		{"missing preload", `<link href="style.css"><link rel="preload" href='fonts/x.woff2?v=1'>`, `"fonts/x.woff2"`},
		{"importmap file missing", `<link href="style.css"><script type="importmap">{"imports":{"three":"./vendor/nope.js"}}</script>`, `"three"`},
		{"importmap dir missing", `<link href="style.css"><script type="importmap">{"imports":{"x/":"./vendor/nodir/"}}</script>`, `"x/"`},
		{"importmap bad json", `<link href="style.css"><script type="importmap">{oops</script>`, "not valid JSON"},
		{"nothing to check", `<p>hi</p>`, "no local href/src"},
	}
	for _, c := range cases {
		if p := checkHTMLAssets(c.html, dir); !containsProblem(p, c.want) {
			t.Errorf("%s: problems %v do not mention %s", c.name, p, c.want)
		}
	}
}

func TestCheckJSImportsReportsProblems(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"js/a.js", "js/b.js", "vendor/three.js", "vendor/addons/Orbit.js"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	im := importMap{"three": "./vendor/three.js", "three/addons/": "./vendor/addons/"}

	good := `import * as T from 'three';
import { O } from "three/addons/Orbit.js";
import def, { x } from './b.js';
import {
  a,
  b,
} from './b.js';
import './a.js';
export { y } from "./a.js";
export * from './b.js';
// import nothing from './not-code.js';
export const z = 'from ./nowhere.js';
`
	if p := checkJSImports("js/a.js", good, dir, im); len(p) != 0 {
		t.Fatalf("valid module reported problems: %v", p)
	}

	cases := []struct {
		name, src, want string
	}{
		{"missing relative", "import { a } from './gone.js';", `"./gone.js"`},
		{"missing relative multi-line", "import {\n a,\n b\n} from '../js/gone.js';", `"../js/gone.js"`},
		{"missing re-export", "export * from './gone.js';", `"./gone.js"`},
		{"unmapped bare", "import x from 'lodash';", `"lodash"`},
		{"unmapped bare prefix", "import x from 'other/addons/x.js';", `"other/addons/x.js"`},
		{"bare maps to missing file", "import x from 'three/addons/Gone.js';", `"three/addons/Gone.js"`},
		{"absolute", "import x from '/js/a.js';", "absolute or a URL"},
		{"dynamic import", "const m = await import('./a.js');", "dynamic import"},
		{"unparseable", "import x, y from './a.js';", "unsupported syntax"},
	}
	for _, c := range cases {
		if p := checkJSImports("js/a.js", c.src, dir, im); !containsProblem(p, c.want) {
			t.Errorf("%s: problems %v do not mention %s", c.name, p, c.want)
		}
	}
}

func TestCheckAPIPathsReportsUnknownPath(t *testing.T) {
	routes, err := routeMethods([]string{"POST /api/analyze", "GET /healthz"})
	if err != nil {
		t.Fatal(err)
	}
	src := "request('/api/analyze');\nrequest(`/api/unknown?${q}`);\nfetch(\"/healthz\");\n// see /api/commented\n"
	used, err := jsAPIPaths(src)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(used, ","), "/api/analyze,/api/unknown,/healthz"; got != want {
		t.Fatalf("jsAPIPaths = %s, want %s", got, want)
	}
	p := checkAPIPaths("js/x.js", used, routes)
	if len(p) != 1 || !containsProblem(p, `"/api/unknown"`) {
		t.Errorf("problems = %v, want exactly one about /api/unknown", p)
	}
	if _, err := jsAPIPaths("request(`/api/items/${id}`);"); err == nil {
		t.Error("interpolated path was accepted; want an error")
	}
	if _, err := routeMethods([]string{"/api/nomethod"}); err == nil {
		t.Error("unqualified route pattern was accepted; want an error")
	}
}
