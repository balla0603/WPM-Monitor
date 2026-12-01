package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
)

func (s *Store) dataset(id string) (map[string]*Day, bool, bool, int) {
	if id == metricVersion {
		return s.Days, true, true, 300
	}
	if id == legacyModern {
		return s.LegacyDays, true, true, 300
	}
	if a := s.Archives[id]; a != nil {
		return a.Days, a.SpeedAvailable, a.CorrectionsAvailable, a.HistogramCap
	}
	return map[string]*Day{}, false, false, 0
}
func datasetDates(days map[string]*Day) []string {
	dates := make([]string, 0, len(days))
	for date := range days {
		dates = append(dates, date)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	return dates
}
func writeDatasetCSV(out io.Writer, s *Store, id string) error {
	days, speedOK, correctionsOK, cap := s.dataset(id)
	w := csv.NewWriter(out)
	if err := w.Write([]string{"Date", "Metric_version", "Keys", "Backspace", "Repeated_Backspace", "Delete", "Repeated_Delete", "Ctrl_Backspace", "Undo", "Text_auto_repeat_excluded", "Speed_input_keys", "Speed_backspaces", "Active_seconds", "Active_HH_MM_SS", "Legacy_observed_seconds", "Speed_valid", "Gross_WPM", "Estimated_net_WPM", "Backspaces_per_100_input_keys", "Sample_count", "Median_WPM", "P90_WPM", "Peak_WPM", "Sample_basis", "Peak_basis", "Histogram_overflow_WPM", "Rhythm_valid", "Rhythm_WPM", "Rhythm_accepted_intervals", "Rhythm_total_intervals", "Rhythm_accepted_seconds", "Rhythm_cutoff_seconds", "Rhythm_retained_fraction", "Median_IKI_ms_approx", "Threshold_interval_counts_0.5s_to_5s", "Threshold_seconds_0.5s_to_5s"}); err != nil {
		return err
	}
	f := func(x float64, ok bool) string {
		if !ok {
			return ""
		}
		return fmt.Sprintf("%.6f", x)
	}
	n := func(x int64, ok bool) string {
		if !ok {
			return ""
		}
		return fmt.Sprint(x)
	}
	for _, date := range datasetDates(days) {
		d := days[date]
		r := d.rhythm()
		modern := id == metricVersion
		valid := speedOK && d.Active >= 1 && d.SpeedKeys >= 5
		if modern {
			valid = d.valid()
		}
		sampleBasis, peakBasis := "legacy-source-defined", "legacy-source-defined"
		if id == legacyModern {
			sampleBasis = "legacy-block >=2s >=5 keys"
			peakBasis = "legacy-block >=10s"
		}
		if modern {
			sampleBasis = "non-overlapping full 10s >=20 keys"
			peakBasis = "sliding full 10s >=20 keys"
		}
		if !speedOK {
			sampleBasis = "unavailable"
			peakBasis = "unavailable"
		}
		row := []string{date, id, fmt.Sprint(d.Keys), n(d.Backspace, correctionsOK), n(d.Repeat, correctionsOK), n(d.Delete, correctionsOK), n(d.DeleteRepeat, correctionsOK), n(d.WordDelete, correctionsOK), n(d.Undo, correctionsOK), n(d.TextRepeat, modern), n(d.SpeedKeys, speedOK), n(d.SpeedCorrections, speedOK && correctionsOK), f(d.Active, true), durationText(d.Active), f(d.Observed, !modern && id != legacyModern), fmt.Sprint(valid), f(gross(d.SpeedKeys, d.Active), valid), f(net(d.SpeedKeys, d.SpeedCorrections, d.Active), valid && correctionsOK), f(correctionRate(d.Keys, d.Backspace+d.Repeat), correctionsOK && d.Keys > 0), n(d.sampleCount(), cap > 0), f(d.quantile(.5), cap > 0 && d.sampleCount() > 0), f(d.quantile(.9), cap > 0 && d.sampleCount() > 0), f(d.Peak, speedOK && d.Peak > 0), sampleBasis, peakBasis, fmt.Sprint(cap), fmt.Sprint(modern && r.Valid), f(r.WPM, modern && r.Valid), n(r.Count, modern), n(r.Total, modern), f(r.Seconds, modern), f(r.Cutoff, modern && r.Total > 0), f(r.Retained, modern && r.Total > 0), f(r.MedianMS, modern && r.Total > 0), "", ""}
		if modern {
			row[len(row)-2] = fmt.Sprint(d.ThresholdIntervals)
			row[len(row)-1] = fmt.Sprint(d.ThresholdSeconds)
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
