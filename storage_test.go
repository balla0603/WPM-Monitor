package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyMigrationPreservesBytesAndSeparatesMetrics(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "old.json")
	dir := filepath.Join(root, "new")
	original := []byte(`{"Days":{"2026-11-25":{"Keys":100,"SpeedKeys":100,"Active":10,"Peak":120}},"Idle":2,"English":true,"Dark":true,"WidgetX":42}`)
	if e := os.WriteFile(legacy, original, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := loadStore(dir, legacy)
	if e != nil {
		t.Fatal(e)
	}
	if len(s.Days) != 0 || s.LegacyDays["2026-11-25"].Keys != 100 || !s.English || s.Idle != 2 || s.WidgetX != 42 {
		t.Fatal("migration")
	}
	s.day("2026-11-25").Keys = 3
	if e = saveStore(dir, &s); e != nil {
		t.Fatal(e)
	}
	// Replacement save must also work on Windows.
	s.day("2026-11-25").Keys = 4
	if e = saveStore(dir, &s); e != nil {
		t.Fatal(e)
	}
	s, e = loadStore(dir, legacy)
	if e != nil {
		t.Fatal(e)
	}
	if s.Days["2026-11-25"].Keys != 4 || s.LegacyDays["2026-11-25"].Keys != 100 {
		t.Fatal("datasets combined")
	}
	for _, p := range []string{legacy, filepath.Join(dir, "legacy-v1.2-v1.3-statistics.json")} {
		b, e := os.ReadFile(p)
		if e != nil || !bytes.Equal(b, original) {
			t.Fatal("legacy bytes changed", p, e)
		}
	}
}
func TestCorruptOrFutureDataIsNotOverwritten(t *testing.T) {
	for _, raw := range []string{`bad json`, `{"Schema":99,"Metric":"future","Days":{},"Idle":1}`, `{"Schema":2,"Metric":"interval-v2","Days":{"d":null},"Idle":1}`} {
		dir := t.TempDir()
		p := filepath.Join(dir, "statistics.json")
		os.WriteFile(p, []byte(raw), 0600)
		if _, e := loadStore(dir, ""); e == nil {
			t.Fatal("bad data accepted")
		}
		b, _ := os.ReadFile(p)
		if string(b) != raw {
			t.Fatal("bad data replaced")
		}
	}
}
func TestPersistenceContainsAggregatesOnly(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	var input InputState
	for i := 0; i < 100; i++ {
		input.input(1, 30, 65, 0)
		input.input(1, 30, 65, 1)
		tr.event("d", float64(i)*.2, 0)
	}
	dir := t.TempDir()
	if e := saveStore(dir, &s); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "statistics.json"))
	var obj map[string]json.RawMessage
	if e := json.Unmarshal(b, &obj); e != nil {
		t.Fatal(e)
	}
	allowed := map[string]bool{"Schema": true, "Metric": true, "Days": true, "LegacyDays": true, "LegacyFingerprint": true, "Archives": true, "Idle": true, "English": true, "Dark": true, "WidgetHidden": true, "WidgetPosition": true, "WidgetX": true, "WidgetY": true}
	for key := range obj {
		if !allowed[key] {
			t.Fatal("unexpected persisted field", key)
		}
	}
	for _, forbidden := range [][]byte{[]byte("recent"), []byte("held"), []byte("Scan"), []byte("virtual"), []byte("Event"), []byte("lastText")} {
		if bytes.Contains(b, forbidden) {
			t.Fatal("transient input state persisted")
		}
	}
}
func TestIsolatedStorageSkipsLegacy(t *testing.T) {
	s, e := loadStore(t.TempDir(), "")
	if e != nil || len(s.LegacyDays) != 0 || s.Schema != schemaVersion {
		t.Fatal(e)
	}
}

func TestLegacyRefreshIsIdempotentAndPreservesNewMetrics(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "old.json")
	dir := filepath.Join(root, "new")
	write := func(keys int) {
		t.Helper()
		b := fmt.Sprintf(`{"Days":{"2026-11-25":{"Keys":%d}},"Idle":2,"Dark":true}`, keys)
		if e := os.WriteFile(source, []byte(b), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(100)
	s, e := loadStore(dir, source)
	if e != nil {
		t.Fatal(e)
	}
	s.day("2026-11-25").Keys = 30
	s.Idle = 1
	s.Dark = false
	if e = saveStore(dir, &s); e != nil {
		t.Fatal(e)
	}
	write(150)
	for i := 0; i < 3; i++ {
		s, e = loadStore(dir, source)
		if e != nil {
			t.Fatal(e)
		}
		if s.LegacyDays["2026-11-25"].Keys != 150 || s.Days["2026-11-25"].Keys != 30 || s.Idle != 1 || s.Dark {
			t.Fatal("refresh merged totals or replaced new settings")
		}
		if e = saveStore(dir, &s); e != nil {
			t.Fatal(e)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "legacy-v1.2-v1.3-*.json"))
	if len(files) != 3 {
		t.Fatal("expected first snapshot plus two fingerprinted snapshots", len(files))
	}
}
