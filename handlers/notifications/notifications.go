package notifications

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	notifact "app/actions/notifications"
	"app/middleware"
	"app/models"
	"app/support"
)

var validSnoozePresets = []string{"1h", "3h", "tomorrow", "next_week"}

func Index(r *web.Request) *web.Response {
	user, team, errResp := resolveContext(r)
	if errResp != nil {
		return errResp
	}

	filter := resolveFilter(r)
	category := resolveCategory(r)

	var query *model.Builder[models.WorkspaceNotification]
	var err error
	switch filter {
	case "snoozed":
		query, err = notifact.SnoozedInbox(r, *team, *user)
	case "archived":
		query, err = notifact.ArchivedInbox(r, *team, *user)
	default:
		query, err = notifact.ActiveInbox(r, *team, *user)
		if err == nil && filter == "unread" {
			query = query.WhereNull("read_at")
		}
	}
	if err != nil {
		return web.Fail(err)
	}

	query = notifact.FilterCategory(query, category)
	paginator, err := query.OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	paginator = paginator.WithQueryString()

	presented, err := notifact.Present(r, *team, paginator.Items())
	if err != nil {
		return web.Fail(err)
	}
	presentedByID := make(map[int64]notifact.PresentedNotification, len(presented))
	for _, item := range presented {
		presentedByID[item.ID] = item
	}
	mapped := paginator.Map(func(n models.WorkspaceNotification) notifact.PresentedNotification {
		return presentedByID[n.ID]
	})

	unread, err := unreadCount(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}
	snoozedQuery, err := notifact.SnoozedInbox(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}
	snoozedCount, err := snoozedQuery.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	archivedQuery, err := notifact.ArchivedInbox(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}
	archivedCount, err := archivedQuery.Count(r)
	if err != nil {
		return web.Fail(err)
	}

	prefs := notifact.PreferencesForUser(*user).ToFrontend(date.Now(r).UTC())

	return inertia.Render("notifications/Index", inertia.Props{
		"notifications": mapped,
		"filter":        filter,
		"category":      category,
		"counts": map[string]int{
			"unread":   unread,
			"snoozed":  snoozedCount,
			"archived": archivedCount,
		},
		"pausedUntil": prefs.PausedUntil,
	})
}

func Count(r *web.Request) *web.Response {
	user, team, errResp := resolveContext(r)
	if errResp != nil {
		return errResp
	}

	count, err := unreadCount(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"unreadCount": count,
	}).WithHeader("Cache-Control", "private, no-store")
}

func Recent(r *web.Request) *web.Response {
	user, team, errResp := resolveContext(r)
	if errResp != nil {
		return errResp
	}

	unreadOnly := r.URL.Query().Get("filter") == "unread"
	category := resolveCategory(r)

	query, err := notifact.ActiveInbox(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}
	if unreadOnly {
		query = query.WhereNull("read_at")
	}
	query = notifact.FilterCategory(query, category)

	items, err := query.OrderByDesc("id").Limit(12).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	presented, err := notifact.Present(r, *team, items)
	if err != nil {
		return web.Fail(err)
	}
	count, err := unreadCount(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}
	prefs := notifact.PreferencesForUser(*user).ToFrontend(date.Now(r).UTC())

	return web.JSON(map[string]any{
		"unreadCount":   count,
		"notifications": presented,
		"pausedUntil":   prefs.PausedUntil,
	}).WithHeader("Cache-Control", "private, no-store")
}

func Open(r *web.Request) *web.Response {
	user, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}
	_ = user

	dest, err := notifact.Destination(r, *team, *notice)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(dest)
}

func Read(r *web.Request) *web.Response {
	_, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}

	updates := db.Values{}
	if notice.ReadAt == nil {
		updates["read_at"] = date.Now(r).UTC()
	}
	if notice.SnoozedUntil != nil {
		updates["snoozed_until"] = nil
	}
	if len(updates) > 0 {
		if err := model.Update(r, notice, updates); err != nil {
			return web.Fail(err)
		}
	}

	dest, err := notifact.Destination(r, *team, *notice)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(dest)
}

func ToggleRead(r *web.Request) *web.Response {
	user, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}

	var readAt *time.Time
	var readAtISO *string
	if notice.ReadAt == nil {
		now := date.Now(r).UTC()
		readAt = &now
		s := now.Format(time.RFC3339Nano)
		readAtISO = &s
	}

	if err := model.Update(r, notice, db.Values{"read_at": readAt}); err != nil {
		return web.Fail(err)
	}

	if r.WantsJSON() {
		count, err := unreadCount(r, *team, *user)
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]any{
			"unreadCount": count,
			"readAt":      readAtISO,
		})
	}

	return web.Back()
}

