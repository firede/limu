package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every fixture the tests read was written from the pinned version of Pele and holds cases,
// and those of a release are the ones its manifest lists, as fixtures.toml pins it.
func TestFixturesArePinned(t *testing.T) {
	dir := Dir(t)
	paths, err := filepath.Glob(filepath.Join(dir, "*.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	count, drawings := 0, 0
	var names []string
	for _, path := range paths {
		name := filepath.Base(path)
		// The full lines of a fixture of drawings are in no release, and are not a fixture.
		if strings.HasSuffix(name, ".full.json.gz") {
			continue
		}
		count++
		names = append(names, name)
		data, err := Read(strings.TrimSuffix(path, ".gz"))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := Check(data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if strings.HasSuffix(name, "-render.json.gz") {
			drawings++
			if err := checkDrawings(data); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	if count < 80 {
		t.Errorf("%d fixtures, fewer than the 80 the oracle writes", count)
	}
	if drawings < 33 {
		t.Errorf("%d fixtures of drawings, fewer than the 33 the oracle writes", drawings)
	}
	// A folder LIMU_FIXTURES names is a pele-oracle's out/, which has a manifest only once it
	// was packed, and then that of the tag it was packed for.
	if os.Getenv("LIMU_FIXTURES") != "" {
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Tag   string            `json:"tag"`
		Pele  Origin            `json:"pele"`
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest.json: %v", err)
	}
	tag, _, err := pinned("tag")
	if err != nil {
		t.Fatal(err)
	}
	if m.Tag != tag {
		t.Errorf("the manifest is of %s, not %s as fixtures.toml pins", m.Tag, tag)
	}
	if m.Pele.Version != Pinned.Version || m.Pele.Commit != Pinned.Commit {
		t.Errorf("the manifest is of Pele %s, commit %s, not %s, commit %s", m.Pele.Version, m.Pele.Commit, Pinned.Version, Pinned.Commit)
	}
	listed := slices.Sorted(maps.Keys(m.Files))
	if !slices.Equal(names, listed) {
		t.Errorf("the folder holds %v, and the manifest lists %v", names, listed)
	}
}

// Where the fixtures are not downloaded, a test that loads one is skipped, and where
// LIMU_FIXTURES names a folder, a fixture missing from it fails the test.
func TestAbsent(t *testing.T) {
	top := t.TempDir()
	if err := os.WriteFile(filepath.Join(top, "fixtures.toml"), []byte("# A pin.\ntag = \"pele-0.0.0-1\"\nsha256 = \"00\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(top)
	t.Setenv("LIMU_FIXTURES", "")
	if _, err := dir(); !errors.Is(err, errAbsent) {
		t.Errorf("dir with nothing downloaded: %v, not errAbsent", err)
	}
	want := filepath.Join(top, "testdata", "pele", "pele-0.0.0-1")
	if err := os.MkdirAll(want, 0o755); err != nil {
		t.Fatal(err)
	}
	// The folder of a test may be reached through a link, as a temporary one is on macOS.
	got, err := dir()
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := filepath.EvalSymlinks(got); a != mustEval(t, want) {
		t.Errorf("dir = %s, not %s", got, want)
	}
	t.Setenv("LIMU_FIXTURES", filepath.Join(top, "out"))
	if got, err := dir(); err != nil || got != filepath.Join(top, "out") {
		t.Errorf("dir with LIMU_FIXTURES = %s, %v", got, err)
	}
	var v any
	if err := load(filepath.Join(top, "out", "svg.json"), &v); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("load of a fixture that is not there: %v", err)
	}
}

func mustEval(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// checkDrawings says what is wrong with the shape of a fixture of drawings, if anything: its
// first FullCases cases hold their lines, and each of the rest a digest of them in their
// place, with the lines it keeps in full. A case where Pele drew nothing, as one it refused
// with an error, holds neither.
func checkDrawings(data []byte) error {
	var f struct {
		Cases []map[string]json.RawMessage `json:"cases"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	digests := 0
	for i, c := range f.Cases {
		var d Drawing
		raw, _ := json.Marshal(c)
		if err := json.Unmarshal(raw, &d); err != nil {
			return fmt.Errorf("case %d: %v", i, err)
		}
		_, lines := c["lines"]
		_, digest := c["digest"]
		switch {
		case i < FullCases && (digest || d.Kept != nil):
			return fmt.Errorf("case %d, of the first %d, holds a digest in place of its lines", i, FullCases)
		case i >= FullCases && lines:
			return fmt.Errorf("case %d, past the first %d, holds its lines in place of a digest", i, FullCases)
		case digest && !isDigest(d.Digest):
			return fmt.Errorf("case %d holds %q, not a digest", i, d.Digest)
		case !digest && d.Kept != nil:
			return fmt.Errorf("case %d keeps lines beside no digest", i)
		}
		if digest {
			digests++
		}
	}
	if digests == 0 {
		return fmt.Errorf("no digests in %d cases", len(f.Cases))
	}
	return nil
}

// isDigest says whether s is written as Digest writes one: 32 lowercase hexadecimal digits.
func isDigest(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, r := range s {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f') {
			return false
		}
	}
	return true
}

func TestCheck(t *testing.T) {
	pinned := `"pele":{"version":"1.13.0","commit":"3a2f075ee0c3d914f0fad3545fc0f193693975ac","arch":"arm64","node":"v24.22.0"}`
	for _, c := range []struct {
		json string
		ok   bool
	}{
		{`{` + pinned + `,"cases":[1]}`, true},
		{`{` + pinned + `,"cases":[1],"more":{"x":[]}}`, true},
		{`{` + pinned + `,"cases":[]}`, false},
		{`{` + pinned + `,"cases":[ ]}`, false},
		{`{"pele":{"version":"1.13.0","commit":"0000000"},"cases":[1]}`, false},
		{`{"pele":{"version":"1.9.0","commit":"e7f092a4de147cc32210913c20e36eaa5fcd0ef1"},"cases":[1]}`, false},
		{`{"cases":[1]}`, false},
		// The architecture and the version of Node are recorded and not compared.
		{`{"pele":{"version":"1.13.0","commit":"3a2f075ee0c3d914f0fad3545fc0f193693975ac"},"cases":[1]}`, true},
		{`{"pele":{"version":"1.13.0","commit":"3a2f075ee0c3d914f0fad3545fc0f193693975ac","arch":"x64","node":"v26.0.0"},"cases":[1]}`, true},
	} {
		if err := Check([]byte(c.json)); (err == nil) != c.ok {
			t.Errorf("Check(%s) = %v", c.json, err)
		}
	}
}

func TestNumbers(t *testing.T) {
	for _, v := range []float64{0, math.Copysign(0, -1), 1.5, -2, math.NaN(), math.Inf(1), math.Inf(-1), 1e300} {
		raw, err := json.Marshal(Number(v))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Float(raw)
		if err != nil {
			t.Fatal(err)
		}
		if math.Float64bits(got) != math.Float64bits(v) && !(math.IsNaN(got) && math.IsNaN(v)) {
			t.Errorf("Float(%s) = %v, not %v", raw, got, v)
		}
	}
	if _, err := Float(json.RawMessage(`{"$n":"x"}`)); err == nil {
		t.Error(`Float({"$n":"x"}) is no error`)
	}
}
