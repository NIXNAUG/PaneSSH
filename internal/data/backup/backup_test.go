package backup

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestArchiveRoundTrip(t *testing.T) {
	m := Manifest{App: "0.0.6", Created: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC), Device: "ab12cd34", Secrets: true}
	files := map[string][]byte{"assets.json": bytes.Repeat([]byte(`{"hosts":[]}`), 1000), "known_hosts": []byte("h ssh-ed25519 AAAA\n")}
	b, err := Pack(m, files)
	if err != nil {
		t.Fatal(err)
	}
	if !IsArchive(b) || IsArchive([]byte(`{"assets":{}}`)) {
		t.Fatal("IsArchive")
	}
	if len(b) > len(files["assets.json"])/4 {
		t.Fatalf("not compressed: %d bytes", len(b))
	}
	got, out, err := Unpack(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != Format || got.Version != Version || got.Device != "ab12cd34" || !got.Secrets || !got.Created.Equal(m.Created) {
		t.Fatalf("manifest %+v", got)
	}
	if len(out) != 2 || !bytes.Equal(out["assets.json"], files["assets.json"]) || string(out["known_hosts"]) != "h ssh-ed25519 AAAA\n" {
		t.Fatalf("files %v", out)
	}
	if _, err := Pack(m, map[string][]byte{"../x": nil}); err == nil {
		t.Fatal("packed a path")
	}
}

// zipOf is a zip of the named files, in order.
func zipOf(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f[1]))
	}
	zw.Close()
	return buf.Bytes()
}

func TestUnpackRefuses(t *testing.T) {
	manifest := func(v int) [2]string {
		return [2]string{manifestName, `{"format":"panessh-backup","version":` + string(rune('0'+v)) + `}`}
	}
	for name, b := range map[string][]byte{
		"not a zip":   []byte("PK\x03\x04garbage"),
		"no manifest": zipOf(t, [2]string{"assets.json", "{}"}),
		"path":        zipOf(t, manifest(2), [2]string{"../assets.json", "{}"}),
		"folder":      zipOf(t, manifest(2), [2]string{"a/assets.json", "{}"}),
		"twice":       zipOf(t, manifest(2), [2]string{"assets.json", "{}"}, [2]string{"assets.json", "{}"}),
		"two":         zipOf(t, manifest(2), manifest(2)),
		"version 1":   zipOf(t, manifest(1)),
		"other":       zipOf(t, [2]string{manifestName, `{"format":"other","version":2}`}),
	} {
		if _, _, err := Unpack(b); !errors.Is(err, ErrArchive) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := Unpack(zipOf(t, manifest(3))); !errors.Is(err, ErrVersion) {
		t.Errorf("newer: %v", err)
	}
}

// TestUnpackBounded: what an archive unpacks to is bounded, whatever its
// headers say.
func TestUnpackBounded(t *testing.T) {
	big := strings.Repeat("0", MaxSize/2+1)
	b := zipOf(t, [2]string{manifestName, `{"format":"panessh-backup","version":2}`}, [2]string{"a", big}, [2]string{"b", big})
	if _, _, err := Unpack(b); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("unpacked past the bound: %v", err)
	}
}
