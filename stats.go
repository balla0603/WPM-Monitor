package main

import (
	"fmt"
	"math"
	"time"
)

const schemaVersion = 2
const metricVersion = "interval-v2"
const windowSeconds = 10.0
const minimumKeys = 20
const minimumActive = 5.0

// Persisted data consists exclusively of daily sums and histograms.
type Day struct {
	Keys, Backspace, Delete, WordDelete, Undo, Repeat int64
	TextRepeat                                        int64
	DeleteRepeat                                      int64
	Observed                                          float64
	SpeedKeys, SpeedCorrections                       int64
	Active                                            float64
	Samples                                           [301]int64
	Peak                                              float64
	PeakWindows                                       int64
	IKI                                               [501]int64   // 10 ms bins, up to the fixed 5 s rhythm ceiling
	IKISeconds                                        [501]float64 // exact sums; rates never use bucket midpoints
	ThresholdIntervals                                [10]int64
	ThresholdSeconds                                  [10]float64
}
type Store struct {
	Schema                       int
	Metric                       string
	Days                         map[string]*Day
	LegacyDays                   map[string]*Day
	LegacyFingerprint            string
	Archives                     map[string]*LegacyDataset
	Idle                         float64
	English, Dark                bool
	WidgetHidden, WidgetPosition bool
	WidgetX, WidgetY             int
}

type LegacyDataset struct {
	Days                                 map[string]*Day
	Fingerprint                          string
	SpeedAvailable, CorrectionsAvailable bool
	HistogramCap                         int
}

func fresh() Store {
	return Store{Schema: schemaVersion, Metric: metricVersion, Days: map[string]*Day{}, LegacyDays: map[string]*Day{}, Archives: map[string]*LegacyDataset{}, Idle: 1}
}
func (s *Store) day(k string) *Day {
	if s.Days == nil {
		s.Days = map[string]*Day{}
	}
	if s.Days[k] == nil {
		s.Days[k] = &Day{}
	}
	return s.Days[k]
}
func gross(k int64, seconds float64) float64 {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) || k <= 0 {
		return 0
	}
	return float64(k) * 12 / seconds
}
func net(k, c int64, seconds float64) float64 { return gross(max(0, k-max(0, c)), seconds) }

// A correction ratio is not accuracy: output text and actual deletions are unknown.
func correctionRate(k, c int64) float64 {
	if k <= 0 {
		return 0
	}
	return float64(c) * 100 / float64(k)
}
func (d *Day) valid() bool { return d.Active >= minimumActive && d.SpeedKeys >= minimumKeys }
func (d *Day) sampleCount() (n int64) {
	for _, v := range d.Samples {
		n += v
	}
	return
}
func (d *Day) add(b *Day) {
	d.Keys += b.Keys
	d.Backspace += b.Backspace
	d.Delete += b.Delete
	d.WordDelete += b.WordDelete
	d.Undo += b.Undo
	d.Repeat += b.Repeat
	d.TextRepeat += b.TextRepeat
	d.DeleteRepeat += b.DeleteRepeat
	d.Observed += b.Observed
	d.SpeedKeys += b.SpeedKeys
	d.SpeedCorrections += b.SpeedCorrections
	d.Active += b.Active
	for i, v := range b.Samples {
		d.Samples[i] += v
	}
	for i, v := range b.IKI {
		d.IKI[i] += v
		d.IKISeconds[i] += b.IKISeconds[i]
	}
	for i, v := range b.ThresholdIntervals {
		d.ThresholdIntervals[i] += v
		d.ThresholdSeconds[i] += b.ThresholdSeconds[i]
	}
	d.Peak = math.Max(d.Peak, b.Peak)
	d.PeakWindows += b.PeakWindows
}
func (d *Day) quantile(q float64) float64 {
	n := d.sampleCount()
	if n == 0 {
		return 0
	}
	target := max(int64(1), int64(math.Ceil(q*float64(n))))
	var sum int64
	for i, v := range d.Samples {
		sum += v
		if sum >= target {
			return float64(i)
		}
	}
	return 0
}
func (s *Store) aggregate(n int, now time.Time) Day {
	var d Day
	for i := 0; i < n; i++ {
		if x := s.Days[now.AddDate(0, 0, -i).Format("2006-01-02")]; x != nil {
			d.add(x)
		}
	}
	return d
}

