package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// github stands in for GitHub with one release, whose files a test changes.
type github struct {
	tag        string
	prerelease bool
	files      map[string][]byte
	downloads  int
}

func (g *github) serve(t *testing.T) string {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+Repo+"/releases/latest" {
			if g.tag == "" {
				http.NotFound(w, r)
				return
			}
			type asset struct {
				Name string `json:"name"`
				URL  string `json:"browser_download_url"`
			}
			var as []asset
			for n := range g.files {
				as = append(as, asset{n, srv.URL + "/files/" + n})
			}
			json.NewEncoder(w).Encode(map[string]any{"tag_name": g.tag, "body": "Faster.\r\nSafer.", "prerelease": g.prerelease, "assets": as})
			return
		}
		b, ok := g.files[strings.TrimPrefix(r.URL.Path, "/files/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		g.downloads++
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// sign adds the manifest of the files of version to g, signed with key.
func (g *github) sign(t *testing.T, key ed25519.PrivateKey, version string) {
	t.Helper()
	m := Manifest{Version: version}
	for n, b := range g.files {
		if n == ManifestName {
			continue
		}
		f, err := Describe(n, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		m.Files = append(m.Files, f)
	}
	m.Sign(key)
	g.files[ManifestName], _ = json.Marshal(m)
}

func newUpdater(t *testing.T, g *github) (*Updater, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &Updater{version: "2.4.0", dir: filepath.Join(t.TempDir(), "updates"), kind: Installer, api: g.serve(t), key: pub, client: http.DefaultClient}, priv
}

func TestCheckAndDownload(t *testing.T) {
	setup := Installer.Asset("2.5.0")
	g := &github{tag: "v2.5.0", files: map[string][]byte{setup: []byte("the installer")}}
	u, key := newUpdater(t, g)
	g.sign(t, key, "2.5.0")
	r, err := u.Check(context.Background())
	if err != nil || r == nil {
		t.Fatalf("Check = %v, %v", r, err)
	}
	if r.Version != "2.5.0" || r.Notes != "Faster.\nSafer." || !r.CanInstall() || r.Size() != 13 || r.Page != "https://github.com/"+Repo+"/releases/tag/v2.5.0" {
		t.Fatalf("release %+v", r)
	}
	var got int64
	if err := u.Download(context.Background(), r, func(n, total int64) { got = n }); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(u.path(r)); err != nil || string(b) != "the installer" || got != 13 {
		t.Fatalf("downloaded %q, %v, progress %d", b, err, got)
	}
	n := g.downloads
	if err := u.Download(context.Background(), r, nil); err != nil || g.downloads != n {
		t.Fatalf("a file already there was downloaded again (%v)", err)
	}
	u.Clean()
	if _, err := os.Stat(u.path(r)); err != nil {
		t.Fatal("Clean removed an update still to install")
	}
	u.version = "2.5.0"
	u.Clean()
	if _, err := os.Stat(u.path(r)); err == nil {
		t.Fatal("Clean left the download of the running version")
	}
	if r, err := u.Check(context.Background()); r != nil || err != nil {
		t.Fatalf("the running version was offered: %v, %v", r, err)
	}
}

func TestCheckOffersNothing(t *testing.T) {
	setup := func(v string) map[string][]byte { return map[string][]byte{Installer.Asset(v): []byte("x")} }
	for name, g := range map[string]*github{
		"no release":        {},
		"older":             {tag: "v2.3.9", files: setup("2.3.9")},
		"same":              {tag: "v2.4.0", files: setup("2.4.0")},
		"prerelease":        {tag: "v2.5.0", prerelease: true, files: setup("2.5.0")},
		"not a version":     {tag: "nightly", files: setup("nightly")},
		"not for this yet":  {tag: "v2.5.0", files: map[string][]byte{MacARM.Asset("2.5.0"): []byte("x")}},
		"file of the other": {tag: "v2.5.0", files: setup("2.4.9")},
	} {
		u, _ := newUpdater(t, g)
		if r, err := u.Check(context.Background()); r != nil || err != nil {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
}

// TestUnsigned: without a manifest, or where the copy cannot be replaced,
// a release only leads to its page.
func TestUnsigned(t *testing.T) {
	g := &github{tag: "v2.5.0", files: map[string][]byte{Installer.Asset("2.5.0"): []byte("x")}}
	u, key := newUpdater(t, g)
	r, err := u.Check(context.Background())
	if err != nil || r == nil || r.CanInstall() {
		t.Fatalf("%+v, %v", r, err)
	}
	if u.Download(context.Background(), r, nil) == nil {
		t.Fatal("downloaded a file nothing vouches for")
	}
	if _, err := u.Install(r, true); err == nil {
		t.Fatal("installed a file nothing vouches for")
	}
	g.sign(t, key, "2.5.0")
	u.manual = true
	if r, err := u.Check(context.Background()); err != nil || r == nil || r.CanInstall() {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestForgedReleasesAreRefused(t *testing.T) {
	_, other, _ := ed25519.GenerateKey(nil)
	setup := Installer.Asset("2.5.0")
	for name, forge := range map[string]func(g *github, key ed25519.PrivateKey){
		"another key": func(g *github, _ ed25519.PrivateKey) { g.sign(t, other, "2.5.0") },
		"no signature": func(g *github, _ ed25519.PrivateKey) {
			g.sign(t, other, "2.5.0")
			g.files[ManifestName] = bytes.Replace(g.files[ManifestName], []byte(`"signature":"`), []byte(`"was":"`), 1)
		},
		// A signed version served again as a newer one.
		"an old version": func(g *github, key ed25519.PrivateKey) { g.sign(t, key, "2.4.0") },
		"a file not signed": func(g *github, key ed25519.PrivateKey) {
			b := g.files[setup]
			delete(g.files, setup)
			g.sign(t, key, "2.5.0")
			g.files[setup] = b
		},
		"a hash changed": func(g *github, key ed25519.PrivateKey) {
			g.sign(t, key, "2.5.0")
			var m Manifest
			json.Unmarshal(g.files[ManifestName], &m)
			m.Files[0], _ = Describe(setup, strings.NewReader("evil!!!!!!!!!"))
			g.files[ManifestName], _ = json.Marshal(m)
		},
	} {
		g := &github{tag: "v2.5.0", files: map[string][]byte{setup: []byte("the installer")}}
		u, key := newUpdater(t, g)
		forge(g, key)
		if r, err := u.Check(context.Background()); r != nil || !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	for name, evil := range map[string]string{"changed": "the Installer", "longer": "the installer and more", "shorter": "the"} {
		g := &github{tag: "v2.5.0", files: map[string][]byte{setup: []byte("the installer")}}
		u, key := newUpdater(t, g)
		g.sign(t, key, "2.5.0")
		r, err := u.Check(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		g.files[setup] = []byte(evil)
		if err := u.Download(context.Background(), r, nil); !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %v", name, err)
		}
		if es, _ := os.ReadDir(filepath.Dir(u.path(r))); len(es) != 0 {
			t.Errorf("%s: left %v", name, es)
		}
	}
}

func TestOnlyHTTPS(t *testing.T) {
	u := &Updater{version: "2.4.0", api: api, client: http.DefaultClient}
	for _, s := range []string{"http://github.com/x", "file:///etc/passwd", "ftp://github.com/x"} {
		if _, err := u.get(context.Background(), s); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, v := range []struct {
		a, b string
		want bool
	}{
		{"2.5.0", "2.4.9", true}, {"2.10.0", "2.9.0", true}, {"3.0.0", "2.9.9", true}, {"2.4.1", "2.4.0", true},
		{"26.1", "2.4.0", true}, {"26.1.1", "26.1", true}, {"26.2", "26.1.9", true}, {"26.10", "26.9", true}, {"27.1", "26.12", true},
		{"2.4.0", "2.4.0", false}, {"2.4.0", "2.5.0", false}, {"26.1", "26.1.0", false}, {"26.1.0", "26.1", false}, {"2.9.0", "26.1", false},
		{"26", "2.4.0", false}, {"26.1.0.1", "2.4.0", false}, {"26.1-rc1", "2.4.0", false}, {"2.5.0-beta.1", "2.4.0", false}, {"../../x", "2.4.0", false}, {"02.5.0", "2.4.0", false}, {"2.5.0", "", false},
	} {
		if got := Newer(v.a, v.b); got != v.want {
			t.Errorf("Newer(%q, %q) = %v", v.a, v.b, got)
		}
	}
}

func TestDetect(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "PaneSSH.exe")
	if k, target := detect("windows", "amd64", exe); k != Portable || target != dir {
		t.Fatalf("portable: %v, %q", k, target)
	}
	os.WriteFile(filepath.Join(dir, "Uninstall.exe"), nil, 0o600)
	if k, target := detect("windows", "amd64", exe); k != Installer || target != dir {
		t.Fatalf("installed: %v, %q", k, target)
	}
	app := filepath.Join(dir, "PaneSSH.app")
	if k, target := detect("darwin", "arm64", filepath.Join(app, "Contents", "MacOS", "PaneSSH")); k != MacARM || target != app {
		t.Fatalf("mac: %v, %q", k, target)
	}
	if k, _ := detect("darwin", "amd64", filepath.Join(app, "Contents", "MacOS", "PaneSSH")); k != MacIntel {
		t.Fatalf("intel: %v", k)
	}
	if k, _ := detect("darwin", "arm64", "/tmp/panessh"); k != None {
		t.Fatalf("a bare executable: %v", k)
	}
	if k, _ := detect("linux", "amd64", "/usr/bin/panessh"); k != None {
		t.Fatalf("linux: %v", k)
	}
}

func TestPublicKey(t *testing.T) {
	if _, err := ParseKey(PublicKey, ed25519.PublicKeySize); err != nil {
		t.Fatal(err)
	}
	if New("dev", t.TempDir()) != nil || New("", t.TempDir()) != nil {
		t.Fatal("a build that is no release updates itself")
	}
}

func TestInstallerArgs(t *testing.T) {
	if got := installerArgs(`C:\Program Files\PaneSSH`, true); got != `/S /REOPEN /D=C:\Program Files\PaneSSH` {
		t.Fatal(got)
	}
	if got := installerArgs(`D:\PaneSSH`, false); got != `/S /D=D:\PaneSSH` {
		t.Fatal(got)
	}
}

// archive makes an archive of files, by name, at a path it returns.
func archive(t *testing.T, files map[string]string) (string, File) {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, s := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	zw.Close()
	path := filepath.Join(t.TempDir(), "a.zip")
	os.WriteFile(path, b.Bytes(), 0o600)
	f, _ := Describe("a.zip", bytes.NewReader(b.Bytes()))
	return path, f
}

func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			out[filepath.ToSlash(rel)] = string(b)
		}
		return err
	})
	return out
}

func TestReplaceFiles(t *testing.T) {
	dir := t.TempDir()
	for n, s := range map[string]string{"ssh.exe": "old", "LICENSE": "old", "licenses/a/NOTICE": "old", "panessh_data/settings.json": "mine", "notes.txt": "mine"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755)
		os.WriteFile(filepath.Join(dir, n), []byte(s), 0o600)
	}
	path, f := archive(t, map[string]string{"PaneSSH-2.5.0/PaneSSH.exe": "new", "PaneSSH-2.5.0/LICENSE": "new", "PaneSSH-2.5.0/licenses/b/NOTICE": "new", "PaneSSH-2.5.0/NOTICE": "new"})
	if err := replaceFiles(path, f, dir, "ssh.exe"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"ssh.exe": "new", "LICENSE": "new", "NOTICE": "new", "licenses/b/NOTICE": "new", "panessh_data/settings.json": "mine", "notes.txt": "mine"}
	got := tree(t, dir)
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for n, s := range want {
		if got[n] != s {
			t.Errorf("%s: %q", n, got[n])
		}
	}
}

func TestReplaceFilesGoesBack(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no app":        {"PaneSSH-2.5.0/LICENSE": "new"},
		"out of folder": {"PaneSSH-2.5.0/PaneSSH.exe": "new", "PaneSSH-2.5.0/../../x": "new"},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "PaneSSH.exe"), []byte("old"), 0o600)
		os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("old"), 0o600)
		path, f := archive(t, files)
		if replaceFiles(path, f, dir, "PaneSSH.exe") == nil {
			t.Errorf("%s: installed", name)
		}
		if got := tree(t, dir); len(got) != 2 || got["PaneSSH.exe"] != "old" || got["LICENSE"] != "old" {
			t.Errorf("%s: left %v", name, got)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "PaneSSH.exe"), []byte("old"), 0o600)
	path, f := archive(t, map[string]string{"PaneSSH-2.5.0/PaneSSH.exe": "new"})
	f.SHA256 = strings.Repeat("0", 64)
	if err := replaceFiles(path, f, dir, "PaneSSH.exe"); !errors.Is(err, ErrSignature) || tree(t, dir)["PaneSSH.exe"] != "old" {
		t.Errorf("a changed archive: %v", err)
	}
}

