package app

import (
	"testing"

	"panessh/internal/data/launch"
)

func launchRequest(t *testing.T, args ...string) launch.Request {
	t.Helper()
	r, ok, err := launch.Connect(args)
	if !ok || err != nil {
		t.Fatalf("recognized = %v, error = %v", ok, err)
	}
	return r
}
