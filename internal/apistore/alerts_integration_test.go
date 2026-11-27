package apistore_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/S5in/mould-risk-iot/internal/alert"
	"github.com/S5in/mould-risk-iot/internal/apistore"
)

// The real store must satisfy the checker's interface.
var _ alert.Store = (*apistore.Store)(nil)

// TestAlertLifecycle uses a throwaway room and device in other-org: two hours
// of 75% RH open an alert that only other-org can see; 30 minutes of dry air
// close it. Everything it creates is deleted at the end.
func TestAlertLifecycle(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tag := fmt.Sprintf("alert-test-%d", time.Now().UnixNano())

	var roomID, deviceID string
	if err := f.pool.QueryRow(ctx,
		`INSERT INTO rooms (org_id, property_id, name) VALUES ($1, $2, $3) RETURNING id::text`,
		f.otherOrg, f.otherProp, tag).Scan(&roomID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx,
		`INSERT INTO devices (org_id, room_id, device_key, is_simulated) VALUES ($1, $2, $3, true) RETURNING id::text`,
		f.otherOrg, roomID, tag).Scan(&deviceID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM alerts WHERE room_id = $1`,
			`DELETE FROM readings WHERE room_id = $1`,
			`DELETE FROM devices WHERE room_id = $1`,
			`DELETE FROM rooms WHERE id = $1`,
		} {
			if _, err := f.pool.Exec(context.Background(), q, roomID); err != nil {
				t.Errorf("cleanup %q: %v", q, err)
			}
		}
	})

	insert := func(from, to time.Time, tempC, rh float64) {
		t.Helper()
		_, err := f.pool.Exec(ctx,
			`INSERT INTO readings (device_id, org_id, room_id, device_time, temperature_c, humidity_rh)
			 SELECT $1, $2, $3, g, $6, $7
			   FROM generate_series($4::timestamptz, $5::timestamptz, interval '30 seconds') AS g`,
			deviceID, f.otherOrg, roomID, from, to, tempC, rh)
		if err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	check := func() {
		t.Helper()
		c, err := alert.NewChecker(f.store, alert.DefaultConfig(), log)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := c.CheckOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	ourAlerts := func(org string, openOnly bool) (n int, reason string) {
		t.Helper()
		as, err := f.store.ListAlerts(ctx, org, openOnly, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range as {
			if a.RoomID == roomID {
				n++
				reason = a.Reason
			}
		}
		return
	}

	now := time.Now().Truncate(time.Second)

	// 1 hour of humid air: not long enough.
	insert(now.Add(-time.Hour), now.Add(-10*time.Second), 20, 75)
	check()
	if n, _ := ourAlerts(f.otherOrg, true); n != 0 {
		t.Fatal("alert opened after only 1 hour")
	}

	// Extend the same run back to 2h15m: now it must open.
	insert(now.Add(-135*time.Minute), now.Add(-time.Hour-30*time.Second), 20, 75)
	check()
	n, reason := ourAlerts(f.otherOrg, true)
	if n != 1 || !strings.Contains(reason, "high for 2h") {
		t.Fatalf("after 2h15m high: %d open alerts, reason %q", n, reason)
	}
	if n, _ := ourAlerts(f.demoOrg, false); n != 0 {
		t.Fatal("demo-org can see other-org's alert")
	}

	// Checking again must not create a duplicate.
	check()
	if n, _ := ourAlerts(f.otherOrg, false); n != 1 {
		t.Fatalf("duplicate alert: %d", n)
	}

	// Replace the last 35 minutes with dry air: the alert must close.
	if _, err := f.pool.Exec(ctx,
		`DELETE FROM readings WHERE room_id = $1 AND device_time > $2`, roomID, now.Add(-35*time.Minute)); err != nil {
		t.Fatal(err)
	}
	insert(now.Add(-35*time.Minute+30*time.Second), now.Add(-10*time.Second), 21, 45)
	check()
	if n, _ := ourAlerts(f.otherOrg, true); n != 0 {
		t.Fatal("alert still open after 35 minutes of dry air")
	}
	if n, _ := ourAlerts(f.otherOrg, false); n != 1 {
		t.Fatal("closed alert missing from history")
	}
}
