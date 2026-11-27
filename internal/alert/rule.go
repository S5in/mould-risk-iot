// Package alert decides when a room's mould risk has been high for long
// enough to raise an alert, and when it has recovered enough to close it.
//
// The rule is a pure function over a room's recent readings, so it can be
// tested without a database. A single humid reading (a shower, cooking) must
// not raise an alert; mould depends on conditions that last.
package alert

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/S5in/mould-risk-iot/internal/risk"
)

// Point is one reading as the rule needs it.
type Point struct {
	Time  time.Time
	TempC float64
	RH    float64
}

// Config holds the numbers behind the rule. All are author choices for this
// prototype, not values from a standard; they are configurable so they can be
// tuned against field data in Iteration 4.
type Config struct {
	Thresholds risk.Thresholds
	// Risk must be high continuously for this long before an alert opens.
	MinDuration time.Duration
	// An open alert closes only after risk has been below high this long,
	// so a room hovering around the threshold does not flap open/closed.
	ClearAfter time.Duration
	// A gap between readings longer than this breaks a run: we cannot claim
	// the room stayed high while we were not measuring it.
	MaxGap time.Duration
}

func DefaultConfig() Config {
	return Config{
		Thresholds:  risk.DefaultThresholds(),
		MinDuration: 2 * time.Hour,
		ClearAfter:  30 * time.Minute,
		MaxGap:      10 * time.Minute,
	}
}

var ErrBadConfig = errors.New("invalid alert config")

func (c Config) Validate() error {
	if err := c.Thresholds.Validate(); err != nil {
		return err
	}
	if c.MinDuration <= 0 || c.ClearAfter <= 0 || c.MaxGap <= 0 {
		return fmt.Errorf("%w: durations must be positive", ErrBadConfig)
	}
	return nil
}

// Decision is what the rule says the alert state should be now.
type Decision struct {
	Open bool
	// Since is when the current run began: the start of the high run for an
	// alert that opens, or the start of the recovery run for one that closes.
	Since time.Time
	// Stale means there is no recent reading, so the state was left as it was.
	Stale  bool
	Reason string
}

// Evaluate applies the rule to points (oldest first) given whether an alert
// is open now. It only ever changes state on fresh evidence.
func Evaluate(points []Point, open bool, now time.Time, cfg Config) (Decision, error) {
	if err := cfg.Validate(); err != nil {
		return Decision{}, err
	}
	if len(points) == 0 || now.Sub(points[len(points)-1].Time) > cfg.MaxGap {
		return Decision{Open: open, Stale: true, Reason: "no recent readings, alert state left unchanged"}, nil
	}

	high := make([]bool, len(points))
	var latest risk.Assessment
	for i, p := range points {
		a, err := risk.Assess(p.TempC, p.RH, cfg.Thresholds)
		if err != nil {
			return Decision{}, fmt.Errorf("reading at %s: %w", p.Time.Format(time.RFC3339), err)
		}
		high[i] = a.Level == risk.LevelHigh
		latest = a
	}

	// Walk back from the newest reading while readings keep the same
	// high/not-high state and arrive without long gaps.
	last := len(points) - 1
	start := last
	for start > 0 && high[start-1] == high[last] && points[start].Time.Sub(points[start-1].Time) <= cfg.MaxGap {
		start--
	}
	runStart := points[start].Time
	run := points[last].Time.Sub(runStart)

	switch {
	case high[last] && !open && run >= cfg.MinDuration:
		return Decision{
			Open:   true,
			Since:  runStart,
			Reason: fmt.Sprintf("Risk has been high for %s, since %s. Latest: %s.", human(run), runStart.UTC().Format("2 Jan 15:04 UTC"), strings.Join(latest.Reasons, "; ")),
		}, nil
	case !high[last] && open && run >= cfg.ClearAfter:
		return Decision{
			Open:   false,
			Since:  runStart,
			Reason: fmt.Sprintf("Risk has been below high for %s.", human(run)),
		}, nil
	}
	return Decision{Open: open, Since: runStart}, nil
}

// human formats a duration as "2h 15m" or "45m".
func human(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}
