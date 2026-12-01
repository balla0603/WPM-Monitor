package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOlderFormatsRetainOnlyKnownMetrics(t *testing.T) {
	csv, err := decodeOtherLegacy("legacy-v1.0-csv", []byte("date,keys,active_seconds,monitored_seconds\n2026-11-24,392,132.322,295.830\n"))
	if err != nil {
		t.Fatal(err)
	}
	d := csv.Days["2026-11-24"]
	if d.Keys != 392 || d.Observed != 295.830 || d.SpeedKeys != 0 || csv.SpeedAvailable || csv.CorrectionsAvailable {
		t.Fatal("invented missing metrics")
	}
	v1, err := decodeOtherLegacy("legacy-v1.1", []byte(`{"Days":{"2026-11-24":{"Keys":25,"Back":3,"Word":2,"Repeat":1,"Active":8,"Samples":[10]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if v1.SpeedAvailable || v1.Days["2026-11-24"].WordDelete != 2 || !v1.CorrectionsAvailable || v1.Days["2026-11-24"].sampleCount() != 0 {
		t.Fatal("unverified v1.1 speed mapped")
	}
	v2, err := decodeOtherLegacy("legacy-v2-portable", []byte(`{"Days":{"2026-11-24":{"Keys":100,"Back":4,"BackRepeat":2,"TimedKeys":95,"TimedBack":5,"Delete":1,"DeleteRepeat":3,"CtrlBack":2,"Active":20,"Observed":300,"Samples":[0,2],"Peak":65}}}`))
	if err != nil {
		t.Fatal(err)
	}
	d = v2.Days["2026-11-24"]
	if !v2.SpeedAvailable || v2.HistogramCap != 100 || d.SpeedKeys != 95 || d.SpeedCorrections != 5 || d.Repeat != 2 || d.Delete != 1 || d.DeleteRepeat != 3 || d.Observed != 300 || d.sampleCount() != 2 {
		t.Fatal("portable mapping")
	}
}
func TestMultipleLegacySourcesAndDuplicateDateNeverAdded(t *testing.T) {
	root := t.TempDir()
	local := filepath.Join(root, "local")
	roaming := filepath.Join(root, "roaming")
	dest := filepath.Join(root, "new")
	for _, path := range []string{dest, filepath.Join(local, "WPM Monitor"), filepath.Join(local, "WPM Monitor 1.1"), filepath.Join(roaming, "WPM Monitor v2")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(local, "WPM Monitor", "daily.csv"), []byte("date,keys,active_seconds,monitored_seconds\n2026-11-24,400,100,200\n"), 0600)
	os.WriteFile(filepath.Join(local, "WPM Monitor 1.1", "statistics.json"), []byte(`{"Days":{"2026-11-24":{"Keys":20,"Active":8}}}`), 0600)
	os.WriteFile(filepath.Join(roaming, "WPM Monitor v2", "daily.json"), []byte(`{"Days":{"2026-11-24":{"Keys":1500,"TimedKeys":1400,"Active":400}}}`), 0600)
	s := fresh()
	s.day("2026-11-24").Keys = 10
	for i := 0; i < 2; i++ {
		if err := importOtherLegacy(&s, dest, local, roaming); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Archives) != 3 || s.Days["2026-11-24"].Keys != 10 || s.Archives["legacy-v2-portable"].Days["2026-11-24"].Keys != 1500 {
		t.Fatal("overlap or reimport combined counts")
	}
	files, _ := filepath.Glob(filepath.Join(dest, "legacy-*"))
	if len(files) != 3 {
		t.Fatal("idempotent snapshot", len(files))
	}
}
func TestLegacyCSVRejectsAmbiguousOrInvalidRecords(t *testing.T) {
	for _, raw := range []string{"date,keys,active_seconds\n2026-11-24,1,2\n", "date,keys,active_seconds,monitored_seconds\n2026-11-24,1,NaN,2\n", "date,keys,active_seconds,monitored_seconds\n2026-11-24,1,2,3\n2026-11-24,5,6,7\n"} {
		if _, err := decodeOtherLegacy("legacy-v1.0-csv", []byte(raw)); err == nil {
			t.Fatal("invalid legacy CSV accepted")
		}
	}
	if _, err := decodeOtherLegacy("unrecognized", []byte(`{"Days":{}}`)); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatal(err)
	}
}
