package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"github.com/pquerna/otp/totp"
	qrcode "github.com/skip2/go-qrcode"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/middleware"
	"app/models"
)

const (
	twoFactorRememberSessionKey = "login.remember"
	recoveryCodeAlphabet        = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	recoveryCodeCount           = 8
)

type ConfirmTwoFactorForm struct {
	Code string `json:"code"`
}

func (f *ConfirmTwoFactorForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required),
	)
}

type TwoFactorChallengeForm struct {
	Code         *string `json:"code"`
	RecoveryCode *string `json:"recovery_code"`
}

func (f *TwoFactorChallengeForm) Rules() validation.Rules {
	return validation.For(f)
}

func EnableTwoFactor(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	accountName := user.EmailForVerification()
	if accountName == "" && user.Phone != nil {
		accountName = *user.Phone
	}
	if accountName == "" {
		accountName = user.Name
	}

	issuer := config.From(r).App.Name
	if issuer == "" {
		issuer = "Farmwell"
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: accountName,
	})
	if err != nil {
		return web.Fail(err)
	}

	encSecret, err := crypt.EncryptString(r, key.Secret())
	if err != nil {
		return web.Fail(err)
	}

	codes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		return web.Fail(err)
	}
	encCodes, err := encryptRecoveryCodes(r, codes)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, user, db.Values{
		"two_factor_secret":         encSecret,
		"two_factor_recovery_codes": encCodes,
		"two_factor_confirmed_at":   nil,
	}); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	inertia.Flash(r, "status", "two-factor-authentication-enabled")
	return web.Back()
}

func ConfirmTwoFactor(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	form, err := r.Validate[ConfirmTwoFactorForm]()
	if err != nil {
		return web.Fail(err)
	}

	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return web.Invalid("code", "Two-factor authentication has not been enabled.")
	}

	secret, err := crypt.DecryptString(r, *user.TwoFactorSecret)
	if err != nil {
		return web.Fail(err)
	}

	if !totp.Validate(strings.TrimSpace(form.Code), secret) {
		return web.Invalid("code", "The provided two-factor authentication code was invalid.")
	}

	now := date.Now(r)
	if err := model.Update(r, user, db.Values{
		"two_factor_confirmed_at": now,
	}); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	inertia.Flash(r, "status", "two-factor-authentication-confirmed")
	return web.Back()
}

func DisableTwoFactor(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if err := model.Update(r, user, db.Values{
		"two_factor_secret":         nil,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
	}); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	inertia.Flash(r, "status", "two-factor-authentication-disabled")
	return web.Back()
}

func TwoFactorQRCode(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return web.JSON([]any{})
	}

	secret, err := crypt.DecryptString(r, *user.TwoFactorSecret)
	if err != nil {
		return web.Fail(err)
	}

	otpURL := buildOTPAuthURL(r, user, secret)
	svg, err := renderQRCodeSVG(otpURL)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"svg": svg,
		"url": otpURL,
	})
}

func TwoFactorSecretKey(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return web.JSON([]any{})
	}

	secret, err := crypt.DecryptString(r, *user.TwoFactorSecret)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"secretKey": secret,
	})
}

func TwoFactorRecoveryCodes(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	if user.TwoFactorRecoveryCodes == nil || *user.TwoFactorRecoveryCodes == "" {
		return web.JSON([]string{})
	}

	codes, err := decryptRecoveryCodes(r, *user.TwoFactorRecoveryCodes)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(codes)
}

func RegenerateTwoFactorRecoveryCodes(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	codes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		return web.Fail(err)
	}
	encCodes, err := encryptRecoveryCodes(r, codes)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, user, db.Values{
		"two_factor_recovery_codes": encCodes,
	}); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.JSON(codes)
	}

	inertia.Flash(r, "status", "recovery-codes-generated")
	return web.Back()
}

func ShowTwoFactorChallenge(r *web.Request) *web.Response {
	if !r.HasSession() || !r.Session().Has(middleware.TwoFactorLoginIDSessionKey) {
		return web.RedirectRoute("login")
	}

	return inertia.Render("auth/TwoFactorChallenge")
}

