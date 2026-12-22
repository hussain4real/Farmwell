package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

const (
	phoneChallengeSessionKey       = "phone_challenge"
	defaultPhoneCodeLifetimeMinute = 5
	phoneCountryCookieName         = "phone_country"
)

var otpSixDigitsRegex = regexp.MustCompile(`^[0-9]{6}$`)

type phoneChallenge struct {
	Phone    string  `json:"phone"`
	Pin      string  `json:"pin"`
	UserID   *int64  `json:"user"`
	Invite   *string `json:"invite"`
	Pilot    bool    `json:"pilot"`
	Provider string  `json:"provider"`
	Expires  int64   `json:"expires"`
}

type SendPhoneCodeForm struct {
	Phone  string  `json:"phone"`
	Invite *string `json:"invite"`
}

func (f *SendPhoneCodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required),
	)
}

type VerifyPhoneCodeForm struct {
	OTP  string  `json:"otp"`
	Name *string `json:"name"`
}

func (f *VerifyPhoneCodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.OTP, rule.Required),
	)
}

func ShowPhoneLogin(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc == nil || svc.Infobip == nil || !svc.Infobip.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	rawInvite := r.URL.Query().Get("invite")
	var invitePtr *string
	if rawInvite != "" {
		invitePtr = &rawInvite
	}
	invite, resErr := loadPendingPhoneInvitation(r, invitePtr)
	if resErr != nil {
		return resErr
	}

	pilot := support.IsPilotHost(r.Hostname(), svc.PhoneLogin.PilotHost)
	cookieCountry := r.CookieValue(phoneCountryCookieName)
	cfCountry := r.Header.Get("CF-IPCountry")
	queryCountry := r.URL.Query().Get("country")

	callingCode := support.PilotCallingCode(queryCountry, cookieCountry, cfCountry)
	if !pilot {
		if explicit, ok := support.PilotPhoneCountries()[queryCountry]; ok {
			callingCode = explicit
		} else {
			callingCode = support.PilotCallingCodeNG
		}
	}

	var inviteCode *string
	var teamName *string
	if invite != nil {
		code := invite.Code
		inviteCode = &code
		if invite.Team != nil {
			name := invite.Team.Name
			teamName = &name
		}
	}

	challenge, hasChallenge := r.Session().Value[phoneChallenge](phoneChallengeSessionKey)
	awaitingCode := hasChallenge && ptrEqual(challenge.Invite, inviteCode)

	var recipient string
	if invite != nil && invite.Phone != nil {
		recipient = *invite.Phone
	} else if awaitingCode {
		recipient = challenge.Phone
	}
	if recipient != "" {
		if code, ok := support.PhoneCallingCodeForRecipient(recipient); ok {
			callingCode = code
		}
	}

	codeLifetime := defaultPhoneCodeLifetimeMinute
	if hasChallenge && challenge.Provider == "kudisms" {
		codeLifetime = services.KudiSMSLifetimeMinutes
	}

	return inertia.Render("auth/PhoneLogin", inertia.Props{
		"invite":              inviteCode,
		"callingCode":         callingCode,
		"pilot":               pilot,
		"emailSignInAllowed":  !pilot || svc.PhoneLogin.FullWorkspace,
		"countries":           support.PilotPhoneCountries(),
		"teamName":            teamName,
		"awaitingCode":        awaitingCode,
		"codeLifetimeMinutes": codeLifetime,
	})
}

