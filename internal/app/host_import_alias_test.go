package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"panessh/internal/data/assets"
)

func openAliasImport(t *testing.T, a *App, config string) {
	t.Helper()
	path := filepath.Join(a.p.HomeDir, "config")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	a.OpenImport(en, path)
	if a.imp.err != "" || len(a.imp.notes) != 0 {
		t.Fatalf("import preview: %s %v", a.imp.err, a.imp.notes)
	}
}

func TestImportCaseSensitiveAliases(t *testing.T) {
	a, _ := newTestApp(t)
	saved, err := a.store.Add(assets.Host{Name: "saved", Address: "GW.example", User: "ops", Auth: assets.AuthAsk})
	if err != nil {
		t.Fatal(err)
	}
	openAliasImport(t, a, `Host prod
  HostName app.example
  User deploy
  Port 2222
  ProxyJump edge
Host PROD
  HostName admin.example
  User admin
  Port 2200
  ProxyJump EDGE
Host edge
  HostName other.example
  User ops
Host EDGE
  HostName gw.example
  User ops
`)
	// The DNS address matches a saved host, but only EDGE should reuse it.
	res, ok := a.Import(en)
	if !ok || len(res.errs) != 0 || res.added != 3 || res.skipped != 1 || res.jumps != 0 {
		t.Fatalf("import: %+v %s", res, a.imp.err)
	}
	hosts := map[string]assets.Host{}
	for _, h := range a.store.List() {
		hosts[h.Name] = h
	}
	if h := hosts["prod"]; h.Address != "app.example" || h.User != "deploy" || h.Port != 2222 ||
		!slices.Equal(h.JumpChain, []string{hosts["edge"].ID}) {
		t.Errorf("prod: %+v, want jump through edge %s", h, hosts["edge"].ID)
	}
	if h := hosts["PROD"]; h.Address != "admin.example" || h.User != "admin" || h.Port != 2200 ||
		!slices.Equal(h.JumpChain, []string{saved.ID}) {
		t.Errorf("PROD: %+v, want jump through saved host %s", h, saved.ID)
	}
}
