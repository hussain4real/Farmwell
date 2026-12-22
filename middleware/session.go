package middleware

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

// DefaultAuthenticatedSessionLifetime is used when extending database sessions and cookies for signed-in users.
const DefaultAuthenticatedSessionLifetime = 30 * 24 * time.Hour

const defaultSessionIdleLifetime = 120 * time.Minute

var (
	_ session.Store            = (*AuthenticatedDatabaseSessionStore)(nil)
	_ session.UserSessions     = (*AuthenticatedDatabaseSessionStore)(nil)
	_ session.GarbageCollector = (*AuthenticatedDatabaseSessionStore)(nil)
)

// AuthenticatedDatabaseSessionStore persists sessions in SQL while applying a longer idle
// lifetime to authenticated rows (user_id IS NOT NULL) during reads and garbage collection.
type AuthenticatedDatabaseSessionStore struct {
	table                 string
	connection            string
	lifetime              time.Duration
	authenticatedLifetime time.Duration
}

// NewAuthenticatedDatabaseSessionStore returns a database session store matching Laravel's
// sessions schema while preserving authenticated-session retention beyond guest idle expiry.
func NewAuthenticatedDatabaseSessionStore(
	table string,
	connection string,
	lifetime time.Duration,
	authenticatedLifetime time.Duration,
) *AuthenticatedDatabaseSessionStore {
	if strings.TrimSpace(table) == "" {
		table = "sessions"
	}
	if lifetime <= 0 {
		lifetime = defaultSessionIdleLifetime
	}
	if authenticatedLifetime <= 0 {
		authenticatedLifetime = DefaultAuthenticatedSessionLifetime
	}

	return &AuthenticatedDatabaseSessionStore{
		table:                 table,
		connection:            strings.TrimSpace(connection),
		lifetime:              lifetime,
		authenticatedLifetime: authenticatedLifetime,
	}
}

func (s *AuthenticatedDatabaseSessionStore) effectiveAuthenticatedLifetime() time.Duration {
	return max(s.lifetime, s.authenticatedLifetime)
}

func (s *AuthenticatedDatabaseSessionStore) queryCtx(ctx context.Context) context.Context {
	if s.connection != "" {
		ctx = db.Connection(ctx, s.connection)
	}
	return db.Writer(ctx)
}

// Read returns the payload for id, or nil, nil if the row is missing or expired for its auth state.
func (s *AuthenticatedDatabaseSessionStore) Read(ctx context.Context, id string) ([]byte, error) {
	type sessionRow struct {
		UserID       *int64
		Payload      string
		LastActivity time.Time
	}

	rows, err := db.Table(s.table).
		Select("user_id", "payload", "last_activity").
		Where("id", "=", id).
		Get[sessionRow](s.queryCtx(ctx))
	if err != nil || len(rows) == 0 {
		return nil, err
	}

	effective := s.lifetime
	if rows[0].UserID != nil {
		effective = s.effectiveAuthenticatedLifetime()
	}
	if rows[0].LastActivity.Before(date.Now(ctx).Add(-effective)) {
		return nil, nil
	}

	return []byte(rows[0].Payload), nil
}

// Write saves payload and request metadata for id without resurrecting destroyed existing sessions.
func (s *AuthenticatedDatabaseSessionStore) Write(ctx context.Context, id string, payload []byte, write session.Write) error {
	row := db.Values{
		"payload":       string(payload),
		"last_activity": date.Now(ctx),
		"ip_address":    nullableSessionString(write.IP),
		"user_agent":    nullableSessionString(write.UserAgent),
		"user_id":       nullableSessionString(write.UserID),
	}
	qCtx := s.queryCtx(ctx)
	if write.Existing {
		_, err := db.Table(s.table).Where("id", "=", id).Update(qCtx, row)
		return err
	}

	row["id"] = id
	_, err := db.Table(s.table).Upsert(qCtx, []db.Values{row}, []string{"id"}, nil)
	return err
}

// Destroy deletes the session row for id.
func (s *AuthenticatedDatabaseSessionStore) Destroy(ctx context.Context, id string) error {
	_, err := db.Table(s.table).Where("id", "=", id).Delete(s.queryCtx(ctx))
	return err
}

// DestroyOthers deletes every session row belonging to userID except the session with ID except.
func (s *AuthenticatedDatabaseSessionStore) DestroyOthers(ctx context.Context, userID, except string) error {
	_, err := db.Table(s.table).
		Where("user_id", "=", userID).
		Where("id", "<>", except).
		Delete(s.queryCtx(ctx))
	return err
}

// CollectGarbage deletes expired guest and authenticated session rows using each tier's idle limit.
func (s *AuthenticatedDatabaseSessionStore) CollectGarbage(ctx context.Context) error {
	now := date.Now(ctx)
	guestCutoff := now.Add(-s.lifetime)
	authCutoff := now.Add(-s.effectiveAuthenticatedLifetime())

	gcCtx := db.TrackWrites(s.queryCtx(ctx))
	_, err := db.Table(s.table).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("user_id").Where("last_activity", "<", guestCutoff)
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNotNull("user_id").Where("last_activity", "<", authCutoff)
		}).
		Delete(gcCtx)
	return err
}

func nullableSessionString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// StartFarmwellSession extends the session and XSRF-TOKEN cookie expiry for authenticated
// users running on the database session driver when cookies are not configured to expire on close.
// It must run outside StartSession (and inside EncryptCookies) so response cookies are already set.
type StartFarmwellSession struct {
	AuthenticatedLifetime time.Duration
}

func (m StartFarmwellSession) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil || !r.HasSession() {
		return res
	}

	cfg := config.From(r)
	if cfg == nil || cfg.Session.Driver != "database" || cfg.Session.ExpireOnClose {
		return res
	}

	userID, ok := r.Session().Value[string](session.UserIDKey)
	if !ok || strings.TrimSpace(userID) == "" {
		return res
	}

	lifetime := m.AuthenticatedLifetime
	if lifetime <= 0 {
		lifetime = DefaultAuthenticatedSessionLifetime
	}
	if cfg.Session.Lifetime > lifetime {
		lifetime = cfg.Session.Lifetime
	}

	expires := date.Now(r).Add(lifetime)
	maxAge := int(lifetime / time.Second)
	sessionCookie := cfg.Session.Cookie
	cookies := res.Cookies()
	for i, c := range cookies {
		if c.Name == sessionCookie || c.Name == "XSRF-TOKEN" {
			updated := *c
			updated.Expires = expires
			updated.MaxAge = maxAge
			cookies[i] = &updated
		}
	}

	return res
}
