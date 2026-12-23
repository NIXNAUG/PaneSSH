// Package internal holds PaneSSH's layers. A package may use those of its
// own layer and of the layers its layer is on, never the ones above it.
package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// layers are the directories here, each with the ones it may import from.
var layers = map[string][]string{
	"platform": {},
	"ui":       {},
	"term":     {"ui"},
	"secret":   {},
	"remote":   {"term", "secret"},
	"data":     {"platform", "ui", "term", "secret", "remote"},
	"ai":       {"term", "secret", "remote", "data"},
	"app":      {"platform", "ui", "term", "secret", "remote", "data", "ai"},
}

// TestLayers: no package imports from a layer above its own.
func TestLayers(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		from, _, _ := strings.Cut(filepath.ToSlash(path), "/")
		allowed, ok := layers[from]
		if !ok {
			t.Errorf("%s is in no layer", path)
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			rest, ok := strings.CutPrefix(p, "panessh/internal/")
			if !ok {
				continue
			}
			to, _, _ := strings.Cut(rest, "/")
			if to != from && !slices.Contains(allowed, to) {
				t.Errorf("%s (%s) must not import %s", path, from, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
