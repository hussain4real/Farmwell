package finance

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

// requestInput unifies JSON, form-urlencoded, and multipart/form-data request payloads
// parsed by go.laravel.com/web's router middleware.
type requestInput struct {
	fields map[string]any
	files  map[string][]*web.Upload
}

type financeUploadsForm struct {
	Receipts          []*web.Upload `json:"receipts"`
	MilestoneEvidence []*web.Upload `json:"milestone_evidence"`
	Proof             *web.Upload   `json:"proof"`
}

func parseRequestInput(r *web.Request) (*requestInput, error) {
	in := &requestInput{
		fields: make(map[string]any),
		files:  make(map[string][]*web.Upload),
	}

	if err := r.ParseInput(); err != nil {
		return nil, err
	}

	var raw map[string]any
	if err := r.BindInto(&raw); err != nil {
		return nil, finactions.NewValidationError("body", "The request body is invalid.")
	}
	if raw != nil {
		in.fields = raw
	}

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		var uploads financeUploadsForm
		if err := r.BindInto(&uploads); err != nil {
			return nil, finactions.NewValidationError("body", "Unable to parse uploaded files.")
		}
		if len(uploads.Receipts) > 0 {
			in.files["receipts"] = uploads.Receipts
		}
		if len(uploads.MilestoneEvidence) > 0 {
			in.files["milestone_evidence"] = uploads.MilestoneEvidence
		}
		if uploads.Proof != nil {
			in.files["proof"] = []*web.Upload{uploads.Proof}
		}
	}

	return in, nil
}

func (in *requestInput) has(key string) bool {
	if _, ok := in.fields[key]; ok {
		return true
	}
	_, ok := in.fields[key+"[]"]
	return ok
}

func (in *requestInput) raw(key string) any {
	if v, ok := in.fields[key]; ok {
		return v
	}
	return in.fields[key+"[]"]
}

func (in *requestInput) string(key string) string {
	v := in.raw(key)
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	default:
		return ""
	}
}

func (in *requestInput) trimmedString(key string) string {
	return strings.TrimSpace(in.string(key))
}

func (in *requestInput) optionalString(key string) *string {
	s := in.trimmedString(key)
	if s == "" {
		return nil
	}
	return &s
}

func (in *requestInput) filled(key string) bool {
	return in.trimmedString(key) != ""
}

func (in *requestInput) int64(key string) (int64, bool, error) {
	s := in.trimmedString(key)
	if s == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, true, err
	}
	return n, true, nil
}

func (in *requestInput) fileList(key string) []*web.Upload {
	return in.files[strings.TrimSuffix(key, "[]")]
}

func (in *requestInput) firstFile(key string) *web.Upload {
	list := in.fileList(key)
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

func (in *requestInput) sliceMaps(key string) ([]map[string]any, bool) {
	if raw, ok := in.fields[key]; ok {
		if arr, ok := raw.([]any); ok {
			out := make([]map[string]any, 0, len(arr))
			for _, item := range arr {
				if m, ok := item.(map[string]any); ok {
					out = append(out, m)
				} else {
					return nil, false
				}
			}
			return out, true
		}
		return nil, false
	}

	// Support bracket-indexed form fields such as lines[0][description].
	prefix := key + "["
	indexed := make(map[int]map[string]any)
	maxIdx := -1
	for k, v := range in.fields {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		rest := strings.TrimPrefix(k, prefix)
		closeIdx := strings.IndexByte(rest, ']')
		if closeIdx <= 0 {
			continue
		}
		idx, err := strconv.Atoi(rest[:closeIdx])
		if err != nil || idx < 0 {
			continue
		}
		fieldPart := rest[closeIdx+1:]
		if !strings.HasPrefix(fieldPart, "[") || !strings.HasSuffix(fieldPart, "]") {
			continue
		}
		fieldName := fieldPart[1 : len(fieldPart)-1]
		if indexed[idx] == nil {
			indexed[idx] = make(map[string]any)
		}
		indexed[idx][fieldName] = v
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	if maxIdx < 0 {
		return nil, true
	}
	out := make([]map[string]any, 0, maxIdx+1)
	for i := 0; i <= maxIdx; i++ {
		if m, ok := indexed[i]; ok {
			out = append(out, m)
		}
	}
	return out, true
}

func mapFieldString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	default:
		return ""
	}
}

func resolveFinanceContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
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

func requireFinancePermission(r *web.Request, user *models.User, team *models.Team, perm enums.TeamPermission) *web.Response {
	allowed, err := policies.HasTeamPermission(r, user, team, perm)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}
	return nil
}

func handleFinanceError(err error) *web.Response {
	if errors.Is(err, finactions.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if verr, ok := errors.AsType[*finactions.ValidationError](err); ok {
		return web.InvalidErrors(verr.ToValidationErrors())
	}
	if limitErr, ok := errors.AsType[*services.ExportRowLimitError](err); ok {
		return web.Invalid(limitErr.Field, limitErr.Message)
	}
	return web.Fail(err)
}

func invalidMap(errs map[string]string) *web.Response {
	keys := make([]string, 0, len(errs))
	for k := range errs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var ve validation.Errors
	for _, k := range keys {
		ve.Add(k, errs[k])
	}
	return web.InvalidErrors(ve)
}

func redirectFinance(teamSlug, suffix string) *web.Response {
	return web.Redirect(middleware.TeamPath(teamSlug, suffix))
}

func parseDateTimeInput(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid date time")
}

func parseMoneyMinor(raw string, positiveOnly bool) (int64, error) {
	minor, err := support.ToMinorUnit(raw)
	if err != nil {
		return 0, err
	}
	if positiveOnly && minor <= 0 {
		return 0, support.ErrInvalidMoneyAmount
	}
	return minor, nil
}

func parseStrictDate(raw string) (date.Date, error) {
	return date.Parse(strings.TrimSpace(raw))
}

func scopedExists(ctx context.Context, table string, id int64, teamID int64, extra map[string]any) (bool, error) {
	q := db.Table(table).Where("id", "=", id).Where("team_id", "=", teamID)
	for col, val := range extra {
		q = q.Where(col, "=", val)
	}
	return q.Exists(ctx)
}

func validateScopedOptionalID(
	ctx context.Context,
	in *requestInput,
	errs map[string]string,
	field string,
	table string,
	teamID int64,
	extra map[string]any,
) *int64 {
	id, present, err := in.int64(field)
	if !present {
		return nil
	}
	if err != nil || id <= 0 {
		errs[field] = "The selected value must be a valid integer."
		return nil
	}
	ok, err := scopedExists(ctx, table, id, teamID, extra)
	if err != nil {
		errs[field] = "Unable to verify selection."
		return nil
	}
	if !ok {
		errs[field] = "The selected value is invalid."
		return nil
	}
	return &id
}

func validateScopedRequiredID(
	ctx context.Context,
	in *requestInput,
	errs map[string]string,
	field string,
	table string,
	teamID int64,
	extra map[string]any,
) (int64, bool) {
	id, present, err := in.int64(field)
	if !present || err != nil || id <= 0 {
		errs[field] = "The " + strings.ReplaceAll(field, "_", " ") + " field is required."
		return 0, false
	}
	ok, err := scopedExists(ctx, table, id, teamID, extra)
	if err != nil {
		errs[field] = "Unable to verify selection."
		return 0, false
	}
	if !ok {
		errs[field] = "The selected " + strings.ReplaceAll(field, "_", " ") + " is invalid."
		return 0, false
	}
	return id, true
}
