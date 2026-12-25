// Package update finds a newer release of PaneSSH on GitHub, downloads the
// file of it that this copy installs, and installs it.
//
// A release is offered once it has the file for this system. It installs
// from the app when update.json, signed with the release key, lists that
// file; without it the app can only lead to the release's page.
package update

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/netproxy"
)

const (
	// Repo is where the releases are.
	Repo = "NIXNAUG/PaneSSH"
	// PublicKey is of the key that signs the releases (cmd/signrelease).
	// Installed copies take updates of no other, so it stays as it is.
	PublicKey = "xIBkRc0UPWfIpBKhxSf3tdh6hyrEc5yMagSFomrOm88="

	api = "https://api.github.com"

	maxRelease  = 4 << 20   // the release's JSON
	maxManifest = 256 << 10 // update.json
	maxFile     = 512 << 20
)

// stall is how long a download may send nothing before it is given up.
const stall = time.Minute

// Kind is how a copy of the app is installed, which tells the file of a
// release that updates it.
type Kind int

const (
	None      Kind = iota // nothing of a release updates it
	Installer             // by the Windows installer
	Portable              // unpacked from the Windows archive
	MacARM                // an app bundle, on Apple silicon
	MacIntel
	Android // a package, which the system installs over the app
)

// Asset is the name of the file of version that updates a copy of kind k.
func (k Kind) Asset(version string) string {
	switch k {
	case Installer:
		return "panessh-setup-" + version + "-amd64.exe"
	case Portable:
		return "PaneSSH-" + version + "-windows-x64.zip"
	case MacARM:
		return "PaneSSH-" + version + "-arm64.dmg"
	case MacIntel:
		return "PaneSSH-" + version + "-intel.dmg"
	case Android:
		return "PaneSSH-" + version + "-android-arm64.apk"
	}
	return ""
}

// Kinds are the kinds a release has files for.
var Kinds = []Kind{Installer, Portable, MacARM, MacIntel, Android}

// Updater updates the running copy. Its methods may be called on any
// goroutine; they block.
type Updater struct {
	version string
	dir     string // where downloads are kept, a folder of its own
	kind    Kind
	target  string // the folder of the executable, or the app bundle
	manual  bool   // the copy cannot replace itself where it is
	// hand gives the package at path to Android's installer.
	hand func(path string) error

	api    string
	key    ed25519.PublicKey
	client *http.Client
}

// New is the updater of the running copy, of version, keeping what it
// downloads in dir; nil where no release updates it, as a build from source.
func New(version, dir string) *Updater {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	kind, target := detect(runtime.GOOS, runtime.GOARCH, exe)
	u := updater(version, dir, kind)
	if u == nil {
		return nil
	}
	u.target = target
	// The installer asks for the rights it needs; the others are replaced by
	// the app itself.
	u.manual = kind != Installer && !writable(filepath.Dir(target), target, kind)
	return u
}

// NewAndroid is New for the app on Android, which may not replace itself:
// hand gives a package that was downloaded to the system's installer, which
// asks the user.
func NewAndroid(version, dir string, hand func(path string) error) *Updater {
	u := updater(version, dir, Android)
	if u != nil {
		u.hand = hand
	}
	return u
}

func updater(version, dir string, kind Kind) *Updater {
	if _, ok := parse(version); !ok || dir == "" || kind == None {
		return nil
	}
	key, err := ParseKey(PublicKey, ed25519.PublicKeySize)
	if err != nil {
		return nil
	}
	t := netproxy.Transport().Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return &Updater{version: version, dir: dir, kind: kind, api: api, key: key, client: &http.Client{Transport: t}}
}

// detect tells how the copy whose executable is exe is installed, and what
// an update of it replaces.
func detect(goos, goarch, exe string) (Kind, string) {
	dir := filepath.Dir(exe)
	switch goos {
	case "windows":
		if goarch != "amd64" {
			return None, ""
		}
		if _, err := os.Stat(filepath.Join(dir, "Uninstall.exe")); err == nil {
			return Installer, dir
		}
		return Portable, dir
	case "darwin":
		bundle := filepath.Dir(filepath.Dir(dir)) // …/PaneSSH.app/Contents/MacOS
		if !strings.HasSuffix(bundle, ".app") {
			return None, ""
		}
		if goarch == "arm64" {
			return MacARM, bundle
		}
		return MacIntel, bundle
	}
	return None, ""
}

// writable reports whether the app may put its new version where it is:
// into its folder, or for a bundle beside it.
func writable(parent, target string, kind Kind) bool {
	dir := target
	if kind == MacARM || kind == MacIntel {
		dir = parent
	}
	probe, err := os.MkdirTemp(dir, ".PaneSSH.update-")
	if err != nil {
		return false
	}
	return os.Remove(probe) == nil
}

// Release is a version newer than the running one.
type Release struct {
	Version string
	Notes   string // in Markdown
	Page    string // on GitHub

	file File // the zero File when only the page can be offered
	url  string
}

// CanInstall reports whether the app can install r by itself; else the user
// gets it from its page.
func (r *Release) CanInstall() bool { return r.file.Name != "" }

// Size is how much installing r downloads.
func (r *Release) Size() int64 { return r.file.Size }

