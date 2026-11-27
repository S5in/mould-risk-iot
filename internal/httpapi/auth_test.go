package httpapi

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/S5in/mould-risk-iot/internal/auth"
)

func withHeader(t *testing.T, tokens Tokens, header, path string) *httptest.ResponseRecorder {
	t.Helper()
	s := New(fakeStore{}, tokens, slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest("GET", path, nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestEveryDataRouteNeedsAToken(t *testing.T) {
	for _, p := range []string{
		"/v1/properties",
		"/v1/properties/" + propA + "/rooms",
		"/v1/rooms/" + roomA + "/readings/latest",
		"/v1/rooms/" + roomA + "/readings",
	} {
		rec := withHeader(t, fakeTokens{}, "", p)
		want(t, rec, 401)
		if rec.Header().Get("WWW-Authenticate") == "" {
			t.Fatalf("%s: 401 without WWW-Authenticate header", p)
		}
	}
}

func TestBadAuthorizationHeaders(t *testing.T) {
	for _, h := range []string{
		"Basic dXNlcjpwYXNz",  // wrong scheme
		"Bearer",              // no token
		"Bearer    ",          // blank token
		"valid-for:" + orgA,   // token without scheme
		"Bearer forged-token", // fails verification
	} {
		want(t, withHeader(t, fakeTokens{}, h, "/v1/properties"), 401)
	}
}

func TestSchemeIsCaseInsensitive(t *testing.T) {
	want(t, withHeader(t, fakeTokens{}, "bearer valid-for:"+orgA, "/v1/properties"), 200)
}

func TestHealthAndLoginStayPublic(t *testing.T) {
	want(t, withHeader(t, fakeTokens{}, "", "/health"), 200)
	want(t, doBody(t, fakeStore{}, "", "POST", loginPath,
		`{"email":"admin@demo.test","password":"right-password"}`), 200)
}

// End to end with the real token code: a token issued for orgA opens orgA's
// data, and every kind of bad token gets the same 401.
func TestRealTokens(t *testing.T) {
	secret := strings.Repeat("k", 40)
	tk, err := auth.NewTokens(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	good, _, _ := tk.Issue("user-1", orgA, "viewer")
	otherOrg, _, _ := tk.Issue("user-2", orgB, "viewer")

	want(t, withHeader(t, tk, "Bearer "+good, "/v1/rooms/"+roomA+"/readings/latest"), 200)
	// A valid token for another org still cannot see orgA's room.
	want(t, withHeader(t, tk, "Bearer "+otherOrg, "/v1/rooms/"+roomA+"/readings/latest"), 404)

	expiredTk, _ := auth.NewTokens(secret, -time.Minute)
	expired, _, _ := expiredTk.Issue("user-1", orgA, "viewer")
	wrongKeyTk, _ := auth.NewTokens(strings.Repeat("x", 40), time.Hour)
	wrongKey, _, _ := wrongKeyTk.Issue("user-1", orgA, "viewer")
	parts := strings.Split(good, ".")
	tampered := parts[0] + "." + strings.Split(otherOrg, ".")[1] + "." + parts[2]

	var bodies []string
	for _, bad := range []string{expired, wrongKey, tampered, "garbage"} {
		rec := withHeader(t, tk, "Bearer "+bad, "/v1/properties")
		want(t, rec, 401)
		bodies = append(bodies, rec.Body.String())
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Fatalf("401 bodies differ, which reveals why a token failed: %q vs %q", bodies[0], b)
		}
	}
}
