package alert

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)

const (
	dryT, dryRH = 21.0, 45.0 // low
	humT, humRH = 20.0, 75.0 // high (RH at or above 70%)
	medT, medRH = 20.5, 65.0 // medium: not high, so it counts as recovery
	every30s    = 30 * time.Second
)

// series makes readings every 30 s from start for d, all with the same values.
func series(start time.Time, d time.Duration, tempC, rh float64) []Point {
	var ps []Point
	for t := start; !t.After(start.Add(d)); t = t.Add(every30s) {
		ps = append(ps, Point{Time: t, TempC: tempC, RH: rh})
	}
	return ps
}

func last(ps []Point) time.Time { return ps[len(ps)-1].Time }

func eval(t *testing.T, ps []Point, open bool) Decision {
	t.Helper()
	d, err := Evaluate(ps, open, last(ps).Add(10*time.Second), DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestShortHumidSpellDoesNotAlert(t *testing.T) {
	ps := append(series(t0, time.Hour, dryT, dryRH), series(t0.Add(time.Hour+every30s), 40*time.Minute, humT, humRH)...)
	if d := eval(t, ps, false); d.Open {
		t.Fatal("40 minutes of high risk opened an alert (shower or cooking)")
	}
}

func TestJustUnderTwoHoursDoesNotAlert(t *testing.T) {
	if d := eval(t, series(t0, 2*time.Hour-time.Minute, humT, humRH), false); d.Open {
		t.Fatal("1h59m opened an alert")
	}
}

func TestTwoHoursHighOpensAlert(t *testing.T) {
	ps := append(series(t0, 30*time.Minute, dryT, dryRH), series(t0.Add(31*time.Minute), 2*time.Hour, humT, humRH)...)
	d := eval(t, ps, false)
	if !d.Open {
		t.Fatal("2 hours of high risk did not open an alert")
	}
	if !d.Since.Equal(t0.Add(31 * time.Minute)) {
		t.Errorf("since = %v, want start of the high run %v", d.Since, t0.Add(31*time.Minute))
	}
	if !strings.Contains(d.Reason, "2h 0m") || !strings.Contains(d.Reason, "75.0%") {
		t.Errorf("reason does not explain itself: %q", d.Reason)
	}
}

func TestGapBreaksTheRun(t *testing.T) {
	// 1h high, 20-minute gap with no data, 1h10m high: not 2h continuous.
	ps := append(series(t0, time.Hour, humT, humRH), series(t0.Add(80*time.Minute), 70*time.Minute, humT, humRH)...)
	if d := eval(t, ps, false); d.Open {
		t.Fatal("alert opened across a 20-minute gap in the data")
	}
}

func TestSmallGapsAreTolerated(t *testing.T) {
	// Drop every other reading: 1-minute gaps are normal Wi-Fi hiccups.
	var ps []Point
	for i, p := range series(t0, 2*time.Hour, humT, humRH) {
		if i%2 == 0 {
			ps = append(ps, p)
		}
	}
	if d := eval(t, ps, false); !d.Open {
		t.Fatal("1-minute gaps stopped a genuine alert")
	}
}

func TestStaysOpenDuringBriefDip(t *testing.T) {
	ps := append(series(t0, 3*time.Hour, humT, humRH), series(t0.Add(3*time.Hour+every30s), 20*time.Minute, dryT, dryRH)...)
	if d := eval(t, ps, true); !d.Open {
		t.Fatal("open alert closed after only 20 minutes below high (would flap)")
	}
}

func TestClosesAfterRecovery(t *testing.T) {
	recoveryStart := t0.Add(3*time.Hour + every30s)
	ps := append(series(t0, 3*time.Hour, humT, humRH), series(recoveryStart, 30*time.Minute, medT, medRH)...)
	d := eval(t, ps, true)
	if d.Open {
		t.Fatal("open alert did not close after 30 minutes below high")
	}
	if !d.Since.Equal(recoveryStart) {
		t.Errorf("closed since %v, want %v", d.Since, recoveryStart)
	}
}

func TestOpenAlertStaysOpenWhileHigh(t *testing.T) {
	if d := eval(t, series(t0, 5*time.Hour, humT, humRH), true); !d.Open {
		t.Fatal("open alert closed while still high")
	}
}

func TestStaleDataLeavesStateAlone(t *testing.T) {
	ps := series(t0, 3*time.Hour, humT, humRH)
	later := last(ps).Add(time.Hour) // sensor went quiet an hour ago
	for _, open := range []bool{true, false} {
		d, err := Evaluate(ps, open, later, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		if !d.Stale || d.Open != open {
			t.Errorf("open=%v: stale data changed the state: %+v", open, d)
		}
	}
	d, _ := Evaluate(nil, true, t0, DefaultConfig())
	if !d.Stale || !d.Open {
		t.Error("no readings at all changed the state")
	}
}

func TestBadConfigRefused(t *testing.T) {
	c := DefaultConfig()
	c.MinDuration = 0
	if _, err := Evaluate(series(t0, time.Hour, dryT, dryRH), false, t0.Add(time.Hour), c); err == nil {
		t.Fatal("zero MinDuration accepted")
	}
}

func TestImpossibleReadingIsAnError(t *testing.T) {
	ps := []Point{{Time: t0, TempC: 20, RH: 0}}
	if _, err := Evaluate(ps, false, t0, DefaultConfig()); err == nil {
		t.Fatal("RH 0 accepted")
	}
}

func TestHuman(t *testing.T) {
	for d, want := range map[time.Duration]string{
		45 * time.Minute:             "45m",
		2*time.Hour + 15*time.Minute: "2h 15m",
		2*time.Hour + 29*time.Second: "2h 0m",
	} {
		if got := human(d); got != want {
			t.Errorf("human(%v) = %q, want %q", d, got, want)
		}
	}
}
