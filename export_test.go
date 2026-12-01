package main

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestCSVMarksIncompatibleMetricsAndMissingValues(t *testing.T) {
	s := fresh()
	s.LegacyDays["2026-11-25"] = &Day{Keys: 100, SpeedKeys: 99, SpeedCorrections: 5, Active: 20, Peak: 60}
	s.Archives["legacy-v1.0-csv"] = &LegacyDataset{Days: map[string]*Day{"2026-11-24": {Keys: 392, Active: 132.322}}}
	tr := Tracker{S: &s}
	for i := 0; i <= 100; i++ {
		tr.event("2026-11-25", float64(i)*.2, 0)
	}
	for _, id := range []string{metricVersion, legacyModern, "legacy-v1.0-csv"} {
		var b bytes.Buffer
		if err := writeDatasetCSV(&b, &s, id); err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(&b).ReadAll()
		if err != nil || len(rows) != 2 {
			t.Fatal(rows, err)
		}
		values := map[string]string{}
		for i, key := range rows[0] {
			values[key] = rows[1][i]
		}
		if values["Metric_version"] != id {
			t.Fatal("missing version")
		}
		if id == metricVersion {
			if values["Gross_WPM"] != "60.000000" || values["Sample_count"] != "2" || !strings.Contains(values["Peak_basis"], "sliding") {
				t.Fatal(values)
			}
		} else if id == legacyModern {
			if strings.Contains(values["Peak_basis"], "sliding") || values["Rhythm_WPM"] != "" || values["Rhythm_total_intervals"] != "" {
				t.Fatal("legacy relabeled as modern")
			}
		} else if values["Gross_WPM"] != "" || values["Backspace"] != "" || values["Estimated_net_WPM"] != "" || values["Speed_valid"] != "false" {
			t.Fatal("invented unknown values")
		}
	}
}
