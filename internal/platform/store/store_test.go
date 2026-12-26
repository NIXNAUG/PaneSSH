package store

import (
	"path/filepath"
	"testing"
)

func TestDirs(t *testing.T) {
	if _, ok := dirs("", "local"); ok {
		t.Error("a copy without a package is from the Store")
	}
	d, ok := dirs("NixNaug.PaneSSH_abc", "local")
	root := filepath.Join("local", "Packages", "NixNaug.PaneSSH_abc")
	if !ok || d.Data != filepath.Join(root, "LocalState", "data") || d.Cache != filepath.Join(root, "LocalCache", "PaneSSH") {
		t.Errorf("%+v, %v", d, ok)
	}
}

// TestFind: tests run from no package.
func TestFind(t *testing.T) {
	if d, ok := Find(); ok {
		t.Errorf("the test is from the Store: %+v", d)
	}
}
