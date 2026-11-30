// Package httpapi holds the REST API's HTTP handlers. It depends on small
// interfaces, not on the database driver, so handlers can be tested with fakes.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/S5in/mould-risk-iot/internal/risk"
)

// Property, Room and Reading are the shapes the API returns as JSON.
type Property struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Room struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Reading struct {
	Time         time.Time `json:"time"`
	TemperatureC float64   `json:"temperature_c"`
	HumidityRH   float64   `json:"humidity_rh"`
}

// HourlyReading is the average of one room's readings over one hour. Used for
// the 7-day chart, where raw 30-second readings would be ~20,000 points.
type HourlyReading struct {
	Hour         time.Time `json:"hour"` // start of the hour
	TemperatureC float64   `json:"temperature_c"`
	HumidityRH   float64   `json:"humidity_rh"`
	Count        int       `json:"count"` // readings averaged; 120 for a full hour at 30 s
}

// Store is everything the handlers need from the database. Every method that
// returns tenant data takes orgID and must filter by it: that is the
// organisation-isolation rule. found=false means "no such thing in this
// organisation", which the handlers turn into 404.
type Store interface {
	Ping(ctx context.Context) error
	ListProperties(ctx context.Context, orgID string) ([]Property, error)
	ListRooms(ctx context.Context, orgID, propertyID string) (rooms []Room, found bool, err error)
	LatestReading(ctx context.Context, orgID, roomID string) (r Reading, found bool, err error)
	Readings(ctx context.Context, orgID, roomID string, since time.Time, limit int) (rs []Reading, found bool, err error)
	HourlyReadings(ctx context.Context, orgID, roomID string, since time.Time) (hs []HourlyReading, found bool, err error)
	// UserByEmail is the one lookup that is not org-scoped: at login we do not
	// know the org yet. Emails are unique across all orgs.
	UserByEmail(ctx context.Context, email string) (u User, found bool, err error)
	ListAlerts(ctx context.Context, orgID string, openOnly bool, limit int) ([]Alert, error)
}

// Server wires dependencies to routes.
type Server struct {
	db     Store
	tokens Tokens
	log    *slog.Logger
	th     risk.Thresholds
	now    func() time.Time // replaceable in tests
}

// New builds a server with the default risk thresholds.
func New(db Store, tokens Tokens, log *slog.Logger) *Server {
	return &Server{db: db, tokens: tokens, log: log, th: risk.DefaultThresholds(), now: time.Now}
}

// SetThresholds replaces the risk thresholds, refusing values that do not make sense.
func (s *Server) SetThresholds(th risk.Thresholds) error {
	if err := th.Validate(); err != nil {
		return err
	}
	s.th = th
	return nil
}

// Tokens issues tokens at login and verifies them on every protected request.
type Tokens interface {
	TokenIssuer
	TokenVerifier
}

// Handler returns the router. Only /health and login are public; every other
// route is wrapped in requireAuth, which takes the organisation from the token.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /v1/auth/login", s.login)
	mux.HandleFunc("GET /v1/properties", s.requireAuth(s.listProperties))
	mux.HandleFunc("GET /v1/properties/{id}/rooms", s.requireAuth(s.listRooms))
	mux.HandleFunc("GET /v1/rooms/{id}/readings/latest", s.requireAuth(s.latestReading))
	mux.HandleFunc("GET /v1/rooms/{id}/readings", s.requireAuth(s.readings))
	mux.HandleFunc("GET /v1/rooms/{id}/readings/hourly", s.requireAuth(s.hourlyReadings))
	mux.HandleFunc("GET /v1/rooms/{id}/risk", s.requireAuth(s.roomRisk))
	mux.HandleFunc("GET /v1/alerts", s.requireAuth(s.listAlerts))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// health reports 200 if the database answers within 2 seconds, otherwise 503.
// It never returns error details to the caller (they could leak internals);
// the detail goes to the server log instead.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		s.log.Error("health: database ping failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
