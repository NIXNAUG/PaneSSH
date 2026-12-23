package assets

import (
	"testing"
)

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{NewID(): true, "abc-DEF_9": true, "": false, "a/b": false, "a#0": false, "é": false} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
}
