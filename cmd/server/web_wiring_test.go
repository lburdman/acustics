package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mburdman/acustics/internal/api"
)

// These tests statically guard the committed frontend in web/ against drift:
// asset references in index.html, JS import specifiers (relative and through
// the import map) and the /api paths the scripts call. They read files only:
// no browser, no Node, no network.

const webDirPath = "../../web"

var (
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)
	// A start tag; quoted attribute values may contain '>'.
	htmlTagRe = regexp.MustCompile(`(?s)<([a-zA-Z][a-zA-Z0-9-]*)((?:"[^"]*"|'[^']*'|[^'">])*)>`)
	// One attribute: a name, optionally '=' and a double-quoted, single-quoted
	// or unquoted value.
	htmlAttrRe = regexp.MustCompile(`([^\s"'<>/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)
	schemeRe   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// htmlTag is a start tag with its lower-cased attribute names (first
// occurrence wins, as in browsers) and, for script/style, the raw text body.
type htmlTag struct {
	name  string
	attrs map[string]string
	body  string
}

// htmlTags returns the live start tags of html: comments are removed and the
// contents of script/style elements are not parsed as markup.
func htmlTags(html string) []htmlTag {
	html = htmlCommentRe.ReplaceAllString(html, "")
	var tags []htmlTag
	for pos := 0; pos < len(html); {
		m := htmlTagRe.FindStringSubmatchIndex(html[pos:])
		if m == nil {
			break
		}
		t := htmlTag{name: strings.ToLower(html[pos+m[2] : pos+m[3]]), attrs: map[string]string{}}
		for _, a := range htmlAttrRe.FindAllStringSubmatch(html[pos+m[4]:pos+m[5]], -1) {
			k := strings.ToLower(a[1])
			if _, dup := t.attrs[k]; !dup {
				t.attrs[k] = a[2] + a[3] + a[4]
			}
		}
		pos += m[1]
		if t.name == "script" || t.name == "style" {
			end := strings.Index(strings.ToLower(html[pos:]), "</"+t.name)
			if end < 0 {
				end = len(html) - pos
			}
			t.body = html[pos : pos+end]
			pos += end
		}
		tags = append(tags, t)
	}
	return tags
}

// importMap is the parsed <script type="importmap"> imports table.
type importMap map[string]string

// parseImportMap extracts the import map from index.html source. It reports an
// error if there are several maps or the JSON is invalid; a page without one
// yields an empty map.
func parseImportMap(html string) (importMap, error) {
	var bodies []string
	for _, t := range htmlTags(html) {
		if t.name == "script" && strings.EqualFold(strings.TrimSpace(t.attrs["type"]), "importmap") {
			bodies = append(bodies, t.body)
		}
	}
	if len(bodies) == 0 {
		return importMap{}, nil
	}
	if len(bodies) > 1 {
		return nil, fmt.Errorf("index.html has %d import maps; expected at most one", len(bodies))
	}
	var doc struct {
		Imports map[string]string `json:"imports"`
	}
	if err := json.Unmarshal([]byte(bodies[0]), &doc); err != nil {
		return nil, fmt.Errorf("import map is not valid JSON: %v", err)
	}
	if doc.Imports == nil {
		doc.Imports = map[string]string{}
	}
	return importMap(doc.Imports), nil
}

// checkWebTarget resolves ref, a URL path relative to baseDir (slash-separated,
// itself relative to webDir; a leading '/' means the web root), and verifies it
// stays inside webDir and is an existing file (or directory if wantDir). It
// returns "" when fine, else a short reason.
func checkWebTarget(webDir, baseDir, ref string, wantDir bool) string {
	var rel string
	if strings.HasPrefix(ref, "/") {
		rel = path.Clean(strings.TrimLeft(ref, "/"))
	} else {
		rel = path.Join(baseDir, ref)
	}
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "escapes the web/ directory"
	}
	target := filepath.Join(webDir, filepath.FromSlash(rel))
	st, err := os.Stat(target)
	if err != nil {
		return "does not exist under web/"
	}
	if wantDir && !st.IsDir() {
		return "is not a directory"
	}
	if !wantDir && !st.Mode().IsRegular() {
		return "is not a regular file"
	}
	// Guard against symlinks leading out of web/.
	root, err1 := filepath.EvalSymlinks(webDir)
	real, err2 := filepath.EvalSymlinks(target)
	if err1 != nil || err2 != nil {
		return "cannot be resolved on disk"
	}
	if r, err := filepath.Rel(root, real); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "escapes the web/ directory through a symlink"
	}
	return ""
}

func isRemote(ref string) bool {
	return schemeRe.MatchString(ref) || strings.HasPrefix(ref, "//")
}

// checkHTMLAssets verifies that every local href/src in html (served from
// webDir) and every import map target exists inside webDir. It returns one
// problem per failure, in a deterministic order.
func checkHTMLAssets(html, webDir string) []string {
	var problems []string
	refs := 0
	for _, t := range htmlTags(html) {
		for _, attr := range []string{"href", "src"} {
			ref, ok := t.attrs[attr]
			if !ok {
				continue
			}
			ref = strings.TrimSpace(ref)
			if i := strings.IndexAny(ref, "#?"); i >= 0 {
				ref = ref[:i]
			}
			if ref == "" || isRemote(ref) {
				// Same-page fragment, data:/http(s): URI or protocol-relative URL.
				continue
			}
			refs++
			if why := checkWebTarget(webDir, "", ref, false); why != "" {
				problems = append(problems, fmt.Sprintf("index.html <%s %s=%q> %s", t.name, attr, ref, why))
			}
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
		target := im[k]
		if isRemote(target) {
			problems = append(problems, fmt.Sprintf("import map key %q maps to remote %q; unsupported by this checker", k, target))
			continue
		}
		if strings.HasSuffix(k, "/") {
			if !strings.HasSuffix(target, "/") {
				problems = append(problems, fmt.Sprintf("import map key %q ends in '/' but target %q does not", k, target))
			} else if why := checkWebTarget(webDir, "", target, true); why != "" {
				problems = append(problems, fmt.Sprintf("import map prefix %q maps to %q, which %s", k, target, why))
			}
			continue
		}
		if why := checkWebTarget(webDir, "", target, false); why != "" {
			problems = append(problems, fmt.Sprintf("import map key %q maps to %q, which %s", k, target, why))
		}
	}
	return problems
}

// --- a small JavaScript lexer ---

type jsKind int

const (
	jsIdent    jsKind = iota // identifiers, keywords and numbers
	jsPunct                  // single-character punctuation
	jsString                 // 'x' or "x"; val is the decoded value
	jsTemplate               // `x`; val is the decoded text before the first ${
	jsRegex
)

type jsToken struct {
	kind   jsKind
	val    string
	interp bool // template with at least one ${...}
}

type jsLexer struct {
	src  string
	pos  int
	toks []jsToken
}

// regexPrecedingWords are identifiers after which '/' starts a regex literal.
var regexPrecedingWords = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true,
	"new": true, "delete": true, "void": true, "throw": true, "case": true,
	"do": true, "else": true, "yield": true, "await": true,
}

// lexJS tokenizes src, skipping comments and decoding string escapes. Template
// literal substitutions are tokenized in place so strings inside them are seen.
func lexJS(src string) ([]jsToken, error) {
	l := &jsLexer{src: src}
	if err := l.lex(false); err != nil {
		return nil, err
	}
	return l.toks, nil
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func (l *jsLexer) regexAllowed() bool {
	if len(l.toks) == 0 {
		return true
	}
	p := l.toks[len(l.toks)-1]
	switch p.kind {
	case jsIdent:
		return regexPrecedingWords[p.val]
	case jsPunct:
		// After a postfix ++/-- (operator following a value) '/' divides.
		if n := len(l.toks); (p.val == "+" || p.val == "-") && n >= 3 && l.toks[n-2].val == p.val && l.toks[n-2].kind == jsPunct && l.valueEnds(n-3) {
			return false
		}
		return p.val != ")" && p.val != "]" && p.val != "}"
	}
	return false
}

// valueEnds reports whether token i can end an expression (so a following
// operator is binary or postfix).
func (l *jsLexer) valueEnds(i int) bool {
	t := l.toks[i]
	switch t.kind {
	case jsIdent:
		return !regexPrecedingWords[t.val]
	case jsPunct:
		return t.val == ")" || t.val == "]" || t.val == "}"
	}
	return true
}

// lex consumes tokens; with inTemplate it stops after the '}' closing a ${.
func (l *jsLexer) lex(inTemplate bool) error {
	depth := 0
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			l.pos++
		case c == '/' && strings.HasPrefix(l.src[l.pos:], "//"):
			for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '\r' {
				l.pos++
			}
		case c == '/' && strings.HasPrefix(l.src[l.pos:], "/*"):
			end := strings.Index(l.src[l.pos+2:], "*/")
			if end < 0 {
				return fmt.Errorf("unterminated /* comment")
			}
			l.pos += end + 4
		case c == '\'' || c == '"':
			v, err := l.readString(c)
			if err != nil {
				return err
			}
			l.toks = append(l.toks, jsToken{kind: jsString, val: v})
		case c == '`':
			if err := l.readTemplate(); err != nil {
				return err
			}
		case c == '/' && l.regexAllowed():
			if err := l.skipRegex(); err != nil {
				return err
			}
			l.toks = append(l.toks, jsToken{kind: jsRegex})
		case isIdentByte(c):
			start := l.pos
			for l.pos < len(l.src) && isIdentByte(l.src[l.pos]) {
				l.pos++
			}
			l.toks = append(l.toks, jsToken{kind: jsIdent, val: l.src[start:l.pos]})
		default:
			if inTemplate {
				if c == '{' {
					depth++
				} else if c == '}' {
					if depth == 0 {
						l.pos++
						return nil
					}
					depth--
				}
			}
			l.toks = append(l.toks, jsToken{kind: jsPunct, val: string(c)})
			l.pos++
		}
	}
	if inTemplate {
		return fmt.Errorf("unterminated ${ in template literal")
	}
	return nil
}

