package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func decodeStore(b []byte, legacy bool) (Store, error) {
	var s Store
	if err := json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	if s.Days == nil || s.Idle < .5 || s.Idle > 5 {
		return s, fmt.Errorf("invalid statistics/settings")
	}
	if !legacy && (s.Schema != schemaVersion || s.Metric != metricVersion) {
		return s, fmt.Errorf("unsupported metric schema: %d %q", s.Schema, s.Metric)
	}
	if legacy && s.Schema != 0 {
		return s, fmt.Errorf("unsupported legacy schema: %d", s.Schema)
	}
	if s.LegacyDays == nil {
		s.LegacyDays = map[string]*Day{}
	}
	if s.Archives == nil {
		s.Archives = map[string]*LegacyDataset{}
	}
	for key, d := range s.Days {
		if d == nil {
			return s, fmt.Errorf("null day %s", key)
		}
	}
	for key, d := range s.LegacyDays {
		if d == nil {
			return s, fmt.Errorf("null legacy day %s", key)
		}
	}
	for key, a := range s.Archives {
		if a == nil || a.Days == nil {
			return s, fmt.Errorf("invalid archive %s", key)
		}
		for date, d := range a.Days {
			if d == nil {
				return s, fmt.Errorf("null archive day %s", date)
			}
		}
	}
	return s, nil
}
func loadStore(dir, legacyPath string) (Store, error) {
	s := fresh()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return s, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "statistics.json"))
	newStore := os.IsNotExist(err)
	if err == nil {
		s, err = decodeStore(b, false)
		if err != nil {
			return s, err
		}
	} else if !os.IsNotExist(err) {
		return s, err
	}
	if legacyPath == "" {
		return s, nil
	}
	b, err = os.ReadFile(legacyPath)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(b))
	if fingerprint == s.LegacyFingerprint {
		return s, nil
	}
	legacy, err := decodeStore(b, true)
	if err != nil {
		return s, fmt.Errorf("legacy file was left unchanged: %w", err)
	}
	// Keep the first snapshot and every changed aggregate source. Never append
	// cumulative totals on re-import, which would double-count the same day.
	backup := filepath.Join(dir, "legacy-v1.2-v1.3-statistics.json")
	if _, e := os.Stat(backup); os.IsNotExist(e) {
		if e = writeSnapshot(backup, b); e != nil {
			return s, e
		}
	}
	if err = writeSnapshot(filepath.Join(dir, "legacy-v1.2-v1.3-"+fingerprint+".json"), b); err != nil {
		return s, err
	}
	if newStore {
		s.Idle = legacy.Idle
		s.English = legacy.English
		s.Dark = legacy.Dark
		s.WidgetHidden = legacy.WidgetHidden
		s.WidgetPosition = legacy.WidgetPosition
		s.WidgetX = legacy.WidgetX
		s.WidgetY = legacy.WidgetY
	}
	for date, d := range legacy.Days {
		s.LegacyDays[date] = d
	}
	s.LegacyFingerprint = fingerprint
	return s, nil
}

func writeSnapshot(path string, b []byte) error {
	if existing, err := os.ReadFile(path); err == nil {
		if sha256.Sum256(existing) != sha256.Sum256(b) {
			return fmt.Errorf("existing snapshot differs: %s", filepath.Base(path))
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func saveStore(dir string, s *Store) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	temp := filepath.Join(dir, "statistics.tmp")
	f, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp, filepath.Join(dir, "statistics.json"))
}
