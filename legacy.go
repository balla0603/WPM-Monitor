package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const legacyModern = "legacy-v1.2-v1.3"

func importOtherLegacy(s *Store, dir, local, roaming string) error {
	for _, src := range []struct{ id, path string }{
		{"legacy-v1.1", filepath.Join(local, "WPM Monitor 1.1", "statistics.json")},
		{"legacy-v2-portable", filepath.Join(roaming, "WPM Monitor v2", "daily.json")},
		{"legacy-v1.0-csv", filepath.Join(local, "WPM Monitor", "daily.csv")},
	} {
		b, err := os.ReadFile(src.path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		fingerprint := fmt.Sprintf("%x", sha256.Sum256(b))
		if a := s.Archives[src.id]; a != nil && a.Fingerprint == fingerprint {
			continue
		}
		a, err := decodeOtherLegacy(src.id, b)
		if err != nil {
			return fmt.Errorf("%s import: %w", src.id, err)
		}
		if err = writeSnapshot(filepath.Join(dir, src.id+"-"+fingerprint+filepath.Ext(src.path)), b); err != nil {
			return err
		}
		if previous := s.Archives[src.id]; previous != nil {
			for date, d := range previous.Days {
				if a.Days[date] == nil {
					a.Days[date] = d
				}
			}
		}
		a.Fingerprint = fingerprint
		s.Archives[src.id] = a
	}
	return nil
}

func decodeOtherLegacy(id string, b []byte) (*LegacyDataset, error) {
	a := &LegacyDataset{Days: map[string]*Day{}}
	if id == "legacy-v1.0-csv" {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
		rows, err := r.ReadAll()
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("empty CSV")
		}
		if len(rows[0]) != 4 || rows[0][0] != "date" || rows[0][1] != "keys" || rows[0][2] != "active_seconds" || rows[0][3] != "monitored_seconds" {
			return nil, fmt.Errorf("unsupported CSV columns")
		}
		for _, row := range rows[1:] {
			if _, err = time.Parse("2006-01-02", row[0]); err != nil {
				return nil, err
			}
			keys, e := strconv.ParseInt(row[1], 10, 64)
			if e != nil || keys < 0 {
				return nil, fmt.Errorf("invalid keys")
			}
			seconds, e := strconv.ParseFloat(row[2], 64)
			if e != nil || seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
				return nil, fmt.Errorf("invalid active seconds")
			}
			observed, e := strconv.ParseFloat(row[3], 64)
			if e != nil || observed < 0 || math.IsNaN(observed) || math.IsInf(observed, 0) {
				return nil, fmt.Errorf("invalid monitored seconds")
			}
			if a.Days[row[0]] != nil {
				return nil, fmt.Errorf("duplicate daily row")
			}
			a.Days[row[0]] = &Day{Keys: keys, Active: seconds, Observed: observed}
		}
		return a, nil // No confirmed numerator or corrections exist in this format.
	}
	var old struct {
		Days map[string]struct {
			Keys, Back, BackRepeat, Delete, DeleteRepeat, Word, CtrlBack, Undo, Repeat, TimedKeys, TimedBack int64
			Active, Peak, Observed                                                                           float64
			Samples                                                                                          []int64
		}
	}
	if err := json.Unmarshal(b, &old); err != nil {
		return nil, err
	}
	if old.Days == nil {
		return nil, fmt.Errorf("missing daily aggregates")
	}
	if id != "legacy-v1.1" && id != "legacy-v2-portable" {
		return nil, fmt.Errorf("unsupported legacy format")
	}
	a.CorrectionsAvailable = true
	a.SpeedAvailable = id == "legacy-v2-portable"
	if a.SpeedAvailable {
		a.HistogramCap = 100
	}
	for date, o := range old.Days {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return nil, err
		}
		d := &Day{Keys: o.Keys, Backspace: o.Back, Delete: o.Delete, DeleteRepeat: o.DeleteRepeat, WordDelete: o.Word + o.CtrlBack, Undo: o.Undo, Repeat: o.Repeat + o.BackRepeat, Active: o.Active, Peak: o.Peak, Observed: o.Observed}
		if a.SpeedAvailable {
			d.SpeedKeys = o.TimedKeys
			d.SpeedCorrections = o.TimedBack
			if len(o.Samples) > 101 {
				return nil, fmt.Errorf("unsupported histogram length")
			}
			copy(d.Samples[:], o.Samples)
		}
		a.Days[date] = d
	}
	return a, nil
}
