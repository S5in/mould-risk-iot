package alert

import (
	"context"
	"log/slog"
	"time"
)

// Room identifies a room the checker should look at.
type Room struct {
	ID    string
	OrgID string
}

// OpenAlert is an alert that has not ended yet.
type OpenAlert struct {
	ID        string
	StartedAt time.Time
}

// Store is what the checker needs from the database. These are internal,
// system-wide queries used by the background job only: no HTTP request can
// reach them, and every alert written carries the room's own org_id.
type Store interface {
	RoomsWithReadingsSince(ctx context.Context, since time.Time) ([]Room, error)
	RoomPoints(ctx context.Context, roomID string, since time.Time) ([]Point, error)
	OpenAlertFor(ctx context.Context, roomID string) (a OpenAlert, found bool, err error)
	StartAlert(ctx context.Context, orgID, roomID, level string, startedAt time.Time, reason string) error
	EndAlert(ctx context.Context, alertID string, endedAt time.Time) error
}

// Checker runs the rule for every active room on a schedule.
type Checker struct {
	store Store
	cfg   Config
	log   *slog.Logger
	now   func() time.Time
}

func NewChecker(store Store, cfg Config, log *slog.Logger) (*Checker, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Checker{store: store, cfg: cfg, log: log, now: time.Now}, nil
}

// lookback is how much history one check reads: enough to see a full
// MinDuration run plus the reading before it.
func (c *Checker) lookback() time.Duration { return c.cfg.MinDuration + 30*time.Minute }

// CheckOnce evaluates every room that has reported recently and opens or
// closes alerts. One room's error is logged and does not stop the others.
func (c *Checker) CheckOnce(ctx context.Context) (opened, closed int, err error) {
	now := c.now()
	since := now.Add(-c.lookback())
	rooms, err := c.store.RoomsWithReadingsSince(ctx, since)
	if err != nil {
		return 0, 0, err
	}
	for _, r := range rooms {
		o, cl, err := c.checkRoom(ctx, r, since, now)
		if err != nil {
			c.log.Error("alert check failed", "room", r.ID, "err", err)
			continue
		}
		opened += o
		closed += cl
	}
	return opened, closed, nil
}

func (c *Checker) checkRoom(ctx context.Context, r Room, since, now time.Time) (opened, closed int, err error) {
	points, err := c.store.RoomPoints(ctx, r.ID, since)
	if err != nil {
		return 0, 0, err
	}
	current, isOpen, err := c.store.OpenAlertFor(ctx, r.ID)
	if err != nil {
		return 0, 0, err
	}
	d, err := Evaluate(points, isOpen, now, c.cfg)
	if err != nil {
		return 0, 0, err
	}
	switch {
	case d.Open && !isOpen:
		if err := c.store.StartAlert(ctx, r.OrgID, r.ID, "high", d.Since, d.Reason); err != nil {
			return 0, 0, err
		}
		c.log.Info("alert opened", "room", r.ID, "since", d.Since)
		return 1, 0, nil
	case !d.Open && isOpen:
		end := d.Since
		if end.Before(current.StartedAt) {
			end = current.StartedAt
		}
		if err := c.store.EndAlert(ctx, current.ID, end); err != nil {
			return 0, 0, err
		}
		c.log.Info("alert closed", "room", r.ID, "at", end)
		return 0, 1, nil
	}
	return 0, 0, nil
}

// Run checks every interval until ctx is cancelled.
func (c *Checker) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if o, cl, err := c.CheckOnce(ctx); err != nil {
			c.log.Error("alert check failed", "err", err)
		} else if o+cl > 0 {
			c.log.Info("alert check", "opened", o, "closed", cl)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
