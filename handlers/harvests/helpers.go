package harvests

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	harvestact "app/actions/harvests"
	"app/middleware"
	"app/models"
)

var decimalAmountPattern = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

func requireUserAndTeam(r *web.Request) (*models.User, *models.Team, *web.Response) {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	return user, team, nil
}

func handleActionError(err error) *web.Response {
	if err == nil {
		return nil
	}
	var vErr *harvestact.ValidationError
	if errors.As(err, &vErr) {
		return web.InvalidErrors(vErr.ToValidationErrors())
	}
	if errors.Is(err, harvestact.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}

type parsedInput struct {
	values map[string]any
	files  map[string][]*web.Upload
}

func readInput(r *web.Request) (*parsedInput, error) {
	out := &parsedInput{
		values: map[string]any{},
		files:  map[string][]*web.Upload{},
	}

	var raw map[string]any
	if err := r.BindInto(&raw); err != nil {
		return nil, err
	}
	for k, v := range raw {
		clean := strings.TrimSuffix(k, "[]")
		switch val := v.(type) {
		case *web.Upload:
			out.files[clean] = append(out.files[clean], val)
		case []*web.Upload:
			out.files[clean] = append(out.files[clean], val...)
		case []any:
			var uploads []*web.Upload
			for _, elem := range val {
				if u, ok := elem.(*web.Upload); ok {
					uploads = append(uploads, u)
				}
			}
			if len(uploads) > 0 {
				out.files[clean] = append(out.files[clean], uploads...)
			} else {
				out.values[clean] = val
			}
		default:
			out.values[clean] = v
		}
	}

	return out, nil
}

func (p *parsedInput) str(key string) string {
	v, ok := p.values[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case bool:
		return strconv.FormatBool(t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func (p *parsedInput) optStr(key string) *string {
	s := p.str(key)
	if s == "" {
		return nil
	}
	return &s
}

func (p *parsedInput) int64(key string) (int64, bool) {
	s := p.str(key)
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func (p *parsedInput) optInt64(key string) (*int64, bool) {
	s := p.str(key)
	if s == "" {
		return nil, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return nil, false
	}
	return &n, true
}

func (p *parsedInput) has(key string) bool {
	v, ok := p.values[key]
	if !ok || v == nil {
		return false
	}
	if s, isStr := v.(string); isStr {
		return strings.TrimSpace(s) != ""
	}
	return true
}

func parseDateField(in *parsedInput, key string, errs *validation.Errors) (date.Date, bool) {
	raw := in.str(key)
	if raw == "" {
		errs.Add(key, fmt.Sprintf("The %s field is required.", strings.ReplaceAll(key, "_", " ")))
		return date.Date{}, false
	}
	d, err := date.Parse(raw)
	if err != nil {
		errs.Add(key, fmt.Sprintf("The %s must be a valid date (YYYY-MM-DD).", strings.ReplaceAll(key, "_", " ")))
		return date.Date{}, false
	}
	return d, true
}

func existsInTeam(r *web.Request, table string, teamID, id int64) (bool, error) {
	return db.Table(table).WhereEq("team_id", teamID).WhereEq("id", id).Exists(r)
}

func existsInTeamAndFarm(r *web.Request, table string, teamID, farmID, id int64) (bool, error) {
	return db.Table(table).WhereEq("team_id", teamID).WhereEq("farm_id", farmID).WhereEq("id", id).Exists(r)
}

func streamXLSX(data []byte, filename string) *web.Response {
	return web.Stream(func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}).
		WithHeader("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet").
		WithHeader("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename)).
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

func reportListProps(p *pagination.Paginator[models.ReportArtifact]) *pagination.Paginator[map[string]any] {
	return p.Map(func(a models.ReportArtifact) map[string]any {
		return map[string]any{
			"id":              a.ID,
			"farm_id":         a.FarmID,
			"period_start":    a.PeriodStart.String(),
			"period_end":      a.PeriodEnd.String(),
			"status":          a.Status,
			"failure_message": a.FailureMessage,
		}
	})
}

func optionList(r *web.Request, table string, teamID int64, cols ...string) ([]map[string]any, error) {
	switch table {
	case "farms":
		rows, err := model.Query[models.Farm]().WhereEq("team_id", teamID).OrderBy("name").Get(r)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, map[string]any{"id": row.ID, "name": row.Name})
		}
		return out, nil
	case "commodities":
		rows, err := model.Query[models.Commodity]().WhereEq("team_id", teamID).OrderBy("name").Get(r)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, map[string]any{"id": row.ID, "name": row.Name})
		}
		return out, nil
	case "production_units":
		rows, err := model.Query[models.ProductionUnit]().WhereEq("team_id", teamID).OrderBy("name").Get(r)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, map[string]any{"id": row.ID, "farm_id": row.FarmID, "name": row.Name})
		}
		return out, nil
	case "production_cycles":
		rows, err := model.Query[models.ProductionCycle]().WhereEq("team_id", teamID).OrderBy("name").Get(r)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, map[string]any{"id": row.ID, "farm_id": row.FarmID, "name": row.Name})
		}
		return out, nil
	case "investor_agreements":
		rows, err := model.Query[models.InvestorAgreement]().WhereEq("team_id", teamID).OrderBy("title").Get(r)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, map[string]any{"id": row.ID, "farm_id": row.FarmID, "title": row.Title})
		}
		return out, nil
	}
	_ = cols
	return []map[string]any{}, nil
}
