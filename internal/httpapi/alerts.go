package httpapi

import (
	"net/http"
	"time"
)

// Alert is one sustained-risk episode in a room.
type Alert struct {
	ID           string     `json:"id"`
	RoomID       string     `json:"room_id"`
	RoomName     string     `json:"room_name"`
	PropertyName string     `json:"property_name"`
	Level        string     `json:"level"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"` // null while open
	Open         bool       `json:"open"`
	Reason       string     `json:"reason"`
}

const maxAlerts = 100

// listAlerts returns the caller's organisation's alerts, newest first.
// ?state=open (default) or ?state=all.
func (s *Server) listAlerts(w http.ResponseWriter, r *http.Request) {
	org, ok := requireOrg(w, r)
	if !ok {
		return
	}
	var openOnly bool
	switch r.URL.Query().Get("state") {
	case "", "open":
		openOnly = true
	case "all":
		openOnly = false
	default:
		writeError(w, http.StatusBadRequest, "state must be open or all")
		return
	}
	as, err := s.db.ListAlerts(r.Context(), org, openOnly, maxAlerts)
	if err != nil {
		s.serverError(w, "list alerts", err)
		return
	}
	if as == nil {
		as = []Alert{}
	}
	writeJSON(w, http.StatusOK, as)
}