func SendPhoneCode(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc == nil || svc.Infobip == nil || !svc.Infobip.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[SendPhoneCodeForm]()
	if err != nil {
		return web.Fail(err)
	}

	pilot := support.IsPilotHost(r.Hostname(), svc.PhoneLogin.PilotHost)
	phone := strings.TrimSpace(form.Phone)
	if (pilot && !support.IsValidPilotPhone(phone)) || (!pilot && !support.IsValidE164Phone(phone)) {
		return web.Invalid("phone", "Enter a valid phone number.")
	}

	if form.Invite != nil && len(*form.Invite) != 64 {
		return web.Invalid("invite", "The invitation code is invalid.")
	}

	invite, resErr := loadPendingPhoneInvitation(r, form.Invite)
	if resErr != nil {
		return resErr
	}

	phoneHash := hashSHA256Hex(phone)
	added, err := cache.Add(r, "phone-otp:"+phoneHash, true, time.Minute)
	if err != nil {
		return web.Fail(err)
	}
	if !added {
		return web.Invalid("phone", "Wait a minute before requesting another code.")
	}

	r.Session().Forget(phoneChallengeSessionKey)

	user, err := findVerifiedPhoneUser(r, phone)
	if err != nil {
		return web.Fail(err)
	}

	eligible := false
	if invite != nil {
		eligible = invite.Phone != nil && *invite.Phone == phone
	} else if user != nil {
		if pilot {
			teams, tErr := policies.PhoneInvitedTeams(r, user)
			if tErr != nil {
				return web.Fail(tErr)
			}
			eligible = len(teams) > 0
		} else {
			hasTeam, tErr := model.Query[models.Membership]().WhereEq("user_id", user.ID).Exists(r)
			if tErr != nil {
				return web.Fail(tErr)
			}
			eligible = hasTeam
		}
	}

	allowed := pilot || phone == svc.PhoneLogin.AllowedNumber
	usesKudiSMS := pilot && strings.HasPrefix(phone, support.PilotCallingCodeNG) && svc.PhoneLogin.NigerianPilotProvider == "kudisms"
	providerName := "infobip"
	if usesKudiSMS {
		providerName = "kudisms"
	}

	pinID := ""
	if eligible && allowed {
		sendFn := func() (string, error) {
			if usesKudiSMS {
				return svc.KudiSMS.Send(r, phone)
			}
			return svc.Infobip.Send(r, phone)
		}

		if pilot {
			dailyLimit := svc.PhoneLogin.PilotSMSDailyLimit
			if dailyLimit <= 0 {
				dailyLimit = 5
			}
			if _, limitErr := rate.Attempt(r, "pilot-sms:"+phoneHash, rate.PerDay(dailyLimit)); limitErr == nil {
				pinID, err = sendFn()
			}
		} else {
			pinID, err = sendFn()
		}
		if err != nil {
			return web.Invalid("phone", err.Error())
		}
	}

	lifetime := defaultPhoneCodeLifetimeMinute
	if usesKudiSMS {
		lifetime = services.KudiSMSLifetimeMinutes
	}

	var userID *int64
	if user != nil {
		id := user.ID
		userID = &id
	}
	var inviteCode *string
	if invite != nil {
		code := invite.Code
		inviteCode = &code
	}

	r.Session().Put(phoneChallengeSessionKey, phoneChallenge{
		Phone:    phone,
		Pin:      pinID,
		UserID:   userID,
		Invite:   inviteCode,
		Pilot:    pilot,
		Provider: providerName,
		Expires:  date.Now(r).Add(time.Duration(lifetime) * time.Minute).Unix(),
	})

	redirectURL := "/login/phone"
	if inviteCode != nil {
		redirectURL += "?invite=" + url.QueryEscape(*inviteCode)
	}

	return web.Redirect(redirectURL)
}

