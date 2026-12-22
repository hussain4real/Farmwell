package farmops

import (
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
)

func resolveTeamContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusUnauthorized)
	}
	team := middleware.CurrentTeam(r)
	if team == nil {
		return nil, nil, web.Abort(http.StatusNotFound)
	}
	return user, team, nil
}

func checkPermission(r *web.Request, user *models.User, team *models.Team, perms ...enums.TeamPermission) *web.Response {
	for _, perm := range perms {
		ok, err := policies.HasTeamPermission(r, user, team, perm)
		if err != nil {
			return web.Fail(err)
		}
		if ok {
			return nil
		}
	}
	return web.Abort(http.StatusForbidden)
}

func canViewFieldWork(r *web.Request, user *models.User, team *models.Team) *web.Response {
	return checkPermission(r, user, team, enums.TeamPermissionViewFarmOperations, enums.TeamPermissionManageFieldWork)
}

func canManageFieldWork(r *web.Request, user *models.User, team *models.Team) *web.Response {
	return checkPermission(r, user, team, enums.TeamPermissionManageFarmOperations, enums.TeamPermissionManageFieldWork)
}

func canViewFarmOps(r *web.Request, user *models.User, team *models.Team) *web.Response {
	return checkPermission(r, user, team, enums.TeamPermissionViewFarmOperations)
}

func canManageFarmOps(r *web.Request, user *models.User, team *models.Team) *web.Response {
	return checkPermission(r, user, team, enums.TeamPermissionManageFarmOperations)
}

func canManageFinance(r *web.Request, user *models.User, team *models.Team) *web.Response {
	return checkPermission(r, user, team, enums.TeamPermissionManageFinance)
}

func resolveFarm(r *web.Request, teamID int64, param string) (models.Farm, *web.Response) {
	id, err := r.PathInt(param)
	if err != nil || id <= 0 {
		return models.Farm{}, web.Abort(http.StatusNotFound)
	}
	farm, err := model.Query[models.Farm]().
		WhereEq("team_id", teamID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.Farm{}, web.Abort(http.StatusNotFound)
		}
		return models.Farm{}, web.Fail(err)
	}
	return farm, nil
}

func resolveUnit(r *web.Request, teamID, farmID int64, param string) (models.ProductionUnit, *web.Response) {
	id, err := r.PathInt(param)
	if err != nil || id <= 0 {
		return models.ProductionUnit{}, web.Abort(http.StatusNotFound)
	}
	unit, err := model.Query[models.ProductionUnit]().
		WhereEq("team_id", teamID).
		WhereEq("farm_id", farmID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.ProductionUnit{}, web.Abort(http.StatusNotFound)
		}
		return models.ProductionUnit{}, web.Fail(err)
	}
	return unit, nil
}

func resolveCycle(r *web.Request, teamID, farmID int64, param string) (models.ProductionCycle, *web.Response) {
	id, err := r.PathInt(param)
	if err != nil || id <= 0 {
		return models.ProductionCycle{}, web.Abort(http.StatusNotFound)
	}
	cycle, err := model.Query[models.ProductionCycle]().
		WhereEq("team_id", teamID).
		WhereEq("farm_id", farmID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.ProductionCycle{}, web.Abort(http.StatusNotFound)
		}
		return models.ProductionCycle{}, web.Fail(err)
	}
	return cycle, nil
}

func resolveProductionLog(r *web.Request, teamID, farmID, cycleID int64, param string) (models.ProductionLog, *web.Response) {
	id, err := r.PathInt(param)
	if err != nil || id <= 0 {
		return models.ProductionLog{}, web.Abort(http.StatusNotFound)
	}
	log, err := model.Query[models.ProductionLog]().
		WhereEq("team_id", teamID).
		WhereEq("farm_id", farmID).
		WhereEq("production_cycle_id", cycleID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.ProductionLog{}, web.Abort(http.StatusNotFound)
		}
		return models.ProductionLog{}, web.Fail(err)
	}
	return log, nil
}

func resolveTask(r *web.Request, teamID int64, param string) (models.FarmTask, *web.Response) {
	id, err := r.PathInt(param)
	if err != nil || id <= 0 {
		return models.FarmTask{}, web.Abort(http.StatusNotFound)
	}
	task, err := model.Query[models.FarmTask]().
		WhereEq("team_id", teamID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.FarmTask{}, web.Abort(http.StatusNotFound)
		}
		return models.FarmTask{}, web.Fail(err)
	}
	return task, nil
}

func resolveIntake(r *web.Request, teamID int64, param string) (models.WhatsappIntake, *web.Response) {
	id, err := r.PathInt(param)
	if err != nil || id <= 0 {
		return models.WhatsappIntake{}, web.Abort(http.StatusNotFound)
	}
	intake, err := model.Query[models.WhatsappIntake]().
		WhereEq("team_id", teamID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.WhatsappIntake{}, web.Abort(http.StatusNotFound)
		}
		return models.WhatsappIntake{}, web.Fail(err)
	}
	return intake, nil
}

func handleActionError(err error) *web.Response {
	if err == nil {
		return nil
	}
	var ve *farmopsact.ValidationError
	if errors.As(err, &ve) {
		errs := validation.Errors{}
		for field, msg := range ve.Fields {
			errs.Add(field, msg)
		}
		return web.InvalidErrors(errs)
	}
	if isNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}

