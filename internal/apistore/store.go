// Package apistore is the PostgreSQL implementation of httpapi.Store.
// Every query filters by org_id: that is where tenant isolation is enforced.
package apistore

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/S5in/mould-risk-iot/internal/alert"
	"github.com/S5in/mould-risk-iot/internal/httpapi"
)

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *Store) ListProperties(ctx context.Context, orgID string) ([]httpapi.Property, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id::text, name FROM properties WHERE org_id = $1 ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []httpapi.Property
	for rows.Next() {
		var p httpapi.Property
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ListRooms(ctx context.Context, orgID, propertyID string) ([]httpapi.Room, bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM properties WHERE id = $1 AND org_id = $2)`,
		propertyID, orgID).Scan(&exists)
	if err != nil || !exists {
		return nil, false, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id::text, name FROM rooms WHERE property_id = $1 AND org_id = $2 ORDER BY name`,
		propertyID, orgID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []httpapi.Room
	for rows.Next() {
		var r httpapi.Room
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, false, err
		}
		out = append(out, r)
	}
	return out, true, rows.Err()
}

func (s *Store) roomInOrg(ctx context.Context, orgID, roomID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM rooms WHERE id = $1 AND org_id = $2)`,
		roomID, orgID).Scan(&exists)
	return exists, err
}

func (s *Store) LatestReading(ctx context.Context, orgID, roomID string) (httpapi.Reading, bool, error) {
	var r httpapi.Reading
	err := s.pool.QueryRow(ctx,
		`SELECT device_time, temperature_c, humidity_rh
		   FROM readings
		  WHERE room_id = $1 AND org_id = $2
		  ORDER BY device_time DESC LIMIT 1`, roomID, orgID).
		Scan(&r.Time, &r.TemperatureC, &r.HumidityRH)
	if err == pgx.ErrNoRows {
		return r, false, nil // no readings, or not this org's room: same answer
	}
	return r, err == nil, err
}

func (s *Store) Readings(ctx context.Context, orgID, roomID string, since time.Time, limit int) ([]httpapi.Reading, bool, error) {
	ok, err := s.roomInOrg(ctx, orgID, roomID)
	if err != nil || !ok {
		return nil, false, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT device_time, temperature_c, humidity_rh
		   FROM readings
		  WHERE room_id = $1 AND org_id = $2 AND device_time >= $3
		  ORDER BY device_time DESC LIMIT $4`, roomID, orgID, since, limit)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []httpapi.Reading
	for rows.Next() {
		var r httpapi.Reading
		if err := rows.Scan(&r.Time, &r.TemperatureC, &r.HumidityRH); err != nil {
			return nil, false, err
		}
		out = append(out, r)
	}
	return out, true, rows.Err()
}

// HourlyReadings averages a room's readings per hour since the given time,
// oldest first. time_bucket is TimescaleDB's GROUP BY for time ranges.
func (s *Store) HourlyReadings(ctx context.Context, orgID, roomID string, since time.Time) ([]httpapi.HourlyReading, bool, error) {
	ok, err := s.roomInOrg(ctx, orgID, roomID)
	if err != nil || !ok {
		return nil, false, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT time_bucket('1 hour', device_time) AS hour,
		        round(avg(temperature_c)::numeric, 1)::float8,
		        round(avg(humidity_rh)::numeric, 1)::float8,
		        count(*)
		   FROM readings
		  WHERE room_id = $1 AND org_id = $2 AND device_time >= $3
		  GROUP BY hour
		  ORDER BY hour`, roomID, orgID, since)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []httpapi.HourlyReading
	for rows.Next() {
		var h httpapi.HourlyReading
		if err := rows.Scan(&h.Hour, &h.TemperatureC, &h.HumidityRH, &h.Count); err != nil {
			return nil, false, err
		}
		out = append(out, h)
	}
	return out, true, rows.Err()
}

// UserByEmail finds a user by email, ignoring upper/lower case (matching the
// users_email_lower_idx unique index).
func (s *Store) UserByEmail(ctx context.Context, email string) (httpapi.User, bool, error) {
	var u httpapi.User
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, org_id::text, role, password_hash
		   FROM users WHERE lower(email) = lower($1)`, email).
		Scan(&u.ID, &u.OrgID, &u.Role, &u.PasswordHash)
	if err == pgx.ErrNoRows {
		return u, false, nil
	}
	return u, err == nil, err
}

