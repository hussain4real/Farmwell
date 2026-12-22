package middleware

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// TeamRoutePrefix is the internal ServeMux prefix used for team-scoped routes so
// root-level /{current_team}/... URLs never collide with /reset-password/{token},
// /invitations/{invitation}/accept, /email/verify/{id}/{hash}, or /storage/{path...}.
const TeamRoutePrefix = "/_t/{current_team}"

const internalTeamPrefix = "/_t"

type originalTeamPathKey struct{}

type originalTeamPath struct {
	path    string
	rawPath string
}

var reservedFirstSegments = map[string]bool{
	"_t":                   true,
	"api":                  true,
	"app-version":          true,
	"auth":                 true,
	"broadcasting":         true,
	"build":                true,
	"confirm-password":     true,
	"email":                true,
	"forgot-password":      true,
	"invitations":          true,
	"login":                true,
	"logout":               true,
	"my-investments":       true,
	"passkeys":             true,
	"password":             true,
	"platform":             true,
	"privacy":              true,
	"push-check":           true,
	"register":             true,
	"reset-password":       true,
	"settings":             true,
	"storage":              true,
	"two-factor":           true,
	"two-factor-challenge": true,
	"up":                   true,
	"user":                 true,
	"verify-email":         true,
	"webhooks":             true,
}

var teamSecondSegments = map[string]bool{
	"notifications":       true,
	"dashboard":           true,
	"assistant":           true,
	"onboarding":          true,
	"farms":               true,
	"inventory":           true,
	"health":              true,
	"field-diary":         true,
	"farm-tasks":          true,
	"whatsapp-intakes":    true,
	"finance":             true,
	"harvests":            true,
	"ai-summaries":        true,
	"investors":           true,
	"investor-portal":     true,
	"commodities":         true,
	"farm-activities":     true,
	"investor-agreements": true,
	"evidence":            true,
	"investor-evidence":   true,
}

// TeamPath builds an external team-scoped URL path without ever emitting the internal /_t prefix.
func TeamPath(slug, suffix string) string {
	trimmedSlug := strings.Trim(slug, "/")
	trimmedSuffix := strings.TrimPrefix(suffix, "/")
	if trimmedSuffix == "" {
		return "/" + trimmedSlug
	}

	return "/" + trimmedSlug + "/" + trimmedSuffix
}

// RewriteTeamPath runs in the global middleware stack before ServeMux matching.
// Direct requests to /_t or /_t/* are rejected with 404; public /{team}/{section}...
// paths are rewritten to /_t/{team}/{section}... and restored after the response.
type RewriteTeamPath struct{}

func (RewriteTeamPath) Handle(r *web.Request, next web.Next) *web.Response {
	origPath := r.URL.Path
	origRawPath := r.URL.RawPath

	if origPath == internalTeamPrefix || strings.HasPrefix(origPath, internalTeamPrefix+"/") {
		return web.Abort(http.StatusNotFound)
	}

	if !shouldRewriteTeamPath(origPath) {
		return next(r)
	}

	if r.RequestURI == "" {
		r.RequestURI = r.URL.RequestURI()
	}

	ctx := context.WithValue(r.Context(), originalTeamPathKey{}, originalTeamPath{
		path:    origPath,
		rawPath: origRawPath,
	})
	r.URL.Path = internalTeamPrefix + origPath
	if origRawPath != "" {
		r.URL.RawPath = internalTeamPrefix + origRawPath
	}

	res := next(r.WithContext(ctx))

	r.URL.Path = origPath
	r.URL.RawPath = origRawPath

	return res
}

// RestoreTeamPath runs at the front of the web middleware stack after ServeMux matches
// /_t/{current_team}/... so sessions, CSRF, Inertia page.url, intended redirects, and
// handlers always observe the external /{current_team}/... path.
type RestoreTeamPath struct{}

func (RestoreTeamPath) Handle(r *web.Request, next web.Next) *web.Response {
	if orig, ok := r.Context().Value(originalTeamPathKey{}).(originalTeamPath); ok {
		r.URL.Path = orig.path
		r.URL.RawPath = orig.rawPath
	}

	return next(r)
}

func shouldRewriteTeamPath(path string) bool {
	trimmed := strings.TrimPrefix(path, "/")
	seg1, rest, ok := strings.Cut(trimmed, "/")
	if !ok || seg1 == "" || rest == "" {
		return false
	}

	seg2, _, _ := strings.Cut(rest, "/")
	if seg2 == "" {
		return false
	}

	return !reservedFirstSegments[seg1] && teamSecondSegments[seg2]
}
