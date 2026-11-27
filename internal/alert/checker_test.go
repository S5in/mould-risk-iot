package alert

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"
)

type storedAlert struct {
	orgID, roomID string
	start, end    time.Time
	open          bool
}

type fakeAlertStore struct {
	points map[string][]Point // by room
	orgs   map[string]string  // room -> org
	alerts []*storedAlert
	failOn string // room ID whose RoomPoints fails
}

func (f *fakeAlertStore) RoomsWithReadingsSince(context.Context, time.Time) ([]Room, error) {
	var rs []Room
	for id := range f.points {
		rs = append(rs, Room{ID: id, OrgID: f.orgs[id]})
	}
	return rs, nil
}

func (f *fakeAlertStore) RoomPoints(_ context.Context, room string, _ time.Time) ([]Point, error) {
	if room == f.failOn {
		return nil, errors.New("boom")
	}
	return f.points[room], nil
}

func (f *fakeAlertStore) OpenAlertFor(_ context.Context, room string) (OpenAlert, bool, error) {
	for i, a := range f.alerts {
		if a.roomID == room && a.open {
			return OpenAlert{ID: strconv.Itoa(i), StartedAt: a.start}, true, nil
		}
	}
	return OpenAlert{}, false, nil
}

func (f *fakeAlertStore) StartAlert(_ context.Context, org, room, _ string, at time.Time, _ string) error {
	f.alerts = append(f.alerts, &storedAlert{orgID: org, roomID: room, start: at, open: true})
	return nil
}

func (f *fakeAlertStore) EndAlert(_ context.Context, id string, at time.Time) error {
	i, _ := strconv.Atoi(id)
	a := f.alerts[i]
	a.open, a.end = false, at
	return nil
}

func newChecker(t *testing.T, s Store, now time.Time) *Checker {
	t.Helper()
	c, err := NewChecker(s, DefaultConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return now }
	return c
}

func TestCheckerOpensThenClosesOnce(t *testing.T) {
	high := series(t0, 2*time.Hour, humT, humRH)
	s := &fakeAlertStore{points: map[string][]Point{"room1": high}, orgs: map[string]string{"room1": "org1"}}

	o, cl, err := newChecker(t, s, last(high)).CheckOnce(context.Background())
	if err != nil || o != 1 || cl != 0 {
		t.Fatalf("first check: opened %d closed %d err %v", o, cl, err)
	}
	if s.alerts[0].orgID != "org1" || !s.alerts[0].start.Equal(t0) {
		t.Fatalf("alert stored wrongly: %+v", s.alerts[0])
	}

	// Running again changes nothing: no duplicate alert.
	if o, cl, _ := newChecker(t, s, last(high)).CheckOnce(context.Background()); o+cl != 0 || len(s.alerts) != 1 {
		t.Fatalf("second check: opened %d closed %d, alerts %d", o, cl, len(s.alerts))
	}

	// 30 minutes of recovery closes it.
	s.points["room1"] = append(high, series(last(high).Add(every30s), 30*time.Minute, dryT, dryRH)...)
	o, cl, _ = newChecker(t, s, last(s.points["room1"])).CheckOnce(context.Background())
	if o != 0 || cl != 1 || s.alerts[0].open {
		t.Fatalf("recovery: opened %d closed %d, alert %+v", o, cl, s.alerts[0])
	}
	if !s.alerts[0].end.Equal(last(high).Add(every30s)) {
		t.Errorf("ended at %v, want start of recovery", s.alerts[0].end)
	}
}

func TestCheckerOneBadRoomDoesNotStopOthers(t *testing.T) {
	high := series(t0, 2*time.Hour, humT, humRH)
	s := &fakeAlertStore{
		points: map[string][]Point{"bad": high, "good": high},
		orgs:   map[string]string{"bad": "o", "good": "o"},
		failOn: "bad",
	}
	o, _, err := newChecker(t, s, last(high)).CheckOnce(context.Background())
	if err != nil || o != 1 || s.alerts[0].roomID != "good" {
		t.Fatalf("opened %d err %v alerts %+v", o, err, s.alerts)
	}
}
