// Package fixture reads the fixtures pele-oracle writes from Pele, for the tests to compare
// with: JSON, gzipped, one for each of its suites, with the numbers in them as the oracle
// writes them. fixtures.toml pins a release of pele-oracle, and ./scripts/fixtures.sh
// downloads its fixtures into testdata/pele/<tag>. Where LIMU_FIXTURES is set, the fixtures
// are read from that folder instead, as a local pele-oracle writes them.
package fixture

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Origin is the version of Pele a fixture was written from, as the oracle records it, with
// the architecture and the version of Node that ran it.
type Origin struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Arch    string `json:"arch"`
	Node    string `json:"node"`
}

// Pinned is the version of Pele limu follows; every fixture is written from it. Its Arch and
// Node are not compared, as the oracle runs only on arm64 and a fixture holds what Pele makes
// of its cases whichever Node runs it.
var Pinned = Origin{Version: "1.13.0", Commit: "3a2f075ee0c3d914f0fad3545fc0f193693975ac"}

// errAbsent is the error of a folder of fixtures that was not downloaded.
var errAbsent = errors.New("the fixtures are not downloaded")

// pinned is the value of a key of fixtures.toml, and the folder that holds the file, which
// is the nearest one above the test that does.
func pinned(key string) (value, root string, err error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "fixtures.toml"))
		if err == nil {
			for line := range strings.Lines(string(data)) {
				if v, ok := strings.CutPrefix(strings.TrimSpace(line), key+" = \""); ok && strings.HasSuffix(v, "\"") {
					return strings.TrimSuffix(v, "\""), dir, nil
				}
			}
			return "", "", fmt.Errorf("no %s in %s", key, filepath.Join(dir, "fixtures.toml"))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", errors.New("no fixtures.toml above the test")
		}
		dir = parent
	}
}

// dir is the folder the fixtures are read from: LIMU_FIXTURES where it is set, and otherwise
// the folder of the release fixtures.toml pins. Where that folder is not there, as in a copy
// of the module that is not a checkout, or in one ./scripts/fixtures.sh has not run in, the
// error is errAbsent.
func dir() (string, error) {
	if d := os.Getenv("LIMU_FIXTURES"); d != "" {
		return d, nil
	}
	tag, root, err := pinned("tag")
	if err != nil {
		return "", err
	}
	d := filepath.Join(root, "testdata", "pele", tag)
	if _, err := os.Stat(d); err != nil {
		return "", fmt.Errorf("%w: %s holds none of pele-oracle %s; ./scripts/fixtures.sh downloads them", errAbsent, filepath.Dir(d), tag)
	}
	return d, nil
}

// Dir is the folder the fixtures are read from. It skips the test where the fixtures are not
// downloaded, and fails it where the folder cannot be told.
func Dir(t testing.TB) string {
	t.Helper()
	d, err := dir()
	if errors.Is(err, errAbsent) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Read is the JSON of the fixture at path, which is kept as path + ".gz".
func Read(path string) ([]byte, error) {
	data, err := os.ReadFile(path + ".gz")
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// Check says what is wrong with the JSON of a fixture, if anything: that it was written from
// another version of Pele than the pinned one, or that a list at its top level is empty, as
// one would be if the suite that writes it found no cases.
func Check(data []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return err
	}
	var origin Origin
	if err := json.Unmarshal(top["pele"], &origin); err != nil {
		return fmt.Errorf("no origin: %v", err)
	}
	if origin.Version != Pinned.Version || origin.Commit != Pinned.Commit {
		return fmt.Errorf("written from Pele %s, commit %s, not %s, commit %s", origin.Version, origin.Commit, Pinned.Version, Pinned.Commit)
	}
	for key, raw := range top {
		raw = bytes.TrimSpace(raw)
		if len(raw) > 0 && raw[0] == '[' && len(bytes.TrimSpace(raw[1:])) == 1 {
			return fmt.Errorf("%s holds no cases", key)
		}
	}
	return nil
}

// load reads the fixture at path into v, after Check finds nothing wrong with it.
func load(path string, v any) error {
	data, err := Read(path)
	if err != nil {
		return err
	}
	if err := Check(data); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	return json.Unmarshal(data, v)
}

// Load reads the fixture of a suite of pele-oracle, as "svg" or "flowchart-render", into v,
// after Check finds nothing wrong with it. It skips the test where the fixtures are not
// downloaded, and fails it where the fixture cannot be read.
func Load(t testing.TB, name string, v any) {
	t.Helper()
	if err := load(filepath.Join(Dir(t), name+".json"), v); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%v; the fixtures of fixtures.toml's release, or of LIMU_FIXTURES, hold no %s", err, name)
		}
		t.Fatal(err)
	}
}

// Number is a number as the oracle's enc writes it: as itself, or as {"$n": …} where JSON
// has no word for it, NaN, the infinities and negative zero.
func Number(v float64) any {
	switch {
	case math.IsNaN(v):
		return map[string]any{"$n": "NaN"}
	case math.IsInf(v, 1):
		return map[string]any{"$n": "Infinity"}
	case math.IsInf(v, -1):
		return map[string]any{"$n": "-Infinity"}
	case v == 0 && math.Signbit(v):
		return map[string]any{"$n": "-0"}
	}
	return v
}

// Float reads a number as the oracle's enc writes it.
func Float(raw json.RawMessage) (float64, error) {
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return f, nil
	}
	var tagged struct {
		N string `json:"$n"`
	}
	if err := json.Unmarshal(raw, &tagged); err != nil {
		return 0, err
	}
	switch tagged.N {
	case "NaN":
		return math.NaN(), nil
	case "Infinity":
		return math.Inf(1), nil
	case "-Infinity":
		return math.Inf(-1), nil
	case "-0":
		return math.Copysign(0, -1), nil
	}
	return 0, fmt.Errorf("not a number: %s", raw)
}

// FirstDiff is the index of the first line where a and b differ, or -1 where they are the
// same.
func FirstDiff(a, b []string) int {
	for i := range max(len(a), len(b)) {
		if i >= len(a) || i >= len(b) || a[i] != b[i] {
			return i
		}
	}
	return -1
}
