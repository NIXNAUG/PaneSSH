package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"panessh/internal/platform/update"
)

func TestSign(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "k.key")
	if err := newKey(key); err != nil {
		t.Fatal(err)
	}
	if newKey(key) == nil {
		t.Fatal("a key was written over")
	}
	b, _ := os.ReadFile(key)
	seed, err := update.ParseKey(string(b), ed25519.SeedSize)
	if err != nil {
		t.Fatal(err)
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	public := base64.StdEncoding.EncodeToString(pub)
	config, out := filepath.Join(dir, "mygo.json"), filepath.Join(dir, "release")
	os.WriteFile(config, []byte(`{"version": "2.5.0"}`), 0o600)
	os.Mkdir(out, 0o700)
	if sign(key, config, out, public) == nil {
		t.Fatal("signed an empty release")
	}
	os.WriteFile(filepath.Join(out, update.Installer.Asset("2.5.0")), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(out, update.Portable.Asset("2.4.0")), []byte("x"), 0o600)
	if sign(key, config, out, update.PublicKey) == nil {
		t.Fatal("signed with a key no copy trusts")
	}
	if err := sign(key, config, out, public); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(out, update.ManifestName))
	var m update.Manifest
	if err := json.Unmarshal(b, &m); err != nil || m.Verify(pub) != nil || m.Version != "2.5.0" || len(m.Files) != 1 {
		t.Fatalf("%s: %v", b, err)
	}
}