func VerifyPhoneCode(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc == nil || svc.Infobip == nil || !svc.Infobip.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	challenge, hasChallenge := r.Session().Value[phoneChallenge](phoneChallengeSessionKey)

	form, err := r.Validate[VerifyPhoneCodeForm]()
	if err != nil {
		return web.Fail(err)
	}

	if !otpSixDigitsRegex.MatchString(strings.TrimSpace(form.OTP)) {
		return web.Invalid("otp", "The code must be 6 digits.")
	}
	if hasChallenge && challenge.Invite != nil && (form.Name == nil || strings.TrimSpace(*form.Name) == "") {
		return web.Invalid("name", "The name field is required.")
	}

	pilot := support.IsPilotHost(r.Hostname(), svc.PhoneLogin.PilotHost)
	now := date.Now(r)
	if !hasChallenge || challenge.Pin == "" || challenge.Expires <= now.Unix() || challenge.Pilot != pilot || (!pilot && challenge.Phone != svc.PhoneLogin.AllowedNumber) {
		return web.Invalid("otp", "The code is incorrect or expired. You can request a new one.")
	}

	var verified bool
	if challenge.Provider == "kudisms" {
		verified, err = svc.KudiSMS.Verify(r, challenge.Pin, strings.TrimSpace(form.OTP))
	} else {
		verified, err = svc.Infobip.Verify(r, challenge.Pin, strings.TrimSpace(form.OTP))
	}
	if err != nil || !verified {
		return web.Invalid("otp", "The code is incorrect or expired. You can request a new one.")
	}

	r.Session().Forget(phoneChallengeSessionKey)

	var user *models.User
	var statusErr error
	txErr := db.Transaction(r, func(tx context.Context) error {
		var invite *models.TeamInvitation
		if challenge.Invite != nil {
			inv, iErr := model.Query[models.TeamInvitation]().
				WhereEq("code", *challenge.Invite).
				WhereNotNull("phone").
				First(tx)
			if iErr != nil {
				statusErr = web.Errorf(http.StatusNotFound, "Invitation not found.")
				return statusErr
			}
			if !inv.IsPending(date.Now(tx)) {
				statusErr = web.Errorf(http.StatusGone, "This invitation is no longer valid.")
				return statusErr
			}
			team, tErr := findTeamByID(tx, inv.TeamID)
			if tErr != nil || team == nil {
				statusErr = web.Errorf(http.StatusNotFound, "Invitation not found.")
				return statusErr
			}
			inv.Team = team
			invite = &inv
		}

		existing, uErr := findVerifiedPhoneUser(tx, challenge.Phone)
		if uErr != nil {
			return uErr
		}

		if (existing == nil) != (challenge.UserID == nil) || (existing != nil && challenge.UserID != nil && existing.ID != *challenge.UserID) {
			statusErr = web.Errorf(http.StatusForbidden, "Forbidden.")
			return statusErr
		}

		user = existing
		if invite != nil {
			if invite.Phone == nil || *invite.Phone != challenge.Phone {
				statusErr = web.Errorf(http.StatusForbidden, "Forbidden.")
				return statusErr
			}
			if user == nil {
				randomPassword, pErr := randomAlphanumeric(64)
				if pErr != nil {
					return pErr
				}
				hashed, hErr := hash.Make(tx, randomPassword)
				if hErr != nil {
					return hErr
				}
				phone := challenge.Phone
				verifiedAt := date.Now(tx)
				name := ""
				if form.Name != nil {
					name = strings.TrimSpace(*form.Name)
				}
				created := models.User{
					Name:            name,
					Phone:           &phone,
					PhoneVerifiedAt: &verifiedAt,
					Password:        hashed,
				}
				if err := model.Create(tx, &created); err != nil {
					return err
				}
				user = &created
			}

			if user.TwoFactorConfirmedAt != nil && user.TwoFactorSecret != nil && *user.TwoFactorSecret != "" {
				r.Session().Put(phoneInviteAfter2FASessionKey, pendingPhoneInvite{
					Code:   invite.Code,
					UserID: user.ID,
				})
			} else if err := acceptPhoneInvitation(tx, invite, user); err != nil {
				return err
			}
		}

		if user == nil {
			statusErr = web.Errorf(http.StatusForbidden, "Forbidden.")
			return statusErr
		}

		hasTeam, tErr := model.Query[models.Membership]().WhereEq("user_id", user.ID).Exists(tx)
		if tErr != nil {
			return tErr
		}
		if !hasTeam {
			statusErr = web.Errorf(http.StatusForbidden, "Forbidden.")
			return statusErr
		}

		if challenge.Pilot && invite == nil {
			teams, tErr := policies.PhoneInvitedTeams(tx, user)
			if tErr != nil {
				return tErr
			}
			if len(teams) == 0 {
				statusErr = web.Errorf(http.StatusForbidden, "Forbidden.")
				return statusErr
			}
			selected := teams[0]
			for _, t := range teams {
				if user.CurrentTeamID != nil && t.ID == *user.CurrentTeamID {
					selected = t
					break
				}
				if t.ID < selected.ID {
					selected = t
				}
			}
			if _, err := policies.SwitchTeam(tx, user, &selected); err != nil {
				return err
			}
		}

		return nil
	})
	if statusErr != nil {
		return web.Fail(statusErr)
	}
	if txErr != nil {
		return web.Fail(txErr)
	}

	var countryCookie *http.Cookie
	if challenge.Pilot {
		r.Session().Put(middleware.PilotPhoneUserSessionKey, user.ID)
		if country, ok := support.PilotCountryForPhone(challenge.Phone); ok {
			countryCookie = &http.Cookie{
				Name:     phoneCountryCookieName,
				Value:    country,
				Path:     "/",
				MaxAge:   60 * 60 * 24 * 90,
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
			}
		}
	}

	if user.TwoFactorConfirmedAt != nil && user.TwoFactorSecret != nil && *user.TwoFactorSecret != "" {
		r.Session().Put(middleware.TwoFactorLoginIDSessionKey, user.ID)
		r.Session().Put(twoFactorRememberSessionKey, false)
		res := web.RedirectRoute("two-factor.login")
		if countryCookie != nil {
			res.WithCookie(countryCookie)
		}
		return res
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	res := redirectAfterAuth(r, user, "/dashboard", http.StatusOK)
	if countryCookie != nil {
		res.WithCookie(countryCookie)
	}
	return res
}

func loadPendingPhoneInvitation(ctx context.Context, code *string) (*models.TeamInvitation, *web.Response) {
	if code == nil || *code == "" {
		return nil, nil
	}

	invite, err := model.Query[models.TeamInvitation]().
		WhereEq("code", *code).
		WhereNotNull("phone").
		First(ctx)
	if err != nil {
		return nil, web.Abort(http.StatusNotFound)
	}

	team, err := findTeamByID(ctx, invite.TeamID)
	if err != nil || team == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	if !invite.IsPending(date.Now(ctx)) {
		return nil, web.Abort(http.StatusGone)
	}

	invite.Team = team
	return &invite, nil
}

func findVerifiedPhoneUser(ctx context.Context, phone string) (*models.User, error) {
	user, err := model.Query[models.User]().
		WhereEq("phone", phone).
		WhereNotNull("phone_verified_at").
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func hashSHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func ptrEqual(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
