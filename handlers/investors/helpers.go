package investors

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	invact "app/actions/investors"
	"app/middleware"
	"app/models"
	"app/support"
)

var decimalAmountPattern = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

func requireUser(r *web.Request) (*models.User, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, web.Abort(http.StatusForbidden)
	}
	return user, nil
}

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
	var vErr *invact.ValidationError
	if errors.As(err, &vErr) {
		return web.InvalidErrors(vErr.ToValidationErrors())
	}
	if errors.Is(err, invact.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, invact.ErrNotFound) {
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

func (p *parsedInput) int64Slice(key string) ([]int64, bool) {
	v, ok := p.values[key]
	if !ok || v == nil {
		return nil, true
	}
	var out []int64
	switch list := v.(type) {
	case []any:
		for _, item := range list {
			n, ok := toInt64(item)
			if !ok {
				return nil, false
			}
			out = append(out, n)
		}
	case []string:
		for _, s := range list {
			n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
			if err != nil {
				return nil, false
			}
			out = append(out, n)
		}
	case string:
		if strings.TrimSpace(list) == "" {
			return nil, true
		}
		n, err := strconv.ParseInt(strings.TrimSpace(list), 10, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	default:
		n, ok := toInt64(v)
		if !ok {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func toInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case int64:
		return t, true
	case int:
		return int64(t), true
	case float64:
		if t != float64(int64(t)) {
			return 0, false
		}
		return int64(t), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func (p *parsedInput) boolVal(key string) bool {
	s := strings.ToLower(p.str(key))
	return s == "1" || s == "true" || s == "yes" || s == "on"
}

func (p *parsedInput) has(key string) bool {
	_, ok := p.values[key]
	return ok
}

func (p *parsedInput) firstFile(key string) *web.Upload {
	files := p.files[key]
	if len(files) == 0 {
		return nil
	}
	return files[0]
}

func parseDateField(in *parsedInput, key string, required bool, errs *validation.Errors) (*date.Date, bool) {
	raw := in.str(key)
	if raw == "" {
		if required {
			errs.Add(key, fmt.Sprintf("The %s field is required.", strings.ReplaceAll(key, "_", " ")))
		}
		return nil, false
	}
	d, err := date.Parse(raw)
	if err != nil {
		errs.Add(key, fmt.Sprintf("The %s must be a valid date (YYYY-MM-DD).", strings.ReplaceAll(key, "_", " ")))
		return nil, false
	}
	return &d, true
}

func parseTimeField(in *parsedInput, key string, errs *validation.Errors) *time.Time {
	raw := in.str(key)
	if raw == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			u := t.UTC()
			return &u
		}
	}
	errs.Add(key, fmt.Sprintf("The %s must be a valid date.", strings.ReplaceAll(key, "_", " ")))
	return nil
}

func resolveTeamCurrency(r *web.Request, team models.Team) (string, error) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "finance").
		WhereEq("setting_key", "default_currency").
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return support.NormalizeCurrency("", "NGN")
		}
		return "", err
	}
	raw, _ := setting.Value.V["currency"].(string)
	return support.NormalizeCurrency(raw, "NGN")
}

func existsInTeam(r *web.Request, table string, teamID, id int64) (bool, error) {
	return db.Table(table).WhereEq("team_id", teamID).WhereEq("id", id).Exists(r)
}

func streamPDF(data []byte, filename string) *web.Response {
	return web.Stream(func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}).
		WithHeader("Content-Type", "application/pdf").
		WithHeader("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename)).
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

func isTruthyQuery(r *web.Request, key string) bool {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(key)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