func TwoFactorChallenge(r *web.Request) *web.Response {
	if !r.HasSession() || !r.Session().Has(middleware.TwoFactorLoginIDSessionKey) {
		return web.RedirectRoute("login")
	}

	userID, ok := r.Session().Value[int64](middleware.TwoFactorLoginIDSessionKey)
	if !ok || userID <= 0 {
		return web.RedirectRoute("login")
	}

	if _, err := rate.Attempt(r, "two-factor:"+strconv.FormatInt(userID, 10), rate.PerMinute(5)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[TwoFactorChallengeForm]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Find[models.User](r, userID)
	if err != nil || user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return web.RedirectRoute("login")
	}

	validCode := false
	if form.RecoveryCode != nil && strings.TrimSpace(*form.RecoveryCode) != "" {
		submitted := strings.TrimSpace(*form.RecoveryCode)
		if user.TwoFactorRecoveryCodes != nil && *user.TwoFactorRecoveryCodes != "" {
			codes, decErr := decryptRecoveryCodes(r, *user.TwoFactorRecoveryCodes)
			if decErr != nil {
				return web.Fail(decErr)
			}

			matchIdx := -1
			for i, candidate := range codes {
				if subtle.ConstantTimeCompare([]byte(candidate), []byte(submitted)) == 1 {
					matchIdx = i
					break
				}
			}
			if matchIdx >= 0 {
				validCode = true
				remaining := append(append([]string{}, codes[:matchIdx]...), codes[matchIdx+1:]...)
				encRemaining, encErr := encryptRecoveryCodes(r, remaining)
				if encErr != nil {
					return web.Fail(encErr)
				}
				if err := model.Update(r, &user, db.Values{
					"two_factor_recovery_codes": encRemaining,
				}); err != nil {
					return web.Fail(err)
				}
			}
		}
		if !validCode {
			return web.Invalid("recovery_code", "The provided two-factor recovery code was invalid.")
		}
	} else if form.Code != nil && strings.TrimSpace(*form.Code) != "" {
		secret, decErr := crypt.DecryptString(r, *user.TwoFactorSecret)
		if decErr != nil {
			return web.Fail(decErr)
		}
		if !totp.Validate(strings.TrimSpace(*form.Code), secret) {
			return web.Invalid("code", "The provided two-factor authentication code was invalid.")
		}
		validCode = true
	} else {
		return web.Invalid("code", "Please enter a two-factor authentication code or recovery code.")
	}

	if pending, ok := r.Session().Pull[pendingPhoneInvite](phoneInviteAfter2FASessionKey); ok && pending.UserID == user.ID {
		err := db.Transaction(r, func(tx context.Context) error {
			phone := ""
			if user.Phone != nil {
				phone = *user.Phone
			}
			invite, err := model.Query[models.TeamInvitation]().
				WhereEq("code", pending.Code).
				WhereEq("phone", phone).
				WhereNotNull("phone").
				First(tx)
			if err != nil {
				return web.Errorf(http.StatusNotFound, "Invitation not found.")
			}
			if !invite.IsPending(date.Now(tx)) {
				return web.Errorf(http.StatusGone, "This invitation is no longer valid.")
			}
			return acceptPhoneInvitation(tx, &invite, &user)
		})
		if err != nil {
			return web.Fail(err)
		}
	}

	remember := r.Session().ValueOr(twoFactorRememberSessionKey, false)
	r.Session().Forget(middleware.TwoFactorLoginIDSessionKey)
	r.Session().Forget(twoFactorRememberSessionKey)

	if err := auth.Login(r, &user, remember); err != nil {
		return web.Fail(err)
	}

	return redirectAfterAuth(r, &user, "/dashboard", http.StatusOK)
}

func buildOTPAuthURL(ctx context.Context, user *models.User, secret string) string {
	issuer := config.From(ctx).App.Name
	if issuer == "" {
		issuer = "Farmwell"
	}
	account := user.EmailForVerification()
	if account == "" && user.Phone != nil {
		account = *user.Phone
	}
	if account == "" {
		account = user.Name
	}

	raw := fmt.Sprintf(
		"otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		urlQueryEscapePath(issuer),
		urlQueryEscapePath(account),
		secret,
		urlQueryEscapePath(issuer),
	)
	return raw
}

func urlQueryEscapePath(s string) string {
	r := strings.NewReplacer(" ", "%20", ":", "%3A", "@", "%40", "/", "%2F", "?", "%3F", "&", "%26")
	return r.Replace(s)
}

func renderQRCodeSVG(content string) (string, error) {
	qr, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return "", err
	}

	bitmap := qr.Bitmap()
	size := len(bitmap)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="192" height="192" shape-rendering="crispEdges">`, size, size)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	b.WriteString(`<path fill="#000000" d="`)
	for y, row := range bitmap {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&b, "M%d,%dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

func generateRecoveryCodes(count int) ([]string, error) {
	codes := make([]string, count)
	for i := range count {
		left, err := randomAlphanumeric(10)
		if err != nil {
			return nil, err
		}
		right, err := randomAlphanumeric(10)
		if err != nil {
			return nil, err
		}
		codes[i] = left + "-" + right
	}
	return codes, nil
}

func randomAlphanumeric(length int) (string, error) {
	out := make([]byte, length)
	max := big.NewInt(int64(len(recoveryCodeAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = recoveryCodeAlphabet[n.Int64()]
	}
	return string(out), nil
}

func encryptRecoveryCodes(ctx context.Context, codes []string) (string, error) {
	encoded, err := json.Marshal(codes)
	if err != nil {
		return "", err
	}
	return crypt.EncryptString(ctx, string(encoded))
}

func decryptRecoveryCodes(ctx context.Context, encrypted string) ([]string, error) {
	plain, err := crypt.DecryptString(ctx, encrypted)
	if err != nil {
		return nil, err
	}
	var codes []string
	if err := json.Unmarshal([]byte(plain), &codes); err != nil {
		return nil, err
	}
	if codes == nil {
		codes = []string{}
	}
	return codes, nil
}