func Archive(r *web.Request) *web.Response {
	user, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}

	now := date.Now(r).UTC()
	if err := model.Update(r, notice, db.Values{
		"archived_at":   now,
		"snoozed_until": nil,
	}); err != nil {
		return web.Fail(err)
	}

	undoURL := notificationActionURL(r, "notifications.unarchive", team.Slug, notice.ID, "/unarchive")
	toast := support.InfoToast(lang.Get(r, "Notification archived.")).
		Action(lang.Get(r, "Undo"), undoURL, "post", nil, false)

	return respondWithToast(r, *team, *user, toast)
}

func Unarchive(r *web.Request) *web.Response {
	user, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}

	if err := model.Update(r, notice, db.Values{"archived_at": nil}); err != nil {
		return web.Fail(err)
	}

	toast := support.SuccessToast(lang.Get(r, "Notification restored."))
	return respondWithToast(r, *team, *user, toast)
}

func Snooze(r *web.Request) *web.Response {
	user, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}

	var input struct {
		Preset string `json:"preset" form:"preset"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if !slices.Contains(validSnoozePresets, input.Preset) {
		return web.Invalid("preset", "The selected preset is invalid.")
	}

	prefs := notifact.PreferencesForUser(*user)
	tz := prefs.Timezone()
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}

	snoozedUntil := support.ResolveSnoozePreset(input.Preset, tz, date.Now(r).UTC())
	if err := model.Update(r, notice, db.Values{
		"snoozed_until": snoozedUntil,
		"archived_at":   nil,
	}); err != nil {
		return web.Fail(err)
	}

	undoURL := notificationActionURL(r, "notifications.unsnooze", team.Slug, notice.ID, "/unsnooze")
	toast := support.InfoToast(lang.Get(r, "Notification snoozed.")).
		Description(lang.Get(r, "Will return on :time.", "time", snoozedUntil.In(loc).Format("Jan 2, 15:04"))).
		Action(lang.Get(r, "Undo"), undoURL, "post", nil, false)

	return respondWithToast(r, *team, *user, toast)
}

func Unsnooze(r *web.Request) *web.Response {
	user, team, notice, errResp := resolveNotice(r)
	if errResp != nil {
		return errResp
	}

	if err := model.Update(r, notice, db.Values{"snoozed_until": nil}); err != nil {
		return web.Fail(err)
	}

	toast := support.SuccessToast(lang.Get(r, "Notification moved back to inbox."))
	return respondWithToast(r, *team, *user, toast)
}

func ReadAll(r *web.Request) *web.Response {
	user, team, errResp := resolveContext(r)
	if errResp != nil {
		return errResp
	}

	active, err := notifact.ActiveInbox(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := active.WhereNull("read_at").Update(r, db.Values{"read_at": date.Now(r).UTC()}); err != nil {
		return web.Fail(err)
	}

	toast := support.SuccessToast(lang.Get(r, "All notifications marked as read."))
	return respondWithToast(r, *team, *user, toast)
}

func resolveContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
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

func resolveNotice(r *web.Request) (*models.User, *models.Team, *models.WorkspaceNotification, *web.Response) {
	user, team, errResp := resolveContext(r)
	if errResp != nil {
		return nil, nil, nil, errResp
	}

	id, err := r.PathInt("notification")
	if err != nil || id <= 0 {
		return nil, nil, nil, web.Abort(http.StatusNotFound)
	}

	inbox, err := notifact.Inbox(r, *team, *user)
	if err != nil {
		return nil, nil, nil, web.Fail(err)
	}
	notice, err := inbox.WhereEq("id", id).First(r)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, nil, web.Abort(http.StatusNotFound)
		}
		return nil, nil, nil, web.Fail(err)
	}

	return user, team, &notice, nil
}

func resolveFilter(r *web.Request) string {
	switch r.URL.Query().Get("filter") {
	case "unread":
		return "unread"
	case "snoozed":
		return "snoozed"
	case "archived":
		return "archived"
	default:
		return "all"
	}
}

func resolveCategory(r *web.Request) string {
	switch r.URL.Query().Get("category") {
	case support.NotificationCategoryFinance:
		return support.NotificationCategoryFinance
	case support.NotificationCategoryOperations:
		return support.NotificationCategoryOperations
	default:
		return "all"
	}
}

func unreadCount(r *web.Request, team models.Team, user models.User) (int, error) {
	active, err := notifact.ActiveInbox(r, team, user)
	if err != nil {
		return 0, err
	}
	return active.WhereNull("read_at").Count(r)
}

func respondWithToast(r *web.Request, team models.Team, user models.User, toast *support.Toast) *web.Response {
	if r.WantsJSON() {
		count, err := unreadCount(r, team, user)
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]any{
			"unreadCount": count,
			"toast":       toast.ToMap(),
		})
	}

	toast.Flash(r)
	return web.Back()
}

func notificationActionURL(r *web.Request, _ string, teamSlug string, noticeID int64, suffix string) string {
	return urls.To(r, middleware.TeamPath(teamSlug, "notifications/"+itoa(noticeID)+suffix))
}

func itoa(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
