package main

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}
func TestNoIdleTailAndNoFirstKeyInflation(t *testing.T) {
	s := fresh()
	s.Idle = 3
	tr := Tracker{S: &s}
	for i := 0; i < 100; i++ {
		tr.event("d", float64(i)*10/99, 0)
	}
	d := s.day("d")
	near(t, d.Active, 10)
	near(t, gross(d.SpeedKeys, d.Active), 118.8)
	if d.Keys != 100 || d.SpeedKeys != 99 {
		t.Fatal(d.Keys, d.SpeedKeys)
	}
	tr.tick(13.1, "d")
	tr.tick(900, "d")
	near(t, d.Active, 10)
}
func TestSeparateBurstsHaveOneCreditPerInterval(t *testing.T) {
	s := fresh()
	s.Idle = 3
	tr := Tracker{S: &s}
	for _, v := range []float64{0, 1, 2, 10, 11, 12} {
		tr.event("d", v, 0)
	}
	d := s.day("d")
	near(t, d.Active, 4)
	if d.Keys != 6 || d.SpeedKeys != 4 {
		t.Fatal(d.Keys, d.SpeedKeys)
	}
	near(t, gross(d.SpeedKeys, d.Active), 12)
}
func TestShortSamplesNeverProduceDisplayOrPeak(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	for i := 0; i < 10; i++ {
		tr.event("d", float64(i)*.001, 0)
	}
	if s.day("d").valid() {
		t.Fatal("short daily sample")
	}
	g, n := tr.live(.01)
	near(t, g, 0)
	near(t, n, 0)
	if s.day("d").Peak != 0 || s.day("d").sampleCount() != 0 || s.day("d").rhythm().Valid {
		t.Fatal("short sample accepted")
	}
}
func TestBackspaceRepeatedAndUnknownEdits(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	for j, kind := range []int{1, 0, 1, 5, 0, 2, 0, 3, 0, 4, 0, 6, 0} {
		tr.event("d", float64(j)*.2, kind)
	}
	d := s.day("d")
	if d.Keys != 6 || d.Backspace != 2 || d.Repeat != 1 || d.Delete != 1 || d.WordDelete != 1 || d.Undo != 1 || d.TextRepeat != 1 {
		t.Fatalf("counts: %+v", d)
	}
	if d.SpeedKeys != 2 || d.SpeedCorrections != 2 {
		t.Fatal(d.SpeedKeys, d.SpeedCorrections)
	}
	near(t, net(d.SpeedKeys, d.SpeedCorrections, d.Active), 0)
	near(t, correctionRate(2, 5), 250) // Do not mislabel or silently cap correction ratio as accuracy.
	near(t, net(1, 8, 10), 0)
}
func TestPauseDateChangeAndOutOfOrder(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	tr.event("a", 0, 0)
	tr.event("a", .5, 0)
	tr.reset()
	tr.event("a", .7, 0)
	tr.event("b", 1, 0)
	tr.event("b", 1.5, 0)
	near(t, s.day("a").Active, .5)
	near(t, s.day("b").Active, .5)
	tr.event("b", 1.4, 0)
	tr.event("b", 1.4, 0)
	near(t, s.day("b").Active, .5)
	tr.tick(3, "b")
	g, _ := tr.live(3)
	near(t, g, 0)
}
func TestRhythmIndependentOfDailyThresholdAndConservative(t *testing.T) {
	for _, idle := range []float64{.5, 1, 5} {
		s := fresh()
		s.Idle = idle
		tr := Tracker{S: &s}
		now := 0.0
		tr.event("d", now, 0)
		for i := 0; i < 100; i++ {
			gap := .2
			if i == 50 {
				gap = 2
			}
			now += gap
			tr.event("d", now, 0)
		}
		r := s.day("d").rhythm()
		if !r.Valid || r.Count != 99 || r.Total != 100 {
			t.Fatalf("%+v", r)
		}
		near(t, r.WPM, 60)
		near(t, r.Retained, .99)
	}
	s := fresh()
	tr := Tracker{S: &s}
	for i := 0; i < 1000; i++ {
		tr.event("d", float64(i)*.01, 0)
	}
	if s.day("d").rhythm().Valid {
		t.Fatal("implausible <30 ms cadence accepted")
	}
}
func TestRhythmDoesNotCherryPickMinorityFastIntervals(t *testing.T) {
	d := Day{}
	d.IKI[20] = 30
	d.IKISeconds[20] = 6
	d.IKI[400] = 20
	d.IKISeconds[400] = 80
	r := d.rhythm()
	if r.Valid {
		t.Fatal("retained minority accepted", r)
	}
	near(t, r.Retained, .6)
}
func TestRhythmCorrectionsBreakTextPairs(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	tr.event("d", 0, 0)
	tr.event("d", .2, 1)
	tr.event("d", .4, 0)
	tr.event("d", .6, 0)
	if s.day("d").rhythm().Total != 1 {
		t.Fatal(s.day("d").rhythm())
	}
}
func TestSlidingPeakAgainstIndependentBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(41))
	s := fresh()
	s.Idle = 3
	tr := Tracker{S: &s}
	var events []Event
	now := 0.0
	start := 0.0
	want := 0.0
	for j := 0; j < 1600; j++ {
		gap := .03 + rng.Float64()*.4
		if j%173 == 0 && j > 0 {
			gap = 4
		}
		now += gap
		if j == 0 || gap > s.Idle {
			start = now
		}
		kind := 0
		if j%11 == 0 {
			kind = 1
		}
		tr.event("d", now, kind)
		e := Event{T: now}
		if kind == 0 {
			e.Key = 1
		}
		events = append(events, e)
		if now-start >= 10 {
			for _, end := range []float64{now, start + 10} {
				var k int64
				for _, a := range events {
					if a.T > end-10+1e-9 && a.T <= end {
						k += a.Key
					}
				}
				if k >= 20 {
					want = math.Max(want, float64(k)*1.2)
				}
			}
		}
		near(t, s.day("d").Peak, want)
	}
}

