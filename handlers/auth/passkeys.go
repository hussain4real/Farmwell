package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

const (
	passkeyRegisterSessionKey = "passkeys.registration"
	passkeyLoginSessionKey    = "passkeys.login"
)

type StorePasskeyForm struct {
	Name       string         `json:"name"`
	Credential map[string]any `json:"credential"`
}

func (f *StorePasskeyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
	)
}

type PasskeyLoginForm struct {
	Credential map[string]any `json:"credential"`
}

func (f *PasskeyLoginForm) Rules() validation.Rules {
	return validation.For(f)
}

type webauthnUser struct {
	user        *models.User
	userHandle  []byte
	credentials []webauthn.Credential
}

func (u webauthnUser) WebAuthnID() []byte {
	return u.userHandle
}

func (u webauthnUser) WebAuthnName() string {
	if u.user.Email != nil && *u.user.Email != "" {
		return *u.user.Email
	}
	if u.user.Phone != nil && *u.user.Phone != "" {
		return *u.user.Phone
	}
	return u.user.Name
}

func (u webauthnUser) WebAuthnDisplayName() string {
	return u.user.Name
}

func (u webauthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.credentials
}

func buildWebAuthn(r *web.Request) (*webauthn.WebAuthn, error) {
	cfg := config.From(r)
	appURL := strings.TrimSpace(cfg.App.URL)
	if appURL == "" {
		appURL = r.Root()
	}

	parsed, err := url.Parse(appURL)
	if err != nil || parsed.Hostname() == "" {
		parsed, _ = url.Parse("https://" + r.Hostname())
	}

	rpID := parsed.Hostname()
	origin := parsed.Scheme + "://" + parsed.Host
	if parsed.Scheme == "" || parsed.Host == "" {
		origin = r.Root()
	}

	origins := append([]string{origin}, config.ReadEnv(config.Root()).List("PASSKEYS_ALLOWED_ORIGINS")...)

	displayName := cfg.App.Name
	if displayName == "" {
		displayName = "Farmwell"
	}

	return webauthn.New(&webauthn.Config{
		RPDisplayName: displayName,
		RPID:          rpID,
		RPOrigins:     origins,
	})
}

func deriveUserHandle(ctx context.Context, userID int64) []byte {
	secret := config.ReadEnv(config.Root()).String("PASSKEYS_USER_HANDLE_SECRET", config.From(ctx).App.Key)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("farmwell-passkey-user:"))
	mac.Write([]byte(strconv.FormatInt(userID, 10)))
	return mac.Sum(nil)
}

func loadWebAuthnUser(ctx context.Context, user *models.User) (webauthnUser, error) {
	rows, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		Get(ctx)
	if err != nil {
		return webauthnUser{}, err
	}

	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		raw, err := json.Marshal(row.Credential.V)
		if err != nil {
			continue
		}
		var cred webauthn.Credential
		if err := json.Unmarshal(raw, &cred); err != nil {
			continue
		}
		creds = append(creds, cred)
	}

	return webauthnUser{
		user:        user,
		userHandle:  deriveUserHandle(ctx, user.ID),
		credentials: creds,
	}, nil
}

// ListPasskeys returns the authenticated user's registered passkeys without raw credential payloads.
func ListPasskeys(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	rows, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		OrderByDesc("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]any{
			"id":            row.ID,
			"name":          row.Name,
			"credential_id": row.CredentialID,
			"created_at":    row.CreatedAt,
			"last_used_at":  row.LastUsedAt,
		})
	}

	return web.JSON(map[string]any{"passkeys": items})
}