func invalidMap(fields map[string]string) *web.Response {
	errs := validation.Errors{}
	for field, msg := range fields {
		errs.Add(field, msg)
	}
	return web.InvalidErrors(errs)
}

func isMultipartRequest(r *web.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data")
}

func parseInputMap(r *web.Request) (map[string]any, []*multipart.FileHeader, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			return nil, nil, err
		}
		out := map[string]any{}
		for k, vals := range r.MultipartForm.Value {
			if len(vals) == 1 {
				out[k] = vals[0]
			} else if len(vals) > 1 {
				out[k] = vals
			}
		}
		files := r.MultipartForm.File["evidence"]
		if len(files) == 0 {
			files = r.MultipartForm.File["evidence[]"]
		}
		return out, files, nil
	}

	if strings.Contains(ct, "application/json") {
		out := map[string]any{}
		body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			return nil, nil, err
		}
		if len(strings.TrimSpace(string(body))) == 0 {
			return out, nil, nil
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, nil, err
		}
		return out, nil, nil
	}

	if err := r.ParseForm(); err != nil {
		return nil, nil, err
	}
	out := map[string]any{}
	for k, vals := range r.PostForm {
		if len(vals) == 1 {
			out[k] = vals[0]
		} else if len(vals) > 1 {
			out[k] = vals
		}
	}
	return out, nil, nil
}

func mapHas(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func mapString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return strings.TrimSpace(t.String())
	case float64:
		return strings.TrimSpace(strconv.FormatFloat(t, 'f', -1, 64))
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func mapStringPtr(m map[string]any, key string) *string {
	s := mapString(m, key)
	if s == "" {
		return nil
	}
	return &s
}

func mapInt64Ptr(m map[string]any, key string) (*int64, bool) {
	v, exists := m[key]
	if !exists || v == nil {
		return nil, true
	}
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil, true
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, false
		}
		return &n, true
	case float64:
		if t != float64(int64(t)) {
			return nil, false
		}
		n := int64(t)
		return &n, true
	case int64:
		n := t
		return &n, true
	case int:
		n := int64(t)
		return &n, true
	default:
		return nil, false
	}
}

func mapDecimalPtr(m map[string]any, key string) (*numeric.Decimal, bool) {
	v, exists := m[key]
	if !exists || v == nil {
		return nil, true
	}
	s := mapString(m, key)
	if s == "" {
		return nil, true
	}
	d, err := numeric.Parse(s)
	if err != nil {
		return nil, false
	}
	return &d, true
}

func mapDatePtr(m map[string]any, key string) (*date.Date, bool) {
	v, exists := m[key]
	if !exists || v == nil {
		return nil, true
	}
	s := mapString(m, key)
	if s == "" {
		return nil, true
	}
	if len(s) >= 10 {
		s = s[:10]
	}
	d, err := date.Parse(s)
	if err != nil {
		return nil, false
	}
	return &d, true
}

func mapTimePtr(m map[string]any, key string) (*time.Time, bool) {
	s := mapString(m, key)
	if s == "" {
		return nil, true
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			utc := t.UTC()
			return &utc, true
		}
	}
	return nil, false
}

func mapBool(m map[string]any, key string) bool {
	v, exists := m[key]
	if !exists || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "true" || s == "yes" || s == "on"
	case float64:
		return t != 0
	case int:
		return t != 0
	default:
		return false
	}
}

func mapInt64Slice(m map[string]any, key string) ([]int64, bool) {
	v, exists := m[key]
	if !exists || v == nil {
		return nil, true
	}
	switch t := v.(type) {
	case []any:
		out := make([]int64, 0, len(t))
		for _, elem := range t {
			n, ok := mapInt64Ptr(map[string]any{"x": elem}, "x")
			if !ok || n == nil {
				return nil, false
			}
			out = append(out, *n)
		}
		return out, true
	case []string:
		out := make([]int64, 0, len(t))
		for _, s := range t {
			n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
			if err != nil {
				return nil, false
			}
			out = append(out, n)
		}
		return out, true
	case string:
		if strings.TrimSpace(t) == "" {
			return []int64{}, true
		}
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err != nil {
			return nil, false
		}
		return []int64{n}, true
	default:
		return nil, false
	}
}

func mapObject(m map[string]any, key string) map[string]any {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	if obj, ok := v.(map[string]any); ok {
		return obj
	}
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		var obj map[string]any
		if json.Unmarshal([]byte(s), &obj) == nil {
			return obj
		}
	}
	return nil
}

func recordExistsForTeam(r *web.Request, table string, teamID, id int64, extra ...[2]any) (bool, error) {
	q := db.Table(table).Where("team_id", "=", teamID).Where("id", "=", id)
	for _, pair := range extra {
		col, _ := pair[0].(string)
		q = q.Where(col, "=", pair[1])
	}
	return q.Exists(r)
}

func validateLength(errs map[string]string, field, val string, maxLen int) {
	if len([]rune(val)) > maxLen {
		errs[field] = "The " + field + " field must not be greater than " + strconv.Itoa(maxLen) + " characters."
	}
}

func teamRedirect(teamSlug, suffix string) *web.Response {
	return web.Redirect(middleware.TeamPath(teamSlug, suffix))
}

func isNotFound(err error) bool {
	_, ok := errors.AsType[*db.NotFoundError](err)
	return ok
}

func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}