// TestSwapAfterExit runs the script that replaces the Mac's bundle.
func TestSwapAfterExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	for _, missing := range []bool{false, true} {
		dir := t.TempDir()
		target, work := filepath.Join(dir, "Pane SSH.app"), filepath.Join(dir, ".PaneSSH.update-1")
		app := filepath.Join(work, "PaneSSH.app")
		os.MkdirAll(target, 0o755)
		os.WriteFile(filepath.Join(target, "v"), []byte("old"), 0o600)
		os.MkdirAll(work, 0o755)
		want := "old" // the new one cannot be moved in: the old one goes back
		if !missing {
			os.MkdirAll(app, 0o755)
			os.WriteFile(filepath.Join(app, "v"), []byte("new"), 0o600)
			want = "new"
		}
		running := exec.Command("sleep", "0.5")
		if err := running.Start(); err != nil {
			t.Fatal(err)
		}
		opened := filepath.Join(dir, "open.sh")
		os.WriteFile(opened, []byte("#!/bin/sh\nprintf %s \"$1\" > "+strconv.Quote(filepath.Join(dir, "opened"))+"\n"), 0o700)
		swap := exec.Command("/bin/sh", "-c", swapAfterExit, "x", strconv.Itoa(running.Process.Pid), target, app, work, opened)
		if err := swap.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		if b, _ := os.ReadFile(filepath.Join(target, "v")); string(b) != "old" {
			t.Fatal("replaced while the app runs")
		}
		running.Wait()
		if err := swap.Wait(); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(target, "v")); string(b) != want {
			t.Errorf("missing=%v: the app is %q", missing, b)
		}
		if _, err := os.Stat(work); err == nil {
			t.Error("left the folder it worked in")
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "opened")); string(b) != target {
			t.Errorf("opened %q", b)
		}
	}
}

