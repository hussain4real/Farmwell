package settings

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	billingactions "app/actions/billing"
	teamactions "app/actions/teams"
	"app/models"
	"app/services"
	"app/support"
)

var nonDigitPattern = regexp.MustCompile(`\D+`)

// UpdateProfileForm validates profile edits.
type UpdateProfileForm struct {
	Name  string  `json:"name"`
	Email *string `json:"email" transform:"lowercase"`
}

// DeleteProfileForm validates account deletion confirmation.
type DeleteProfileForm struct {
	Password string `json:"password"`
}

func (f *DeleteProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, auth.CurrentPassword),
	)
}

type whatsappAssistantProp struct {
	Enabled              bool    `json:"enabled"`
	Linked               bool    `json:"linked"`
	MaskedPhone          *string `json:"maskedPhone"`
	DisplayPhone         *string `json:"displayPhone"`
	PendingLinkCode      any     `json:"pendingLinkCode"`
	PendingLinkExpiresAt any     `json:"pendingLinkExpiresAt"`
	VoiceReplyMode       string  `json:"voiceReplyMode"`
	VoicePreference      string  `json:"voicePreference"`
}

// EditProfile renders the authenticated user's profile settings page.
func EditProfile(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	var session *models.WhatsappAssistantSession
	found, err := model.Query[models.WhatsappAssistantSession]().
		WhereEq("user_id", user.ID).
		OrderByDesc("id").
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
			return web.Fail(err)
		}
	} else {
		session = &found
	}

	hasVerifiedPhone := user.Phone != nil && *user.Phone != "" && user.PhoneVerifiedAt != nil
	linked := hasVerifiedPhone
	rawDigits := ""
	if session != nil {
		linked = session.IsActive != nil && *session.IsActive
		rawDigits = session.WaID
	} else if hasVerifiedPhone {
		rawDigits = strings.TrimPrefix(*user.Phone, "+")
	}

	var maskedPhone *string
	if linked && len(rawDigits) >= 4 {
		m := "+••• ••• " + rawDigits[len(rawDigits)-4:]
		maskedPhone = &m
	}

	waCfg := services.From(r).WhatsAppConfig
	cleanedDisplay := nonDigitPattern.ReplaceAllString(waCfg.DisplayPhone, "")
	var displayPhone *string
	if cleanedDisplay != "" {
		displayPhone = &cleanedDisplay
	}

	var status, pendingCode, pendingExpiresAt any
	if r.HasSession() {
		status = r.Session().Get("status")
		pendingCode = r.Session().Get("whatsapp_link_code")
		pendingExpiresAt = r.Session().Get("whatsapp_link_expires_at")
	}

	voiceReplyMode := services.WhatsAppVoiceModeAuto
	var sessionVoicePref *string
	if session != nil {
		voiceReplyMode = session.EffectiveVoiceReplyMode()
		sessionVoicePref = session.VoicePreference
	}
	voicePreference := services.ResolveWhatsAppVoicePref(r, sessionVoicePref)

	return inertia.Render("settings/Profile", inertia.Props{
		"mustVerifyEmail": true,
		"status":          status,
		"whatsappAssistant": whatsappAssistantProp{
			Enabled:              waCfg.Enabled,
			Linked:               linked,
			MaskedPhone:          maskedPhone,
			DisplayPhone:         displayPhone,
			PendingLinkCode:      pendingCode,
			PendingLinkExpiresAt: pendingExpiresAt,
			VoiceReplyMode:       voiceReplyMode,
			VoicePreference:      voicePreference,
		},
	})
}

// UpdateProfile updates the user's name and email, resetting email verification when email changes.
// Phone-only verified users are prohibited from setting an email address here.
func UpdateProfile(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	var form UpdateProfileForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}

	isPhoneOnly := user.Email == nil && user.PhoneVerifiedAt != nil
	var emailRules []validation.Rule
	if isPhoneOnly {
		emailRules = []validation.Rule{rule.Prohibited}
	} else {
		emailRules = []validation.Rule{
			rule.Required,
			rule.Email,
			rule.Max(255),
			rule.Unique("users", "email").Ignore(user.ID),
		}
	}

	if err := r.ValidateInto(
		&form,
		rule.Field(&form.Name, rule.Required, rule.Max(255)),
		rule.Field(&form.Email, emailRules...),
	); err != nil {
		return web.Fail(err)
	}

	updates := db.Values{
		"name": form.Name,
	}
	if !isPhoneOnly && form.Email != nil {
		newEmail := strings.ToLower(strings.TrimSpace(*form.Email))
		updates["email"] = newEmail
		if user.Email == nil || !strings.EqualFold(*user.Email, newEmail) {
			updates["email_verified_at"] = nil
		}
	}

	if err := model.Update(r, user, updates); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Profile updated.").Flash(r)
	return web.RedirectRoute("profile.edit")
}

// DestroyProfile deletes the authenticated user account after confirming their current password.
func DestroyProfile(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if _, err := r.Validate[DeleteProfileForm](); err != nil {
		return web.Fail(err)
	}

	candidateTeamIDs, err := teamactions.CandidateTeamIDsWithoutOtherBillingAdmins(r, user)
	if err != nil {
		slog.WarnContext(r, "Failed to list candidate workspaces before account deletion billing sync.",
			"user_id", user.ID,
			"error", err,
		)
	} else {
		for _, teamID := range candidateTeamIDs {
			if _, recErr := billingactions.ReconcilePendingSubscriptionCreateForTeam(r, teamID); recErr != nil {
				slog.WarnContext(r, "Failed to correlate pending Paystack subscription.create event before account deletion.",
					"user_id", user.ID,
					"team_id", teamID,
					"error", recErr,
				)
			}
		}
	}

	queuedTeamIDs, err := teamactions.DeleteUserAccount(r, user)
	if err != nil {
		if errors.Is(err, teamactions.ErrTeamHasPendingBillingSync) {
			return web.Invalid("password", "Cannot delete your account while a workspace's recurring Paystack subscription is still syncing. Please try again shortly or cancel recurring billing first.")
		}
		return web.Fail(err)
	}

	for _, teamID := range queuedTeamIDs {
		if _, cleanupErr := billingactions.RetryPendingSubscriptionCleanupsForTeam(r, teamID); cleanupErr != nil {
			slog.WarnContext(r, "Failed to disable recurring Paystack subscription immediately after account deletion; will retry.",
				"team_id", teamID,
				"error", cleanupErr,
			)
		}
	}

	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}

	if r.HasSession() {
		r.Session().Invalidate()
		r.Session().RegenerateToken()
	}

	return web.Redirect("/")
}