// CreateUser adds a user to the organisation with the given slug and returns
// the new user's ID. passwordHash must already be a bcrypt hash.
func (s *Store) CreateUser(ctx context.Context, orgSlug, email, passwordHash, role string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (org_id, email, password_hash, role)
		 SELECT o.id, $2, $3, $4 FROM organisations o WHERE o.slug = $1
		 RETURNING id::text`, orgSlug, email, passwordHash, role).Scan(&id)
	if err == pgx.ErrNoRows {
		return "", fmt.Errorf("no organisation with slug %q", orgSlug)
	}
	return id, err
}

// ---- Alerts: queries used by the background checker (internal only) ----

// RoomsWithReadingsSince lists every room, in every organisation, that has
// reported since the given time. Only the alert checker calls this.
func (s *Store) RoomsWithReadingsSince(ctx context.Context, since time.Time) ([]alert.Room, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT r.id::text, r.org_id::text
		   FROM readings rd JOIN rooms r ON r.id = rd.room_id
		  WHERE rd.device_time >= $1`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []alert.Room
	for rows.Next() {
		var r alert.Room
		if err := rows.Scan(&r.ID, &r.OrgID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RoomPoints returns a room's readings since the given time, oldest first.
func (s *Store) RoomPoints(ctx context.Context, roomID string, since time.Time) ([]alert.Point, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT device_time, temperature_c, humidity_rh
		   FROM readings WHERE room_id = $1 AND device_time >= $2
		  ORDER BY device_time`, roomID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []alert.Point
	for rows.Next() {
		var p alert.Point
		if err := rows.Scan(&p.Time, &p.TempC, &p.RH); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) OpenAlertFor(ctx context.Context, roomID string) (alert.OpenAlert, bool, error) {
	var a alert.OpenAlert
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, started_at FROM alerts WHERE room_id = $1 AND ended_at IS NULL`, roomID).
		Scan(&a.ID, &a.StartedAt)
	if err == pgx.ErrNoRows {
		return a, false, nil
	}
	return a, err == nil, err
}

// StartAlert opens an alert. If one is already open for the room (another
// checker got there first), the unique index makes this a no-op.
func (s *Store) StartAlert(ctx context.Context, orgID, roomID, level string, startedAt time.Time, reason string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO alerts (org_id, room_id, level, started_at, reason)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (room_id) WHERE ended_at IS NULL DO NOTHING`,
		orgID, roomID, level, startedAt, reason)
	return err
}

func (s *Store) EndAlert(ctx context.Context, alertID string, endedAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE alerts SET ended_at = $2 WHERE id = $1 AND ended_at IS NULL`, alertID, endedAt)
	return err
}

// ---- Alerts: query used by the API (org-scoped like everything else) ----

func (s *Store) ListAlerts(ctx context.Context, orgID string, openOnly bool, limit int) ([]httpapi.Alert, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id::text, a.room_id::text, r.name, p.name, a.level,
		        a.started_at, a.ended_at, a.reason
		   FROM alerts a
		   JOIN rooms r ON r.id = a.room_id
		   JOIN properties p ON p.id = r.property_id
		  WHERE a.org_id = $1 AND ($2 = false OR a.ended_at IS NULL)
		  ORDER BY a.started_at DESC
		  LIMIT $3`, orgID, openOnly, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []httpapi.Alert
	for rows.Next() {
		var a httpapi.Alert
		if err := rows.Scan(&a.ID, &a.RoomID, &a.RoomName, &a.PropertyName, &a.Level,
			&a.StartedAt, &a.EndedAt, &a.Reason); err != nil {
			return nil, err
		}
		a.Open = a.EndedAt == nil
		out = append(out, a)
	}
	return out, rows.Err()
}