// AsksAdmin reports whether the system will ask the user to let the
// installer in.
func (u *Updater) AsksAdmin() bool { return u.kind == Installer }

// Check returns the latest release if it is newer than the running version
// and has a file for this system, else nil.
func (u *Updater) Check(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var latest struct {
		Tag        string `json:"tag_name"`
		Body       string `json:"body"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	err := u.getJSON(ctx, u.api+"/repos/"+Repo+"/releases/latest", maxRelease, &latest)
	if errors.Is(err, errNotFound) {
		return nil, nil // nothing released
	}
	if err != nil {
		return nil, err
	}
	version := strings.TrimPrefix(latest.Tag, "v")
	if latest.Draft || latest.Prerelease || !Newer(version, u.version) {
		return nil, nil
	}
	urls := map[string]string{}
	for _, as := range latest.Assets {
		urls[as.Name] = as.URL
	}
	name := u.kind.Asset(version)
	if urls[name] == "" {
		return nil, nil // not out for this system yet
	}
	r := &Release{Version: version, Notes: strings.TrimSpace(strings.ReplaceAll(latest.Body, "\r\n", "\n")),
		Page: "https://github.com/" + Repo + "/releases/tag/v" + version}
	if u.manual || urls[ManifestName] == "" {
		return r, nil
	}
	var m Manifest
	if err := u.getJSON(ctx, urls[ManifestName], maxManifest, &m); err != nil {
		return nil, err
	}
	if err := m.Verify(u.key); err != nil {
		return nil, err
	}
	f, ok := m.file(name)
	if m.Version != version || !ok || f.Size <= 0 || f.Size > maxFile {
		return nil, ErrSignature
	}
	r.file, r.url = f, urls[name]
	return r, nil
}

// path is where the file of r is kept once downloaded.
func (u *Updater) path(r *Release) string { return filepath.Join(u.dir, r.Version, r.file.Name) }

// Download gets the file of r, unless it is there already, telling progress
// how much of it came.
func (u *Updater) Download(ctx context.Context, r *Release, progress func(got, total int64)) error {
	if !r.CanInstall() {
		return errors.New("update: nothing to download")
	}
	path := u.path(r)
	if checkFile(path, r.file) == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "part-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := u.fetch(ctx, r.url, f, r.file.Size, progress); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := checkFile(f.Name(), r.file); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(f.Name(), path)
}

func checkFile(path string, want File) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return want.check(f)
}

// Clean removes the downloads of versions the running one is not older than.
func (u *Updater) Clean() {
	es, _ := os.ReadDir(u.dir)
	for _, e := range es {
		if !Newer(e.Name(), u.version) {
			os.RemoveAll(filepath.Join(u.dir, e.Name()))
		}
	}
}

var errNotFound = errors.New("update: not found")

// get asks for rawURL, over HTTPS unless the API itself is not (the tests').
func (u *Updater) get(ctx context.Context, rawURL string) (*http.Response, error) {
	if p, err := url.Parse(rawURL); err != nil || p.Scheme != "https" && !strings.HasPrefix(u.api, "http://") {
		return nil, fmt.Errorf("update: refusing %q", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "PaneSSH/"+u.version)
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp, nil
	case http.StatusNotFound:
		err = errNotFound
	default:
		err = fmt.Errorf("update: %s: %s", req.URL.Host, resp.Status)
	}
	resp.Body.Close()
	return nil, err
}

func (u *Updater) getJSON(ctx context.Context, rawURL string, limit int64, v any) error {
	resp, err := u.get(ctx, rawURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(v)
}

// fetch writes what rawURL sends, size bytes, to w.
func (u *Updater) fetch(ctx context.Context, rawURL string, w io.Writer, size int64, progress func(got, total int64)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stalled atomic.Bool
	watch := time.AfterFunc(stall, func() { stalled.Store(true); cancel() })
	defer watch.Stop()
	err := func() error {
		resp, err := u.get(ctx, rawURL)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		body := io.LimitReader(resp.Body, size+1)
		buf := make([]byte, 64<<10)
		var got int64
		for {
			n, err := body.Read(buf)
			if n > 0 {
				watch.Reset(stall)
				if _, werr := w.Write(buf[:n]); werr != nil {
					return werr
				}
				got += int64(n)
				if progress != nil {
					progress(got, size)
				}
			}
			switch {
			case errors.Is(err, io.EOF):
				if got != size {
					return ErrSignature
				}
				return nil
			case err != nil:
				return err
			}
		}
	}()
	if err != nil && stalled.Load() {
		return errors.New("update: the download stopped")
	}
	return err
}

// Newer reports whether version a comes after b. Neither does when one is
// not a version of a release: two or three numbers, as 26.1 and 26.1.1.
func Newer(a, b string) bool {
	x, ok := parse(a)
	y, ok2 := parse(b)
	if !ok || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parse(v string) (n [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > len(n) {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.ParseUint(p, 10, 31)
		if err != nil || strconv.FormatUint(x, 10) != p {
			return n, false
		}
		n[i] = int(x)
	}
	return n, true
}

// TestRelease is a release to test the interface with: one the app could
// install, of no file there is.
func TestRelease(version, notes string) *Release {
	return &Release{Version: version, Notes: notes, Page: "https://github.com/" + Repo, file: File{Name: "test", Size: 2, SHA256: "-"}}
}
