package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cubelog-concrete-cube-test-register/internal/cube"
)

func TestDamagedFilesAreRefusedNotOpenedEmpty(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"empty":   "",
		"cut-off": `{"format":"cubelog-register-v1","entries":[{"v":"cubelog-entry-v1","seq":1,`,
		"object":  `{}`,
		"null":    `null`,
		"foreign": `{"format":"something-else","entries":[]}`,
	}
	for name, body := range cases {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s file opened", name)
		}
	}
	if s, err := OpenStore(filepath.Join(dir, "new.json")); err != nil || s == nil {
		t.Errorf("a missing file should start a new register: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.json")); err == nil {
		t.Error("opening created a file before anything was saved")
	}
}

func TestFailedSaveLeavesMemoryUnchanged(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(filepath.Join(dir, "sub", "reg.json"))
	if err != nil {
		t.Fatal(err)
	}
	set := cube.Set{ID: "A", Batch: "B", Location: "x", Standard: cube.IS456, Grade: 2500, Cast: cube.Today().AddDays(-1), Shape: "cube", Size: 150}
	if err := os.WriteFile(filepath.Join(dir, "sub"), []byte("a file where the folder should be"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(cube.Entry{Kind: cube.KindSet, Set: &set}, time.Now()); err == nil {
		t.Fatal("the save could not have worked")
	}
	s.Read(func(r *cube.Register) {
		if len(r.Entries) != 0 {
			t.Error("memory changed although the file was not saved")
		}
	})
}

func TestBrokenChainOpensButRefusesWrites(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "reg.json")
	s, _ := OpenStore(p)
	set := cube.Set{ID: "A", Batch: "B", Location: "x", Standard: cube.IS456, Grade: 2500, Cast: cube.Today().AddDays(-1), Shape: "cube", Size: 150}
	if _, err := s.Append(cube.Entry{Kind: cube.KindSet, Set: &set}, time.Now()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(raw), `"grade": 2500`, `"grade": 2000`, 1)), 0o600)
	s, err := OpenStore(p)
	if err != nil {
		t.Fatalf("a tampered file should open so the damage can be seen: %v", err)
	}
	set.ID = "B2"
	if _, err := s.Append(cube.Entry{Kind: cube.KindSet, Set: &set}, time.Now()); err == nil || !strings.Contains(err.Error(), "broken at entry 1") {
		t.Errorf("appended to a broken chain: %v", err)
	}
}

// A file whose chain is broken AND whose entries no longer replay used to open
// with every list empty ("no sets are registered"). It is refused instead.
func TestUnreplayableTamperedFileIsRefusedNotOpenedEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "reg.json")
	s, _ := OpenStore(p)
	set := cube.Set{ID: "A", Batch: "B", Location: "x", Standard: cube.IS456, Grade: 2500, Cast: cube.Today().AddDays(-1), Shape: "cube", Size: 150}
	if _, err := s.Append(cube.Entry{Kind: cube.KindSet, Set: &set}, time.Now()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(raw), `"standard": "IS456"`, `"standard": "BS8500"`, 1)), 0o600)
	_, err := OpenStore(p)
	if err == nil || !strings.Contains(err.Error(), "does not replay") || !strings.Contains(err.Error(), "breaks at entry 1") {
		t.Errorf("an unreplayable tampered file opened, or the message does not say why: %v", err)
	}
}

// IS 456 Table 8 note: the assumed SDs are for good site control and rise by
// 1 N/mm2 where it falls short. The figures screen must say so.
func TestAssumedSDCarriesTheTable8Note(t *testing.T) {
	raw, err := os.ReadFile("web/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "increase them by 1 N/mm") {
		t.Error("the acceptance figures screen does not carry the Table 8 site-control note")
	}
}
