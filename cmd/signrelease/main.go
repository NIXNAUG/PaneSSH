// Signrelease signs the files of a release, for the copies of PaneSSH that
// update themselves:
//
//	go run ./cmd/signrelease -key panessh-update.key DIR
//
// DIR holds the installers and archives of the version in mygo.json, under
// the names they are released with. It writes update.json there, which goes
// into the release with them. A release without it is still offered, but
// only by a link to its page.
//
// The key was made once with -new; its public half is update.PublicKey.
// Whoever has the key can have every copy run a file of theirs, and without
// it no copy can be updated: it is kept out of the repository, with a copy.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"panessh/internal/platform/update"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("signrelease: ")
	key := flag.String("key", "", "the file of the release key")
	create := flag.Bool("new", false, "make a key in the file -key names, and print its public half")
	config := flag.String("config", "mygo.json", "the file with the version")
	flag.Parse()
	err := errors.New("usage: signrelease -key FILE DIR, or signrelease -key FILE -new")
	switch {
	case *key == "":
	case *create && flag.NArg() == 0:
		err = newKey(*key)
	case !*create && flag.NArg() == 1:
		err = sign(*key, *config, flag.Arg(0), update.PublicKey)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func newKey(path string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(priv.Seed()) + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(pub))
	return nil
}

// sign writes the manifest of the files in dir, signed with the key in the
// file keyFile, whose public half must be public.
func sign(keyFile, config, dir, public string) error {
	b, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	seed, err := update.ParseKey(string(b), ed25519.SeedSize)
	if err != nil {
		return fmt.Errorf("%s: %w", keyFile, err)
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub, err := update.ParseKey(public, ed25519.PublicKeySize)
	if err != nil {
		return err
	}
	if !ed25519.PublicKey(pub).Equal(key.Public()) {
		return errors.New("this is not the key installed copies trust")
	}
	b, err = os.ReadFile(config)
	if err != nil {
		return err
	}
	var app struct{ Version string }
	if err := json.Unmarshal(b, &app); err != nil {
		return fmt.Errorf("%s: %w", config, err)
	}
	m := update.Manifest{Version: app.Version}
	for _, k := range update.Kinds {
		name := k.Asset(app.Version)
		f, err := os.Open(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			log.Printf("%s is not there: those copies get no update", name)
			continue
		}
		if err != nil {
			return err
		}
		file, err := update.Describe(name, f)
		f.Close()
		if err != nil {
			return err
		}
		m.Files = append(m.Files, file)
	}
	if len(m.Files) == 0 {
		return fmt.Errorf("%s has no file of version %s", dir, app.Version)
	}
	m.Sign(key)
	if err := m.Verify(pub); err != nil {
		return err
	}
	b, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	out := filepath.Join(dir, update.ManifestName)
	if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	for _, f := range m.Files {
		fmt.Printf("%s  %s\n", f.SHA256[:12], f.Name)
	}
	fmt.Println("signed", out)
	return nil
}