// readEscape decodes the escape sequence whose backslash is at l.pos.
func (l *jsLexer) readEscape() (string, error) {
	s := l.src
	l.pos++ // backslash
	if l.pos >= len(s) {
		return "", fmt.Errorf("source ends inside an escape sequence")
	}
	c := s[l.pos]
	l.pos++
	switch c {
	case 'n':
		return "\n", nil
	case 'r':
		return "\r", nil
	case 't':
		return "\t", nil
	case 'b':
		return "\b", nil
	case 'f':
		return "\f", nil
	case 'v':
		return "\v", nil
	case '\n':
		return "", nil
	case '\r':
		if l.pos < len(s) && s[l.pos] == '\n' {
			l.pos++
		}
		return "", nil
	case '0':
		if l.pos >= len(s) || s[l.pos] < '0' || s[l.pos] > '9' {
			return "\x00", nil
		}
		return "", fmt.Errorf("octal escape sequences are not supported")
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return "", fmt.Errorf("octal escape sequences are not supported")
	case 'x':
		if l.pos+2 > len(s) {
			return "", fmt.Errorf("malformed \\x escape")
		}
		n, err := strconv.ParseUint(s[l.pos:l.pos+2], 16, 8)
		if err != nil {
			return "", fmt.Errorf("malformed \\x escape")
		}
		l.pos += 2
		return string(rune(n)), nil
	case 'u':
		var hex string
		if l.pos < len(s) && s[l.pos] == '{' {
			end := strings.IndexByte(s[l.pos:], '}')
			if end < 0 {
				return "", fmt.Errorf("malformed \\u{ escape")
			}
			hex = s[l.pos+1 : l.pos+end]
			l.pos += end + 1
		} else {
			if l.pos+4 > len(s) {
				return "", fmt.Errorf("malformed \\u escape")
			}
			hex = s[l.pos : l.pos+4]
			l.pos += 4
		}
		n, err := strconv.ParseUint(hex, 16, 32)
		if err != nil || n > utf8.MaxRune {
			return "", fmt.Errorf("malformed unicode escape")
		}
		return string(rune(n)), nil
	}
	// Any other escaped character stands for itself (including multi-byte).
	l.pos--
	r, size := utf8.DecodeRuneInString(s[l.pos:])
	l.pos += size
	return string(r), nil
}