// PasskeyRegisterOptions serves GET /user/passkeys/options matching @laravel/passkeys.
func PasskeyRegisterOptions(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	wa, err := buildWebAuthn(r)
	if err != nil {
		return web.Fail(err)
	}

	waUser, err := loadWebAuthnUser(r, user)
	if err != nil {
		return web.Fail(err)
	}

	creation, sessionData, err := wa.BeginRegistration(
		waUser,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationPreferred,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Put(passkeyRegisterSessionKey, sessionData)

	return web.JSON(map[string]any{
		"options": creation.Response,
	})
}

// StorePasskey serves POST /user/passkeys matching @laravel/passkeys.
func StorePasskey(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	form, err := r.Validate[StorePasskeyForm]()
	if err != nil {
		return web.Fail(err)
	}
	if len(form.Credential) == 0 {
		return web.Invalid("credential", "The passkey credential payload is required.")
	}

	sessionData, ok := r.Session().Pull[webauthn.SessionData](passkeyRegisterSessionKey)
	if !ok || len(sessionData.Challenge) == 0 {
		return web.JSON(map[string]any{
			"message": "The passkey registration session has expired.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	wa, err := buildWebAuthn(r)
	if err != nil {
		return web.Fail(err)
	}

	waUser, err := loadWebAuthnUser(r, user)
	if err != nil {
		return web.Fail(err)
	}

	rawCredential, err := json.Marshal(form.Credential)
	if err != nil {
		return web.JSON(map[string]any{
			"message": "Invalid passkey registration payload.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	parsed, err := protocol.ParseCredentialCreationResponseBytes(rawCredential)
	if err != nil {
		return web.JSON(map[string]any{
			"message": "Invalid passkey registration payload.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	cred, err := wa.CreateCredential(waUser, sessionData, parsed)
	if err != nil {
		return web.JSON(map[string]any{
			"message": "Failed to verify passkey registration.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	credBytes, err := json.Marshal(cred)
	if err != nil {
		return web.Fail(err)
	}
	var credMap map[string]any
	if err := json.Unmarshal(credBytes, &credMap); err != nil {
		return web.Fail(err)
	}

	passkey := models.Passkey{
		UserID:       user.ID,
		Name:         form.Name,
		CredentialID: base64.RawURLEncoding.EncodeToString(cred.ID),
		Credential:   db.NewJSON(credMap),
	}
	if err := model.Create(r, &passkey); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"id":   strconv.FormatInt(passkey.ID, 10),
		"name": passkey.Name,
	}).WithStatus(http.StatusCreated)
}

// DestroyPasskey serves DELETE /user/passkeys/{passkey}.
func DestroyPasskey(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	id, err := r.PathInt("passkey")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	passkey, err := model.Query[models.Passkey]().
		WhereEq("id", id).
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := model.Delete(r, &passkey); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	return web.Back()
}

// PasskeyLoginOptions serves GET /passkeys/login/options matching @laravel/passkeys.
func PasskeyLoginOptions(r *web.Request) *web.Response {
	wa, err := buildWebAuthn(r)
	if err != nil {
		return web.Fail(err)
	}

	assertion, sessionData, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Put(passkeyLoginSessionKey, sessionData)

	return web.JSON(map[string]any{
		"options": assertion.Response,
	})
}

// PasskeyLogin serves POST /passkeys/login matching @laravel/passkeys.
func PasskeyLogin(r *web.Request) *web.Response {
	form, err := r.Validate[PasskeyLoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	if len(form.Credential) == 0 {
		return web.Invalid("credential", "The passkey credential payload is required.")
	}

	sessionData, ok := r.Session().Pull[webauthn.SessionData](passkeyLoginSessionKey)
	if !ok || len(sessionData.Challenge) == 0 {
		return web.JSON(map[string]any{
			"message": "The passkey login session has expired.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	wa, err := buildWebAuthn(r)
	if err != nil {
		return web.Fail(err)
	}

	rawCredential, err := json.Marshal(form.Credential)
	if err != nil {
		return web.JSON(map[string]any{
			"message": "Invalid passkey assertion payload.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	parsed, err := protocol.ParseCredentialRequestResponseBytes(rawCredential)
	if err != nil {
		return web.JSON(map[string]any{
			"message": "Invalid passkey assertion payload.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	var matchedPasskey models.Passkey
	var matchedUser models.User
	waUser, cred, err := wa.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		encodedID := base64.RawURLEncoding.EncodeToString(rawID)
		pk, findErr := model.Query[models.Passkey]().
			WhereEq("credential_id", encodedID).
			First(r)
		if findErr != nil {
			return nil, findErr
		}

		user, findErr := model.Find[models.User](r, pk.UserID)
		if findErr != nil {
			return nil, findErr
		}

		expectedHandle := deriveUserHandle(r, user.ID)
		if len(userHandle) > 0 && !hmac.Equal(expectedHandle, userHandle) {
			return nil, web.Errorf(http.StatusUnauthorized, "Invalid passkey user handle.")
		}

		matchedPasskey = pk
		matchedUser = user
		return loadWebAuthnUser(r, &user)
	}, sessionData, parsed)
	if err != nil || waUser == nil {
		return web.JSON(map[string]any{
			"message": "Invalid passkey credentials.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	credBytes, err := json.Marshal(cred)
	if err == nil {
		var credMap map[string]any
		if json.Unmarshal(credBytes, &credMap) == nil {
			_ = model.Update(r, &matchedPasskey, db.Values{
				"credential":   db.NewJSON(credMap),
				"last_used_at": date.Now(r),
			})
		}
	}

	if err := auth.Login(r, &matchedUser, false); err != nil {
		return web.Fail(err)
	}

	target, err := resolveRedirectTarget(r, &matchedUser, "/dashboard")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"redirect": target,
	})
}