// TestAndroid: the package of a release goes to the system's installer once
// it is the one signed, and one changed since does not.
func TestAndroid(t *testing.T) {
	g := &github{tag: "v2.5.0", files: map[string][]byte{Android.Asset("2.5.0"): []byte("the package"), Installer.Asset("2.5.0"): []byte("x")}}
	u, key := newUpdater(t, g)
	g.sign(t, key, "2.5.0")
	var handed []string
	u.kind, u.hand = Android, func(path string) error { handed = append(handed, path); return nil }
	r, err := u.Check(context.Background())
	if err != nil || r == nil || !r.CanInstall() {
		t.Fatalf("Check = %v, %v", r, err)
	}
	if err := u.Download(context.Background(), r, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	if self, err := u.Install(r, true); self || err != nil || len(handed) != 1 || filepath.Base(handed[0]) != "PaneSSH-2.5.0-android-arm64.apk" {
		t.Fatalf("Install = %v, %v, handed %q", self, err, handed)
	}
	os.WriteFile(handed[0], []byte("not package"), 0o600)
	if _, err := u.Install(r, true); !errors.Is(err, ErrSignature) || len(handed) != 1 {
		t.Fatalf("a changed package: %v, handed %q", err, handed)
	}
	if NewAndroid("dev", t.TempDir(), u.hand) != nil || NewAndroid("2.4.0", t.TempDir(), u.hand) == nil {
		t.Fatal("NewAndroid takes a release alone")
	}
}