func (l *jsLexer) readString(quote byte) (string, error) {
	l.pos++
	var b strings.Builder
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch c {
		case quote:
			l.pos++
			return b.String(), nil
		case '\\':
			v, err := l.readEscape()
			if err != nil {
				return "", err
			}
			b.WriteString(v)
		case '\n', '\r':
			return "", fmt.Errorf("unterminated string literal")
		default:
			b.WriteByte(c)
			l.pos++
		}
	}
	return "", fmt.Errorf("unterminated string literal")
}

func (l *jsLexer) readTemplate() error {
	l.pos++
	var head strings.Builder
	interp := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '`':
			l.pos++
			l.toks = append(l.toks, jsToken{kind: jsTemplate, val: head.String(), interp: interp})
			return nil
		case c == '\\':
			v, err := l.readEscape()
			if err != nil {
				return err
			}
			if !interp {
				head.WriteString(v)
			}
		case c == '$' && strings.HasPrefix(l.src[l.pos:], "${"):
			l.pos += 2
			interp = true
			if err := l.lex(true); err != nil {
				return err
			}
		default:
			if !interp {
				head.WriteByte(c)
			}
			l.pos++
		}
	}
	return fmt.Errorf("unterminated template literal")
}

func (l *jsLexer) skipRegex() error {
	l.pos++
	inClass := false
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; {
		case c == '\\':
			l.pos += 2
			continue
		case c == '\n' || c == '\r':
			return fmt.Errorf("unterminated regular expression literal")
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			l.pos++
			for l.pos < len(l.src) && isIdentByte(l.src[l.pos]) {
				l.pos++ // flags
			}
			return nil
		}
		l.pos++
	}
	return fmt.Errorf("unterminated regular expression literal")
}

