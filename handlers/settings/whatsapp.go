package settings

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support"
)

// UpdateWhatsappPreferencesForm validates WhatsApp voice preference updates.
type UpdateWhatsappPreferencesForm struct {
	VoiceReplyMode  string  `json:"voice_reply_mode"`
	VoicePreference *string `json:"voice_preference"`
}

func (f *UpdateWhatsappPreferencesForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.VoiceReplyMode, rule.Required, rule.In(
			services.WhatsAppVoiceModeAuto,
			services.WhatsAppVoiceModeAlways,
			services.WhatsAppVoiceModeOff,
		)),
		rule.Field(&f.VoicePreference, rule.In(
			services.WhatsAppVoicePrefFemale,
			services.WhatsAppVoicePrefMale,
		)),
	)
}

// StoreWhatsappLinkCode generates a hashed 6-digit link code for connecting WhatsApp Assistant.
func StoreWhatsappLinkCode(r *web.Request) *web.Response {
	if !services.From(r).WhatsAppConfig.Enabled {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if _, err := db.Table("whatsapp_assistant_link_codes").
		Where("user_id", "=", user.ID).
		WhereNull("used_at").
		Delete(r); err != nil {
		return web.Fail(err)
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return web.Fail(err)
	}
	code := fmt.Sprintf("%06d", n.Int64())

	sum := sha256.Sum256([]byte(code))
	expiresAt := date.Now(r).UTC().Add(10 * time.Minute)

	linkCode := models.WhatsappAssistantLinkCode{
		UserID:    user.ID,
		TeamID:    user.CurrentTeamID,
		CodeHash:  hex.EncodeToString(sum[:]),
		ExpiresAt: expiresAt,
	}
	if err := model.Create(r, &linkCode); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("profile.edit").
		With("whatsapp_link_code", code).
		With("whatsapp_link_expires_at", expiresAt.Format(time.RFC3339))
}

// UpdateWhatsappPreferences updates voice reply preferences on the user's active WhatsApp sessions.
func UpdateWhatsappPreferences(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	form, err := r.Validate[UpdateWhatsappPreferencesForm]()
	if err != nil {
		return web.Fail(err)
	}

	updates := db.Values{
		"voice_reply_mode": form.VoiceReplyMode,
	}
	if form.VoicePreference != nil && strings.TrimSpace(*form.VoicePreference) != "" {
		updates["voice_preference"] = strings.TrimSpace(*form.VoicePreference)
	}

	affected, err := db.Table("whatsapp_assistant_sessions").
		Where("user_id", "=", user.ID).
		Where("is_active", "=", true).
		Update(r, updates)
	if err != nil {
		return web.Fail(err)
	}

	if affected == 0 && user.Phone != nil && *user.Phone != "" && user.PhoneVerifiedAt != nil {
		hasSession, err := db.Table("whatsapp_assistant_sessions").
			Where("user_id", "=", user.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !hasSession {
			active := true
			var prefPtr *string
			if form.VoicePreference != nil && strings.TrimSpace(*form.VoicePreference) != "" {
				pref := strings.TrimSpace(*form.VoicePreference)
				prefPtr = &pref
			}
			session := models.WhatsappAssistantSession{
				WaID:            strings.TrimLeft(*user.Phone, "+"),
				UserID:          user.ID,
				TeamID:          user.CurrentTeamID,
				IsActive:        &active,
				VoiceReplyMode:  form.VoiceReplyMode,
				VoicePreference: prefPtr,
			}
			if err := model.Create(r, &session); err != nil {
				return web.Fail(err)
			}
		}
	}

	support.SuccessToast("WhatsApp voice preferences updated.").Flash(r)
	return web.RedirectRoute("profile.edit")
}

// DestroyWhatsappLink deactivates all active WhatsApp Assistant sessions for the user.
func DestroyWhatsappLink(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if _, err := db.Table("whatsapp_assistant_sessions").
		Where("user_id", "=", user.ID).
		Update(r, db.Values{"is_active": false}); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("WhatsApp Assistant disconnected.").Flash(r)
	return web.RedirectRoute("profile.edit")
}
