package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestLayoutWindowStatesNative(t *testing.T) {
	if os.Getenv("PANESSH_NATIVE_TEST") != "1" {
		t.Skip("set PANESSH_NATIVE_TEST=1 on a desktop session for real geometry acceptance")
	}
	dir := t.TempDir()
	for _, mode := range []string{"layout-save", "layout-restore", "layout-disable", "layout-off", "layout-enable", "layout-current"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, exe, "-test.run=^$")
			cmd.Env = append(os.Environ(), "PANESSH_NATIVE_HELPER="+mode, "PANESSH_NATIVE_DIR="+dir)
			output, err := cmd.CombinedOutput()
			if err != nil || !bytes.Contains(output, []byte("native geometry passed: "+mode)) {
				t.Fatalf("native geometry subprocess: %v\n%s", err, output)
			}
			t.Log(string(output))
		})
	}
}
