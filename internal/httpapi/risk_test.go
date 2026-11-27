package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/S5in/mould-risk-iot/internal/risk"
)

var fixedNow = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

// getRisk calls /v1/rooms/{id}/risk as org with the given latest reading.
func getRisk(t *testing.T, org string, latest *Reading, th *risk.Thresholds) (*httptest.ResponseRecorder, riskResponse) {
	t.Helper()
	s := New(fakeStore{latest: latest}, fakeTokens{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.now = func() time.Time { return fixedNow }
	if th != nil {
		if err := s.SetThresholds(*th); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest("GET", "/v1/rooms/"+roomA+"/risk", nil)
	req.Header.Set("Authorization", "Bearer valid-for:"+org)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var body riskResponse
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
	}
	return rec, body
}

func reading(tempC, rh float64, age time.Duration) *Reading {
	return &Reading{Time: fixedNow.Add(-age), TemperatureC: tempC, HumidityRH: rh}
}

func TestRiskLevels(t *testing.T) {
	for _, c := range []struct {
		name      string
		temp, rh  float64
		wantLevel string
	}{
		{"dry warm room", 21, 45, "low"},
		{"humid at 65%", 20.5, 65, "medium"},
		{"very humid at 75%", 20, 75, "high"},
		{"your bedroom on 14 Nov", 13.8, 69.5, "medium"},
	} {
		rec, b := getRisk(t, orgA, reading(c.temp, c.rh, time.Minute), nil)
		want(t, rec, 200)
		if b.Level != c.wantLevel {
			t.Errorf("%s: level %q, want %q (reasons: %v)", c.name, b.Level, c.wantLevel, b.Reasons)
		}
		if len(b.Reasons) == 0 {
			t.Errorf("%s: no reasons given", c.name)
		}
	}
}

func TestRiskResponseContents(t *testing.T) {
	_, b := getRisk(t, orgA, reading(20, 50, 2*time.Minute), nil)
	// Magnus with a=17.62, b=243.12: dew point of 20 C at 50% is 9.3 C.
	if b.DewPointC != 9.3 {
		t.Errorf("dew point %.1f, want 9.3", b.DewPointC)
	}
	if b.SurfaceMarginC != 7.7 { // 20 - 3 - 9.3
		t.Errorf("surface margin %.1f, want 7.7", b.SurfaceMarginC)
	}
	if b.AgeSeconds != 120 || b.Stale {
		t.Errorf("age %d stale %v, want 120 false", b.AgeSeconds, b.Stale)
	}
	if b.Thresholds.RHMedium != 60 || b.Thresholds.RHHigh != 70 {
		t.Errorf("thresholds not reported: %+v", b.Thresholds)
	}
	if b.Disclaimer == "" || b.RoomID != roomA {
		t.Error("missing disclaimer or room id")
	}
}

func TestRiskStaleReading(t *testing.T) {
	_, fresh := getRisk(t, orgA, reading(20, 50, 9*time.Minute), nil)
	_, old := getRisk(t, orgA, reading(20, 50, 11*time.Minute), nil)
	if fresh.Stale {
		t.Error("9-minute-old reading marked stale")
	}
	if !old.Stale || !strings.Contains(strings.Join(old.Reasons, " "), "10 minutes old") {
		t.Errorf("11-minute-old reading not flagged: %+v", old)
	}
}

func TestRiskUsesConfiguredThresholds(t *testing.T) {
	th := risk.DefaultThresholds()
	th.RHMedium, th.RHHigh = 50, 55
	_, b := getRisk(t, orgA, reading(21, 56, time.Minute), &th)
	if b.Level != "high" {
		t.Errorf("with RHHigh 55, 56%% should be high, got %q", b.Level)
	}
}

func TestSetThresholdsRefusesNonsense(t *testing.T) {
	s := New(fakeStore{}, fakeTokens{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	th := risk.DefaultThresholds()
	th.RHMedium, th.RHHigh = 80, 70
	if err := s.SetThresholds(th); err == nil {
		t.Fatal("medium above high was accepted")
	}
}

func TestRiskOtherOrgAndBadIDs(t *testing.T) {
	rec, _ := getRisk(t, orgB, reading(20, 50, time.Minute), nil)
	want(t, rec, 404)
	want(t, do(t, fakeStore{}, orgA, "GET", "/v1/rooms/not-a-uuid/risk"), 404)
	want(t, do(t, fakeStore{}, "", "GET", "/v1/rooms/"+roomA+"/risk"), 401)
}

func TestRiskImpossibleReadingIs500(t *testing.T) {
	rec, _ := getRisk(t, orgA, reading(20, 0, time.Minute), nil) // RH 0 has no dew point
	want(t, rec, 500)
}
