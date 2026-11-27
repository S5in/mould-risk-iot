package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// orgA has one open and one closed alert; orgB has none.
func (f fakeStore) ListAlerts(_ context.Context, org string, openOnly bool, _ int) ([]Alert, error) {
	if f.err != nil {
		return nil, f.err
	}
	if org != orgA {
		return nil, nil
	}
	ended := time.Unix(7200, 0).UTC()
	all := []Alert{
		{ID: "a1", RoomID: roomA, RoomName: "Bedroom", Level: "high", StartedAt: time.Unix(3600, 0).UTC(), Open: true, Reason: "Risk has been high for 2h 0m"},
		{ID: "a0", RoomID: roomA, RoomName: "Bedroom", Level: "high", StartedAt: time.Unix(0, 0).UTC(), EndedAt: &ended, Reason: "old"},
	}
	if openOnly {
		return all[:1], nil
	}
	return all, nil
}

func alertsFor(t *testing.T, org, query string) []Alert {
	t.Helper()
	rec := do(t, fakeStore{}, org, "GET", "/v1/alerts"+query)
	want(t, rec, 200)
	var as []Alert
	if err := json.Unmarshal(rec.Body.Bytes(), &as); err != nil {
		t.Fatal(err)
	}
	return as
}

func TestAlertsDefaultIsOpenOnly(t *testing.T) {
	if as := alertsFor(t, orgA, ""); len(as) != 1 || !as[0].Open {
		t.Fatalf("default should list open alerts only: %+v", as)
	}
	if as := alertsFor(t, orgA, "?state=all"); len(as) != 2 {
		t.Fatalf("state=all should list both: %+v", as)
	}
}

func TestAlertsOtherOrgSeesNone(t *testing.T) {
	rec := do(t, fakeStore{}, orgB, "GET", "/v1/alerts?state=all")
	want(t, rec, 200)
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("want [], got %s", rec.Body.String())
	}
}

func TestAlertsNeedTokenAndValidState(t *testing.T) {
	want(t, do(t, fakeStore{}, "", "GET", "/v1/alerts"), 401)
	want(t, do(t, fakeStore{}, orgA, "GET", "/v1/alerts?state=maybe"), 400)
}

func TestAlertsEndedAtIsNullWhileOpen(t *testing.T) {
	rec := do(t, fakeStore{}, orgA, "GET", "/v1/alerts")
	if !strings.Contains(rec.Body.String(), `"ended_at":null`) {
		t.Fatalf("open alert should have ended_at null: %s", rec.Body.String())
	}
}