type Rhythm struct {
	WPM, MedianMS, Cutoff, Seconds, Retained float64
	Count, Total                             int64
	Valid                                    bool
}

func (d *Day) rhythm() Rhythm {
	var r Rhythm
	for _, n := range d.IKI {
		r.Total += n
	}
	if r.Total == 0 {
		return r
	}
	var accum int64
	medianBin := 0
	for i, n := range d.IKI {
		accum += n
		if accum >= (r.Total+1)/2 {
			medianBin = i
			break
		}
	}
	r.MedianMS = (float64(medianBin) + .5) * 10
	r.Cutoff = math.Min(5, math.Max(.5, 3*r.MedianMS/1000))
	// Whole bins only, with the entire final 5 s bucket included.
	limit := min(501, int(math.Ceil(r.Cutoff*100)))
	if r.Cutoff >= 5 {
		limit = 501
	}
	for i := 0; i < limit; i++ {
		r.Count += d.IKI[i]
		r.Seconds += d.IKISeconds[i]
	}
	r.Retained = float64(r.Count) / float64(r.Total)
	r.WPM = gross(r.Count, r.Seconds)
	r.Valid = r.Count >= 30 && r.Seconds >= 5 && r.Retained >= .7 && r.WPM <= 400 && r.MedianMS >= 30
	return r
}

// Anonymous count timestamps exist only in a bounded 10-second RAM window.
// There are no characters, virtual-key codes, scan codes, or serialized events.
type Event struct {
	T         float64
	Key, Corr int64
}
type Tracker struct {
	S                         *Store
	date                      string
	last, lastText            float64
	previousText, hasPrevious bool
	connected                 bool
	burstStart, sampleEnd     float64
	sampleKeys                int64
	recent                    []Event
	windowOverflow            bool
}

func (t *Tracker) reset() {
	t.date = ""
	t.connected = false
	t.hasPrevious = false
	t.previousText = false
	t.recent = nil
	t.sampleKeys = 0
	t.windowOverflow = false
}
func (t *Tracker) closeSample(d *Day) {
	if t.sampleKeys >= minimumKeys {
		bucket := min(300, int(math.Round(gross(t.sampleKeys, windowSeconds))))
		d.Samples[bucket]++
	}
	t.sampleKeys = 0
	t.sampleEnd += windowSeconds
}
func (t *Tracker) prune(now float64) {
	j := 0
	for j < len(t.recent) && t.recent[j].T <= now-windowSeconds+1e-9 {
		j++
	}
	if j > 0 {
		copy(t.recent, t.recent[j:])
		t.recent = t.recent[:len(t.recent)-j]
	}
}
func (t *Tracker) windowCounts(now float64) (k, c int64) {
	for _, e := range t.recent {
		if e.T > now-windowSeconds+1e-9 && e.T <= now {
			k += e.Key
			c += e.Corr
		}
	}
	return
}

