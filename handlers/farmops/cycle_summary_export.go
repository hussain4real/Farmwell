package farmops

import (
	"net/http"
	"regexp"
	"strings"

	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/services"
)

var slugCleanPattern = regexp.MustCompile(`[^a-z0-9]+`)

// CycleSummaryPDF serves GET /{current_team}/farms/{farm}/production-cycles/{production_cycle}/summary-pdf.
func CycleSummaryPDF(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFieldWork(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}
	cycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}

	summary, err := farmopsact.BuildCycleSummaryExport(r, *team, farm, cycle, *user)
	if err != nil {
		return web.Fail(err)
	}

	pdfBytes, err := services.GenerateCycleSummaryPDF(r, summary.ToPDFData())
	if err != nil {
		return web.Fail(err)
	}

	slug := strings.Trim(slugCleanPattern.ReplaceAllString(strings.ToLower(farm.Name+"-"+cycle.Name), "-"), "-")
	if slug == "" {
		slug = "cycle"
	}
	filename := slug + "-summary.pdf"

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {"application/pdf"},
			"Content-Disposition":    {`attachment; filename="` + filename + `"`},
			"Cache-Control":          {"private, no-store"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: pdfBytes,
	}
}
