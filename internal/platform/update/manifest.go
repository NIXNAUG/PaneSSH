package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// ManifestName is the file of a release that signs the others.
const ManifestName = "update.json"

// Manifest lists the files of a release that a copy may install by itself,
// signed with the release key, which is not on GitHub: whoever gets hold of
// the repository still cannot have the installed copies run a file of
// theirs.
type Manifest struct {
	Version   string `json:"version"`
	Files     []File `json:"files"`
	Signature string `json:"signature"`
}

// File is one file of a release.
type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// ErrSignature is a manifest that the release key did not sign, or a file
// that is not the one signed.
var ErrSignature = errors.New("update: the signature does not match")

// payload is what the signature signs: the version and, by name, each file.
func (m *Manifest) payload() []byte {
	files := slices.Clone(m.Files)
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	var b strings.Builder
	b.WriteString("panessh-update-1\n" + strconv.Quote(m.Version) + "\n")
	for _, f := range files {
		b.WriteString(strconv.Quote(f.Name) + " " + strconv.FormatInt(f.Size, 10) + " " + strconv.Quote(f.SHA256) + "\n")
	}
	return []byte(b.String())
}

// Sign signs m with key.
func (m *Manifest) Sign(key ed25519.PrivateKey) {
	m.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, m.payload()))
}

// Verify reports whether pub's key signed m.
func (m *Manifest) Verify(pub ed25519.PublicKey) error {
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, m.payload(), sig) {
		return ErrSignature
	}
	return nil
}

// file is the file of m called name.
func (m *Manifest) file(name string) (File, bool) {
	i := slices.IndexFunc(m.Files, func(f File) bool { return f.Name == name })
	if i < 0 {
		return File{}, false
	}
	return m.Files[i], true
}

// Describe reads r, the file called name, for a manifest.
func Describe(name string, r io.Reader) (File, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	return File{Name: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, err
}

// check reads r and reports whether it is f.
func (f File) check(r io.Reader) error {
	got, err := Describe(f.Name, io.LimitReader(r, f.Size+1))
	if err != nil {
		return err
	}
	if got != f {
		return ErrSignature
	}
	return nil
}

// ParseKey reads a public key, or the seed of a private one, in base64.
func ParseKey(s string, size int) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	if len(b) != size {
		return nil, fmt.Errorf("update: a key of %d bytes, want %d", len(b), size)
	}
	return b, nil
}