// kind: text, backspace, delete, word-delete, undo, repeated-backspace, text-repeat.
func (t *Tracker) event(date string, now float64, kind int) {
	if math.IsNaN(now) || math.IsInf(now, 0) || now < 0 || kind < 0 || kind > 6 {
		return
	}
	if t.date != "" && t.date != date {
		t.reset()
	}
	d := t.S.day(date)
	e := Event{T: now}
	switch kind {
	case 0:
		d.Keys++
		e.Key = 1
	case 1:
		d.Backspace++
		e.Corr = 1
	case 2:
		d.Delete++
	case 3:
		d.WordDelete++
	case 4:
		d.Undo++
	case 5:
		d.Repeat++
		e.Corr = 1
	case 6:
		d.TextRepeat++
	}
	// Unknown-size editing and auto-repeat interrupt timing; never guess their size.
	if kind == 2 || kind == 3 || kind == 4 || kind == 6 {
		t.reset()
		return
	}
	if t.hasPrevious && now < t.last {
		t.reset()
		return
	}
	// Rhythm uses direct physical text-to-text intervals and a fixed 5 s ceiling,
	// independent of the user's daily-session threshold. Backspace breaks the pair.
	if kind == 0 && t.hasPrevious && t.previousText {
		gap := now - t.lastText
		if gap >= 0 && gap <= 5 {
			idx := min(500, int(math.Floor(gap*100+1e-8)))
			d.IKI[idx]++
			d.IKISeconds[idx] += gap
		}
	}
	t.previousText = kind == 0
	t.lastText = now
	t.hasPrevious = true
	gap := now - t.last
	if !t.connected || gap > t.S.Idle {
		t.connected = true
		t.date = date
		t.burstStart = now
		t.sampleEnd = now + windowSeconds
		t.sampleKeys = 0
		t.recent = nil
		t.windowOverflow = false
	} else {
		// The first eligible window can end between two input arrivals. Once
		// this connected interval confirms the boundary, consider it before
		// pruning old events. Later maxima occur at event arrivals.
		boundary := t.burstStart + windowSeconds
		if t.last < boundary-1e-9 && now > boundary+1e-9 && !t.windowOverflow {
			keys, _ := t.windowCounts(boundary)
			if keys >= minimumKeys {
				d.Peak = math.Max(d.Peak, gross(keys, windowSeconds))
				d.PeakWindows++
			}
		}
		// One right-endpoint credit per confirmed interval. The first event is
		// counted in physical totals, never added to the speed numerator.
		d.Active += gap
		d.SpeedKeys += e.Key
		d.SpeedCorrections += e.Corr
		idx := min(9, max(0, int(math.Round(t.S.Idle*2))-1))
		d.ThresholdIntervals[idx]++
		d.ThresholdSeconds[idx] += gap
		for now > t.sampleEnd+1e-9 {
			t.closeSample(d)
		}
		t.sampleKeys += e.Key
		if now >= t.sampleEnd-1e-9 {
			t.closeSample(d)
		}
	}
	t.last = now
	t.date = date
	t.prune(now)
	if len(t.recent) >= 10000 {
		t.windowOverflow = true
		t.recent = nil
	}
	t.recent = append(t.recent, e)
	if now-t.burstStart >= windowSeconds-1e-9 && !t.windowOverflow {
		k, _ := t.windowCounts(now)
		if k >= minimumKeys {
			d.Peak = math.Max(d.Peak, gross(k, windowSeconds))
			d.PeakWindows++
		}
	}
}
func (t *Tracker) tick(now float64, date string) {
	if date != t.date && t.date != "" {
		t.reset()
		return
	}
	if t.connected && now-t.last > t.S.Idle {
		t.connected = false
		t.recent = nil
		t.sampleKeys = 0
	}
	t.prune(now)
}
func (t *Tracker) live(now float64) (float64, float64) {
	if !t.connected || now-t.last > t.S.Idle || now < t.last || now-t.burstStart < windowSeconds || t.windowOverflow {
		return 0, 0
	}
	k, c := t.windowCounts(now)
	if k < minimumKeys {
		return 0, 0
	}
	return gross(k, windowSeconds), net(k, c, windowSeconds)
}

// Display duration without wrapping at 24 hours; retain precise seconds for calculations.
func durationText(seconds float64) string {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		seconds = 0
	}
	n := int64(seconds)
	return fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60)
}

// Trend navigation uses calendar dates rather than elapsed local hours (DST safe).
func trendLimit(s *Store, period int, now time.Time) int {
	today, _ := time.Parse("2006-01-02", now.Format("2006-01-02"))
	oldest := today
	for key := range s.Days {
		if d, err := time.Parse("2006-01-02", key); err == nil && d.Before(oldest) {
			oldest = d
		}
	}
	return max(0, int(today.Sub(oldest)/(24*time.Hour))-period+1)
}
func trendClamp(offset, limit int) int { return min(max(offset, 0), max(limit, 0)) }
func trendDrag(initial, dx, width, period, limit int) int {
	if width <= 0 || period < 2 {
		return trendClamp(initial, limit)
	}
	return trendClamp(initial+int(math.Round(float64(dx)*float64(period-1)/float64(width))), limit)
}
func trendScrollOffset(x, left, width, limit int) int {
	if width <= 0 || limit <= 0 {
		return 0
	}
	return trendClamp(int(math.Round(float64(left+width-x)*float64(limit)/float64(width))), limit)
}

// SpeedReading keeps only the last valid aggregate, never key identities.
type SpeedReading struct {
	Last  float64
	state string
}

func (r *SpeedReading) update(v float64, active, running bool) {
	if !running {
		r.state = "paused"
		return
	}
	if active && v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
		r.Last = v
		r.state = "live"
		return
	}
	if active {
		r.state = "warmup"
	} else {
		r.state = "idle"
	}
}
func (r SpeedReading) value() string {
	if r.Last <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", r.Last)
}