// jsImportSpecifiers returns the static import/export-from specifiers of a
// module's source, in source order. Every import or re-export declaration must
// parse; dynamic import() and anything else not understood is an error.
func jsImportSpecifiers(src string) ([]string, error) {
	toks, err := lexJS(src)
	if err != nil {
		return nil, fmt.Errorf("cannot tokenize: %v", err)
	}
	isP := func(i int, v string) bool { return i < len(toks) && toks[i].kind == jsPunct && toks[i].val == v }
	isW := func(i int, v string) bool { return i < len(toks) && toks[i].kind == jsIdent && toks[i].val == v }
	isStr := func(i int) bool { return i < len(toks) && toks[i].kind == jsString }
	// skipBraces returns the index after the '}' matching the '{' at i.
	skipBraces := func(i int) (int, bool) {
		for i++; i < len(toks); i++ {
			if isP(i, "}") {
				return i + 1, true
			}
			if isP(i, "{") {
				return 0, false
			}
		}
		return 0, false
	}
	// skipStar returns the index after "* as name" starting at the '*' at i.
	skipStar := func(i int) (int, bool) {
		if isP(i, "*") && isW(i+1, "as") && i+2 < len(toks) && toks[i+2].kind == jsIdent {
			return i + 3, true
		}
		return 0, false
	}
	var specs []string
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind != jsIdent || (t.val != "import" && t.val != "export") || (i > 0 && isP(i-1, ".")) {
			continue
		}
		bad := fmt.Errorf("unsupported %s declaration; expected a quoted specifier after \"from\"", t.val)
		j := i + 1
		if t.val == "import" {
			switch {
			case isP(j, "("):
				return nil, fmt.Errorf("dynamic import() found; this checker cannot resolve it, extend it or use a static import")
			case isP(j, "."):
				continue // import.meta
			case isStr(j): // side-effect import
				specs = append(specs, toks[j].val)
				i = j
				continue
			}
			// Clause: a default binding, namespace or named bindings, or a
			// default binding followed by one of the others.
			hasDefault := false
			if j < len(toks) && toks[j].kind == jsIdent && toks[j].val != "from" {
				hasDefault = true
				j++
			}
			if !hasDefault || isP(j, ",") {
				if hasDefault {
					j++
				}
				ok := true
				switch {
				case isP(j, "{"):
					j, ok = skipBraces(j)
				case isP(j, "*"):
					j, ok = skipStar(j)
				default:
					ok = false
				}
				if !ok {
					return nil, bad
				}
			}
		} else {
			// Only re-exports ("export * ..." / "export { ... } from") name a module.
			switch {
			case isP(j, "*"):
				if isW(j+1, "as") {
					var ok bool
					if j, ok = skipStar(j); !ok {
						return nil, bad
					}
				} else {
					j++
				}
			case isP(j, "{"):
				var ok bool
				if j, ok = skipBraces(j); !ok {
					return nil, bad
				}
				if !isW(j, "from") {
					continue // "export { a, b };" re-exports local bindings only
				}
			default:
				continue
			}
		}
		if isW(j, "from") && isStr(j+1) {
			specs = append(specs, toks[j+1].val)
			i = j + 1
			continue
		}
		return nil, bad
	}
	return specs, nil
}

