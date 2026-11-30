package apistore_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/S5in/mould-risk-iot/internal/apistore"
	"github.com/S5in/mould-risk-iot/internal/auth"
	"github.com/S5in/mould-risk-iot/internal/httpapi"
)

// These tests run only when TEST_DB=1 and the PG* variables point at a
// database with the migrations applied and BOTH dev seeds loaded
// (seed_dev.sql = demo-org, seed_dev_org2.sql = other-org with 12 readings).
// They prove organisation isolation against real SQL, not a fake.

const noSuchID = "00000000-0000-0000-0000-000000000000"

type fixture struct {
	pool                *pgxpool.Pool
	store               *apistore.Store
	demoOrg, otherOrg   string
	demoProp, otherProp string
	demoRoom, otherRoom string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	if os.Getenv("TEST_DB") != "1" {
		t.Skip("set TEST_DB=1 (and PG* variables) to run database tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "") // empty string: use PGHOST, PGUSER, ...
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	f := &fixture{pool: pool, store: apistore.New(pool)}
	ids := func(slug string) (org, prop, room string) {
		err := pool.QueryRow(ctx, `
			SELECT o.id::text, p.id::text, r.id::text
			  FROM organisations o
			  JOIN properties p ON p.org_id = o.id
			  JOIN rooms r ON r.property_id = p.id
			 WHERE o.slug = $1
			 ORDER BY p.name, r.name LIMIT 1`, slug).Scan(&org, &prop, &room)
		if err != nil {
			t.Fatalf("seed data for %s missing (did CI load the seed files?): %v", slug, err)
		}
		return
	}
	f.demoOrg, f.demoProp, f.demoRoom = ids("demo-org")
	f.otherOrg, f.otherProp, f.otherRoom = ids("other-org")
	return f
}

// addUser creates a throwaway user and deletes it when the test ends, so
// running these tests against a dev database leaves nothing behind.
func (f *fixture) addUser(t *testing.T, slug, password string) string {
	t.Helper()
	email := fmt.Sprintf("test-%d@%s.test", time.Now().UnixNano(), slug)
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.CreateUser(context.Background(), slug, email, hash, "viewer"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
	})
	return email
}

func TestPropertiesOnlyOwnOrg(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, c := range []struct{ org, mine, theirs string }{
		{f.demoOrg, f.demoProp, f.otherProp},
		{f.otherOrg, f.otherProp, f.demoProp},
	} {
		ps, err := f.store.ListProperties(ctx, c.org)
		if err != nil {
			t.Fatal(err)
		}
		seenMine := false
		for _, p := range ps {
			if p.ID == c.theirs {
				t.Fatalf("org %s can see another org's property %s", c.org, c.theirs)
			}
			seenMine = seenMine || p.ID == c.mine
		}
		if !seenMine {
			t.Fatalf("org %s cannot see its own property", c.org)
		}
	}
}

func TestRoomsOfOtherOrgsPropertyNotFound(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, found, err := f.store.ListRooms(ctx, f.demoOrg, f.otherProp); err != nil || found {
		t.Fatalf("demo-org listing other-org's rooms: found=%v err=%v", found, err)
	}
	if _, found, err := f.store.ListRooms(ctx, f.otherOrg, f.otherProp); err != nil || !found {
		t.Fatalf("other-org listing its own rooms: found=%v err=%v", found, err)
	}
	if _, found, err := f.store.ListRooms(ctx, f.demoOrg, noSuchID); err != nil || found {
		t.Fatalf("non-existent property: found=%v err=%v", found, err)
	}
}

func TestReadingsOfOtherOrgsRoomNotFound(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// Look back 10 years: the seed readings are stamped when the seed ran,
	// which on a dev database may be weeks ago.
	since := time.Now().AddDate(-10, 0, 0)

	if _, found, err := f.store.LatestReading(ctx, f.demoOrg, f.otherRoom); err != nil || found {
		t.Fatalf("demo-org latest in other-org room: found=%v err=%v", found, err)
	}
	if _, found, err := f.store.Readings(ctx, f.demoOrg, f.otherRoom, since, 100); err != nil || found {
		t.Fatalf("demo-org history in other-org room: found=%v err=%v", found, err)
	}

	// The owner does see them: the seed put 12 readings in other-org's room.
	if _, found, err := f.store.LatestReading(ctx, f.otherOrg, f.otherRoom); err != nil || !found {
		t.Fatalf("other-org latest in own room: found=%v err=%v", found, err)
	}
	rs, found, err := f.store.Readings(ctx, f.otherOrg, f.otherRoom, since, 100)
	if err != nil || !found || len(rs) == 0 {
		t.Fatalf("other-org history in own room: n=%d found=%v err=%v", len(rs), found, err)
	}
	for i := 1; i < len(rs); i++ {
		if rs[i].Time.After(rs[i-1].Time) {
			t.Fatal("readings not newest first")
		}
	}
}
func TestHourlyOfOtherOrgsRoomNotFound(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	since := time.Now().AddDate(-10, 0, 0)

	if _, found, err := f.store.HourlyReadings(ctx, f.demoOrg, f.otherRoom, since); err != nil || found {
		t.Fatalf("demo-org hourly in other-org room: found=%v err=%v", found, err)
	}
	hs, found, err := f.store.HourlyReadings(ctx, f.otherOrg, f.otherRoom, since)
	if err != nil || !found || len(hs) == 0 {
		t.Fatalf("other-org hourly in own room: n=%d found=%v err=%v", len(hs), found, err)
	}
	total := 0
	for i, h := range hs {
		if h.Hour.Minute() != 0 || h.Hour.Second() != 0 {
			t.Fatalf("bucket %v does not start on the hour", h.Hour)
		}
		if i > 0 && !h.Hour.After(hs[i-1].Hour) {
			t.Fatal("hourly buckets not oldest first")
		}
		total += h.Count
	}
	if total < 12 {
		t.Fatalf("buckets hold %d readings, want at least the 12 seed readings", total)
	}
}
func TestUserByEmailIgnoresCase(t *testing.T) {
	f := setup(t)
	email := f.addUser(t, "other-org", "a-good-password")
	u, found, err := f.store.UserByEmail(context.Background(), strings.ToUpper(email))
	if err != nil || !found {
		t.Fatalf("lookup by upper-case email: found=%v err=%v", found, err)
	}
	if u.OrgID != f.otherOrg {
		t.Fatalf("user org = %s, want other-org %s", u.OrgID, f.otherOrg)
	}
	if !auth.CheckPassword(u.PasswordHash, "a-good-password") {
		t.Fatal("stored hash does not match the password")
	}
}

func TestDuplicateEmailRefused(t *testing.T) {
	f := setup(t)
	email := f.addUser(t, "demo-org", "a-good-password")
	hash, _ := auth.HashPassword("another-password")
	if _, err := f.store.CreateUser(context.Background(), "other-org", strings.ToUpper(email), hash, "viewer"); err == nil {
		t.Fatal("same email (different case, different org) was accepted twice")
	}
}

// End to end: real HTTP handlers, real tokens, real SQL. Two users log in;
// each sees only their own organisation's data.
func TestHTTPIsolationEndToEnd(t *testing.T) {
	f := setup(t)
	tokens, err := auth.NewTokens(strings.Repeat("k", 40), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpapi.New(f.store, tokens, log).Handler())
	t.Cleanup(srv.Close)

	login := func(email string) string {
		body := fmt.Sprintf(`{"email":%q,"password":"a-good-password"}`, email)
		res, err := http.Post(srv.URL+"/v1/auth/login", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("login %s: %d %s", email, res.StatusCode, b)
		}
		_, rest, _ := strings.Cut(string(b), `"token":"`)
		tok, _, _ := strings.Cut(rest, `"`)
		return tok
	}
	get := func(token, path string) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	demo := login(f.addUser(t, "demo-org", "a-good-password"))
	other := login(f.addUser(t, "other-org", "a-good-password"))

	cases := []struct {
		name, token, path string
		want              int
	}{
		{"no token", "", "/v1/properties", 401},
		{"other-org reads own room", other, "/v1/rooms/" + f.otherRoom + "/readings/latest", 200},
		{"demo-org reads other-org room", demo, "/v1/rooms/" + f.otherRoom + "/readings/latest", 404},
		{"demo-org reads other-org history", demo, "/v1/rooms/" + f.otherRoom + "/readings", 404},
		{"demo-org lists other-org rooms", demo, "/v1/properties/" + f.otherProp + "/rooms", 404},
		{"other-org lists demo-org rooms", other, "/v1/properties/" + f.demoProp + "/rooms", 404},
		{"demo-org lists own rooms", demo, "/v1/properties/" + f.demoProp + "/rooms", 200},
		{"tampered token", demo + "x", "/v1/properties", 401},
	}
	for _, c := range cases {
		if got := get(c.token, c.path); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
