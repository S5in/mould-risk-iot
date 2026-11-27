package httpapi

import (
	"math"
	"net/http"
	"time"

	"github.com/S5in/mould-risk-iot/internal/risk"
)

// StaleAfter is how old the latest reading may be before the risk is flagged
// as out of date. Nodes report every 30 s, so 10 minutes means about 20
// missed readings in a row: the node is off, unplugged or out of Wi-Fi range.
const StaleAfter = 10 * time.Minute

// Disclaimer goes with every risk answer so no client can show the level
// without it. The project gives an indicator, not a survey or health advice.
const Disclaimer = "Indicator only, based on air temperature and humidity at one moment. " +
	"It is not a mould survey, a building inspection or health advice."

type riskResponse struct {
	RoomID         string        `json:"room_id"`
	Reading        Reading       `json:"reading"`
	AgeSeconds     int64         `json:"age_seconds"`
	Stale          bool          `json:"stale"`
	Level          string        `json:"level"` // "low", "medium" or "high"
	DewPointC      float64       `json:"dew_point_c"`
	SurfaceMarginC float64       `json:"surface_margin_c"`
	Reasons        []string      `json:"reasons"`
	Thresholds     thresholdsOut `json:"thresholds"`
	Disclaimer     string        `json:"disclaimer"`
}

// thresholdsOut shows the numbers the level was judged against, so the
// dashboard (and an examiner) can see exactly why a room is medium or high.
type thresholdsOut struct {
	RHMedium             float64 `json:"rh_medium"`
	RHHigh               float64 `json:"rh_high"`
	ColdSurfaceOffsetC   float64 `json:"cold_surface_offset_c"`
	SurfaceMarginMediumC float64 `json:"surface_margin_medium_c"`
}

// roomRisk assesses the room's latest reading with the risk package.
func (s *Server) roomRisk(w http.ResponseWriter, r *http.Request) {
	org, ok := requireOrg(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !uuidRE.MatchString(id) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	rd, found, err := s.db.LatestReading(r.Context(), org, id)
	if err != nil {
		s.serverError(w, "risk: latest reading", err)
		return
	}
	if !found {
		// Other org's room, no such room, or no readings yet: same answer.
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	a, err := risk.Assess(rd.TemperatureC, rd.HumidityRH, s.th)
	if err != nil {
		// Only possible with an impossible stored reading (e.g. RH 0), since
		// ingestion validates values; treat it as a server-side problem.
		s.serverError(w, "risk: assess", err)
		return
	}

	age := s.now().Sub(rd.Time)
	resp := riskResponse{
		RoomID:         id,
		Reading:        rd,
		AgeSeconds:     int64(age.Seconds()),
		Stale:          age > StaleAfter,
		Level:          a.Level.String(),
		DewPointC:      round1(a.DewPointC),
		SurfaceMarginC: round1(a.SurfaceMarginC),
		Reasons:        a.Reasons,
		Thresholds: thresholdsOut{
			RHMedium:             s.th.RHMedium,
			RHHigh:               s.th.RHHigh,
			ColdSurfaceOffsetC:   s.th.ColdSurfaceOffsetC,
			SurfaceMarginMediumC: s.th.SurfaceMarginMediumC,
		},
		Disclaimer: Disclaimer,
	}
	if resp.Stale {
		resp.Reasons = append(resp.Reasons,
			"the latest reading is more than 10 minutes old, so this may not reflect the room now")
	}
	writeJSON(w, http.StatusOK, resp)
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }
