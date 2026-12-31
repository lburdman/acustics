package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestWebStateJS runs the behaviour tests of the frontend's modules in web/js,
// with Node's built-in runner. Those that need a DOM use the fake one in
// webjs/dom.mjs. They live in webjs/ rather than in web/ because everything
// under web/ is served publicly.
func TestWebStateJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if errors.Is(err, exec.ErrNotFound) {
		t.Skip("node is not on PATH: the web/js/state.js tests in cmd/server/webjs were NOT run")
	}
	if err != nil {
		t.Fatalf("looking up node: %v", err)
	}

	tests, err := filepath.Glob(filepath.Join("webjs", "*.test.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tests) == 0 {
		t.Fatal("no *.test.mjs files under webjs/")
	}

	// go test caches a result against the files the test binary itself opens,
	// not those node opens. Read them here so that editing one reruns this test.
	for _, pattern := range []string{"webjs/*.mjs", webDirPath + "/js/*.js", webDirPath + "/package.json"} {
		files, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("no files match %s", pattern)
		}
		for _, f := range files {
			if _, err := os.ReadFile(f); err != nil {
				t.Fatal(err)
			}
		}
	}

	out, err := exec.Command(node, append([]string{"--test"}, tests...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
	t.Logf("node --test:\n%s", out)
}