// checkJSImports verifies that every static import specifier of the module
// named file (a path relative to webDir, slash-separated) with source src
// resolves inside webDir: relative specifiers to an existing file next to the
// importer, bare ones through the import map to an existing file.
func checkJSImports(file, src, webDir string, im importMap) []string {
	specs, err := jsImportSpecifiers(src)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", file, err)}
	}
	var problems []string
	for _, spec := range specs {
		switch {
		case strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../"):
			if why := checkWebTarget(webDir, path.Dir(file), spec, false); why != "" {
				problems = append(problems, fmt.Sprintf("%s: relative import %q %s", file, spec, why))
			}
		case strings.HasPrefix(spec, "/") || schemeRe.MatchString(spec):
			problems = append(problems, fmt.Sprintf("%s: import %q is absolute or a URL; unsupported by this checker", file, spec))
		default:
			mapped, ok, bad := resolveBare(spec, im)
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: bare import %q is not covered by the import map", file, spec))
				continue
			}
			if bad != "" {
				problems = append(problems, fmt.Sprintf("%s: bare import %q %s", file, spec, bad))
				continue
			}
			if isRemote(mapped) {
				problems = append(problems, fmt.Sprintf("%s: bare import %q maps to remote %q; unsupported by this checker", file, spec, mapped))
				continue
			}
			if why := checkWebTarget(webDir, "", mapped, false); why != "" {
				problems = append(problems, fmt.Sprintf("%s: bare import %q maps to %q, which %s", file, spec, mapped, why))
			}
		}
	}
	return problems
}

// resolveBare maps a bare specifier through the import map: an exact key wins,
// otherwise the longest key ending in '/' that prefixes the specifier. For a
// prefix match the target is normalised with URL path rules and must stay inside
// the mapped directory, as browsers reject backtracking out of it; otherwise
// bad holds the reason.
func resolveBare(spec string, im importMap) (target string, ok bool, bad string) {
	if t, ok := im[spec]; ok {
		return t, true, ""
	}
	best := ""
	for k := range im {
		if strings.HasSuffix(k, "/") && strings.HasPrefix(spec, k) && len(k) > len(best) {
			best = k
		}
	}
	if best == "" {
		return "", false, ""
	}
	base := path.Clean(im[best])
	joined := path.Clean(im[best] + strings.TrimPrefix(spec, best))
	inside := strings.HasPrefix(joined, base+"/")
	if base == "." {
		inside = joined != ".." && !strings.HasPrefix(joined, "../")
	} else if base == "/" {
		inside = strings.HasPrefix(joined, "/")
	}
	if !inside {
		return joined, true, fmt.Sprintf("backtracks out of its import map directory %q", im[best])
	}
	return joined, true, ""
}

func isAPIPath(s string) bool {
	return s == "/api" || strings.HasPrefix(s, "/api/") || strings.HasPrefix(s, "/healthz")
}

// jsAPIPaths returns the sorted, de-duplicated /api/... and /healthz paths
// that appear as string or template literals in src (comments excluded, escape
// sequences decoded), with any query removed. A path that is interpolated or a
// source that cannot be tokenized is an error.
func jsAPIPaths(src string) ([]string, error) {
	toks, err := lexJS(src)
	if err != nil {
		return nil, fmt.Errorf("cannot tokenize: %v", err)
	}
	seen := map[string]bool{}
	for _, t := range toks {
		if (t.kind != jsString && t.kind != jsTemplate) || !isAPIPath(t.val) {
			continue
		}
		p := t.val
		if i := strings.Index(p, "?"); i >= 0 {
			p = p[:i]
		} else if t.interp {
			return nil, fmt.Errorf("template starting %q interpolates inside the path; cannot determine the route statically", t.val)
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
	im, err := parseImportMap(html)
	if err != nil {
		t.Fatal(err)
	}
	if len(im) == 0 {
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

// writeFiles creates empty files (and parent directories) under dir.
func writeFiles(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// newWebDir builds <tmp>/web with the given files plus <tmp>/secret.txt, a real
// file outside the web root that "../secret.txt" would reach.
func newWebDir(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, "secret.txt")
	web := filepath.Join(root, "web")
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, web, files...)
	return web
}

func TestCheckHTMLAssetsReportsProblems(t *testing.T) {
	dir := newWebDir(t, "style.css", "vendor/three.js", "vendor/addons/Orbit.js")

	good := `<link rel="stylesheet" href="style.css"><a href="#x">x</a>
<link rel="icon" href="data:image/svg+xml,%3Csvg%3E"><script src="https://example.com/a.js"></script>
<script src=vendor/three.js></script><div data-src="nope.js"></div>
<!-- <script src="commented-out.js"></script> -->
<script type="importmap">{"imports":{"three":"./vendor/three.js","three/addons/":"./vendor/addons/"}}</script>`
	if p := checkHTMLAssets(good, dir); len(p) != 0 {
		t.Fatalf("valid page reported problems: %v", p)
	}

	cases := []struct {
		name, html, want string
	}{
		{"missing stylesheet", `<link rel="stylesheet" href="gone.css">`, `"gone.css"`},
		{"missing script", `<link href="style.css"><script type="module" src="js/missing.js"></script>`, `"js/missing.js"`},
		{"unquoted value with '='", `<link href="style.css"><script src=style.css=missing></script>`, `"style.css=missing"`},
		{"missing unquoted", `<link href="style.css"><script src=js/missing.js></script>`, `"js/missing.js"`},
		{"missing unquoted spaced", `<link href="style.css"><script type=module src = js/missing.js ></script>`, `"js/missing.js"`},
		{"missing preload", `<link href="style.css"><link rel="preload" href='fonts/x.woff2?v=1'>`, `"fonts/x.woff2"`},
		{"missing after data-src", `<link href="style.css"><script data-src="style.css" src="js/missing.js"></script>`, `"js/missing.js"`},
		{"escapes web root", `<link href="style.css"><link rel="stylesheet" href="../secret.txt">`, "escapes the web/ directory"},
		{"escapes via subdir", `<link href="style.css"><script src="vendor/../../secret.txt"></script>`, "escapes the web/ directory"},
		{"importmap file missing", `<link href="style.css"><script type="importmap">{"imports":{"three":"./vendor/nope.js"}}</script>`, `"three"`},
		{"importmap unquoted type", `<link href="style.css"><script type=importmap>{"imports":{"three":"./vendor/nope.js"}}</script>`, `"three"`},
		{"importmap dir missing", `<link href="style.css"><script type="importmap">{"imports":{"x/":"./vendor/nodir/"}}</script>`, `"x/"`},
		{"importmap escapes web root", `<link href="style.css"><script type="importmap">{"imports":{"x":"../secret.txt"}}</script>`, "escapes the web/ directory"},
		{"importmap dir escapes web root", `<link href="style.css"><script type="importmap">{"imports":{"x/":"../"}}</script>`, "escapes the web/ directory"},
		{"importmap bad json", `<link href="style.css"><script type="importmap">{oops</script>`, "not valid JSON"},
		{"nothing to check", `<p>hi</p>`, "no local href/src"},
		{"only commented references", `<!-- <script src="style.css"></script> -->`, "no local href/src"},
	}
	for _, c := range cases {
		if p := checkHTMLAssets(c.html, dir); !containsProblem(p, c.want) {
			t.Errorf("%s: problems %v do not mention %s", c.name, p, c.want)
		}
	}
}

func TestCheckJSImportsReportsProblems(t *testing.T) {
	dir := newWebDir(t, "js/a.js", "js/b.js", "vendor/three.js", "vendor/addons/Orbit.js")
	im := importMap{"three": "./vendor/three.js", "three/addons/": "./vendor/addons/"}

	good := `import * as T from 'three';
import { O } from "three/addons/Orbit.js";
import def, { x } from './b.js';
import def2, * as ns from './b.js';
import {
  a,
  b,
} from './b.js';
import './a.js'; export { y } from "./a.js";
export * from './b.js'
export * as nsb from './b.js';
export { local1, local2 }
export const z = 'from ./nowhere.js', re = /import x from 'q'/g;
const t = ` + "`import x from './nowhere.js'`" + `;
import.meta.url;
// import nothing from './not-code.js';
/* export * from './not-code.js'; */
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
		{"missing side-effect import", "import './gone.js';", `"./gone.js"`},
		{"valid import then missing re-export on one line", "import './a.js'; export * from './missing.js';", `"./missing.js"`},
		{"valid re-export then missing import on one line", "export { a } from './a.js'; import b from './missing.js';", `"./missing.js"`},
		{"missing after local export", "export { a }\nexport * from './missing.js'", `"./missing.js"`},
		{"unmapped bare", "import x from 'lodash';", `"lodash"`},
		{"unmapped bare prefix", "import x from 'other/addons/x.js';", `"other/addons/x.js"`},
		{"bare maps to missing file", "import x from 'three/addons/Gone.js';", `"three/addons/Gone.js"`},
		{"relative escapes web root", "import x from '../../secret.txt';", "escapes the web/ directory"},
		{"bare maps outside web root", "import x from 'three/addons/../../../secret.txt';", "backtracks out of"},
		{"bare backtracks to existing file", "import x from 'three/addons/../three.js';", "backtracks out of"},
		{"escaped specifier", `import x from '\x2e/gone.js';`, `"./gone.js"`},
		{"absolute", "import x from '/js/a.js';", "absolute or a URL"},
		{"dynamic import", "const m = await import('./a.js');", "dynamic import"},
		{"unparseable", "import x, y from './a.js';", "unsupported import"},
		{"missing from", "import { a } './a.js';", "unsupported import"},
		{"unterminated", "const s = 'oops;\nimport x from './a.js';", "cannot tokenize"},
	}
	for _, c := range cases {
		if p := checkJSImports("js/a.js", c.src, dir, im); !containsProblem(p, c.want) {
			t.Errorf("%s: problems %v do not mention %s", c.name, p, c.want)
		}
	}
	if len(checkJSImports("js/a.js", "import x from 'three/addons/Orbit.js';", dir, importMap{"three/addons/": "./vendor/addons/"})) != 0 {
		t.Error("prefix import map entry was not honoured")
	}
}

func TestCheckWebTargetRejectsSymlinkEscape(t *testing.T) {
	dir := newWebDir(t)
	if err := os.Symlink(filepath.Join(dir, "..", "secret.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if why := checkWebTarget(dir, "", "link.txt", false); !strings.Contains(why, "symlink") {
		t.Errorf("symlink out of web/ gave %q, want a symlink escape", why)
	}
}

func TestCheckAPIPathsReportsUnknownPath(t *testing.T) {
	routes, err := routeMethods([]string{"POST /api/analyze", "GET /healthz"})
	if err != nil {
		t.Fatal(err)
	}
	src := "request('/api/analyze');\nrequest(`/api/unknown?${q}`);\nfetch(\"/healthz\");\n" +
		"// see '/api/commented'\n/* \"/api/block\" */\nconst re = /'\\/api\\/x'/;\n"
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

	for name, src := range map[string]string{
		"hex escape":       `fetch('\x2fapi/unknown');`,
		"unicode escape":   `fetch("/api/unknown");`,
		"brace escape":     "fetch(`\\u{2f}api/unknown`);",
		"escaped slash":    `fetch('/api\/unknown');`,
		"in template":      "fetch(`${base}`, { u: '/api/unknown' });",
		"after postfix ++": `let n = 1; n++ / fetch('\x2fapi\x2funknown') / 2;`,
		"after postfix --": `let n = 1; n-- / fetch('/api/unknown') / 2;`,
		"after index ++":   `a[0]++ / fetch('/api/unknown') / 2;`,
	} {
		used, err := jsAPIPaths(src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if p := checkAPIPaths("js/x.js", used, routes); !containsProblem(p, `"/api/unknown"`) {
			t.Errorf("%s: problems %v do not mention /api/unknown (paths %v)", name, p, used)
		}
	}
	for name, src := range map[string]string{
		"interpolated path": "request(`/api/items/${id}`);",
		"bad escape":        `fetch('\xZZ/api');`,
		"unterminated":      "fetch('/api/x);",
		"unterminated tmpl": "fetch(`/api/x",
	} {
		if _, err := jsAPIPaths(src); err == nil {
			t.Errorf("%s: accepted; want an error", name)
		}
	}
	if _, err := routeMethods([]string{"/api/nomethod"}); err == nil {
		t.Error("unqualified route pattern was accepted; want an error")
	}
}