func TestSlidingPeakFirstCompleteBoundaryBetweenInputEvents(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	for i := 0; i < 100; i++ {
		tr.event("d", float64(i)*.1, 0)
	}
	tr.event("d", 10.5, 0)
	// At 10.0 s there are 99 keys in (0,10]; at 10.5 s only 95.
	// The qualifying boundary must be considered even without an event there.
	near(t, s.day("d").Peak, 118.8)
	if s.day("d").sampleCount() != 1 {
		t.Fatal("complete block not retained")
	}
}
func TestFixedWindowBoundaryAndLiveSameBasis(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	for j := 0; j <= 100; j++ {
		tr.event("d", float64(j)*.2, 0)
	}
	d := s.day("d")
	near(t, d.Peak, 60)
	near(t, gross(d.SpeedKeys, d.Active), 60)
	if d.sampleCount() != 2 {
		t.Fatal(d.sampleCount())
	}
	near(t, d.quantile(.5), 60)
	g, n := tr.live(20)
	near(t, g, 60)
	near(t, n, 60)
	tr.tick(40, "d")
	g, _ = tr.live(40)
	near(t, g, 0)
	near(t, d.Peak, 60)
}
func TestAggregateRhythmUsesIntervalSumsNotAverageOfRates(t *testing.T) {
	a := Day{}
	a.IKI[20] = 50
	a.IKISeconds[20] = 10
	b := Day{}
	b.IKI[40] = 50
	b.IKISeconds[40] = 20
	a.add(&b)
	r := a.rhythm()
	if !r.Valid {
		t.Fatal(r)
	}
	near(t, r.WPM, 40)
}
func TestInvalidTimesIgnoredAndBoundedWindow(t *testing.T) {
	s := fresh()
	tr := Tracker{S: &s}
	for _, now := range []float64{-1, math.NaN(), math.Inf(1)} {
		tr.event("d", now, 0)
	}
	if len(s.Days) != 0 {
		t.Fatal("invalid timestamp stored")
	}
	for i := 0; i < 11000; i++ {
		tr.event("d", float64(i)*.0005, 0)
	}
	if len(tr.recent) > 10000 {
		t.Fatal("unbounded anonymous window")
	}
}
func TestDurationText(t *testing.T) {
	for _, tc := range []struct {
		seconds float64
		want    string
	}{{0, "00:00:00"}, {35.9, "00:00:35"}, {86*60 + 35, "01:26:35"}, {25*3600 + 60, "25:01:00"}, {-1, "00:00:00"}} {
		if got := durationText(tc.seconds); got != tc.want {
			t.Errorf("durationText(%v)=%q want %q", tc.seconds, got, tc.want)
		}
	}
}

func TestTrendNavigation(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	s := fresh()
	if trendLimit(&s, 7, now) != 0 {
		t.Fatal("empty")
	}
	s.day("2026-10-01").Keys = 100
	s.day("2026-11-25").Keys = 20
	limit := trendLimit(&s, 7, now)
	if limit != 49 || trendLimit(&s, 30, now) != 26 {
		t.Fatal("limit", limit)
	}
	if trendDrag(0, 100, 600, 7, limit) != 1 || trendDrag(5, -200, 600, 7, limit) != 3 {
		t.Fatal("drag")
	}
	if trendDrag(0, -200, 600, 7, limit) != 0 || trendDrag(48, 600, 600, 7, limit) != 49 {
		t.Fatal("bounds")
	}
	if trendScrollOffset(100, 100, 500, limit) != limit || trendScrollOffset(600, 100, 500, limit) != 0 {
		t.Fatal("scrollbar")
	}
	if s.aggregate(7, now.AddDate(0, 0, -limit)).Keys != 100 {
		t.Fatal("historical aggregate")
	}
}

func TestSpeedReading(t *testing.T) {
	var r SpeedReading
	r.update(0, false, true)
	if r.value() != "—" || r.state != "idle" {
		t.Fatal(r)
	}
	r.update(78.25, true, true)
	if r.value() != "78.2" || r.state != "live" {
		t.Fatal(r)
	}
	r.update(0, false, true)
	if r.Last != 78.25 || r.state != "idle" {
		t.Fatal(r)
	}
	r.update(0, true, true)
	if r.Last != 78.25 || r.state != "warmup" {
		t.Fatal(r)
	}
	r.update(100, true, false)
	if r.Last != 78.25 || r.state != "paused" {
		t.Fatal(r)
	}
	r.update(85, true, true)
	if r.Last != 85 || r.state != "live" {
		t.Fatal(r)
	}
}
