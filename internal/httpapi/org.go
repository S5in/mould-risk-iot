package httpapi

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/S5in/mould-risk-iot/internal/auth"
)

type ctxKey int

const (
	orgKey ctxKey = iota
	userKey
	roleKey
)

// withOrg returns a copy of ctx carrying the caller's organisation ID.
// Only the auth middleware calls this; handlers never read the org from the
// URL, query string or body.
func withOrg(ctx context.Context, orgID string) context.Context {
	return context.WithValue(ctx, orgKey, orgID)
}

func orgFrom(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(orgKey).(string)
	return v, ok && v != ""
}

// RoleFrom returns the caller's role ("admin" or "viewer"), or "" if unknown.
func RoleFrom(ctx context.Context) string {
	v, _ := ctx.Value(roleKey).(string)
	return v
}

// TokenVerifier checks a login token and returns what it says.
type TokenVerifier interface {
	Verify(token string) (*auth.Claims, error)
}

// requireAuth lets a request through only with a valid
// "Authorization: Bearer <token>" header. The organisation, user and role
// from the verified token are put into the request context.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
			unauthorised(w)
			return
		}
		c, err := s.tokens.Verify(strings.TrimSpace(token))
		if err != nil {
			unauthorised(w) // never say why: expired, forged, wrong key all look the same
			return
		}
		ctx := withOrg(r.Context(), c.OrgID)
		ctx = context.WithValue(ctx, userKey, c.Subject)
		ctx = context.WithValue(ctx, roleKey, c.Role)
		next(w, r.WithContext(ctx))
	}
}

func unauthorised(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="mould-risk-api"`)
	writeError(w, http.StatusUnauthorized, "not signed in")
}

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// requireOrg returns the caller's org, or writes 401 and returns ok=false.
// requireAuth already guarantees an org; this is a second line of defence in
// case a route is ever registered without requireAuth.
func requireOrg(w http.ResponseWriter, r *http.Request) (string, bool) {
	org, ok := orgFrom(r.Context())
	if !ok {
		unauthorised(w)
		return "", false
	}
	return org, true
}
