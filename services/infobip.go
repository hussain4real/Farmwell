package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// ErrPhoneVerificationUnavailable mirrors Laravel's validation error message for OTP transport failures.
var ErrPhoneVerificationUnavailable = errors.New("Phone verification is unavailable. Please try again shortly.")

var (
	infobipBaseURLPattern = regexp.MustCompile(`(?i)^https://[a-z0-9-]+\.api\.infobip\.com$`)
	e164PhonePattern      = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	e164CallingCodeRegexp = regexp.MustCompile(`^\+(?:[17]|2[07]|3[0-469]|4[013-9]|5[1-8]|6[0-6]|8[1246]|9[0-58]|[0-9]{3})`)
)

type InfobipConfig struct {
	BaseURL       string
	Key           string
	ApplicationID string
	MessageID     string
}

type InfobipClient struct {
	config     InfobipConfig
	phoneLogin PhoneLoginConfig
}

func NewInfobipClient(cfg InfobipConfig, phoneLogin PhoneLoginConfig) *InfobipClient {
	return &InfobipClient{
		config:     cfg,
		phoneLogin: phoneLogin,
	}
}

// Enabled reports whether Infobip phone verification is configured for use.
func (c *InfobipClient) Enabled() bool {
	if !c.phoneLogin.Enabled || c.phoneLogin.Provider != "infobip" {
		return false
	}
	return c.phoneLogin.PilotHost != "" || phoneCallingCode(c.phoneLogin.AllowedNumber) != ""
}

// Send initiates an SMS OTP pin via Infobip 2FA and returns the pin ID.
func (c *InfobipClient) Send(ctx context.Context, phone string) (string, error) {
	recipient := strings.TrimPrefix(phone, "+")
	if recipient == "" {
		return "", ErrPhoneVerificationUnavailable
	}

	result, err := c.post(ctx, "pin?ncNeeded=false", map[string]any{
		"to":            recipient,
		"applicationId": c.config.ApplicationID,
		"messageId":     c.config.MessageID,
	})
	if err != nil {
		return "", err
	}

	smsStatus, _ := result["smsStatus"].(string)
	pinID, _ := result["pinId"].(string)
	if smsStatus != "MESSAGE_SENT" || pinID == "" {
		return "", ErrPhoneVerificationUnavailable
	}

	return pinID, nil
}

// Verify checks a submitted OTP code against an Infobip pin ID.
func (c *InfobipClient) Verify(ctx context.Context, id, code string) (bool, error) {
	result, err := c.post(ctx, "pin/"+url.PathEscape(id)+"/verify", map[string]any{
		"pin": code,
	})
	if err != nil {
		return false, err
	}

	verified, _ := result["verified"].(bool)
	return verified, nil
}

func (c *InfobipClient) post(ctx context.Context, path string, payload map[string]any) (map[string]any, error) {
	base := strings.TrimRight(c.config.BaseURL, "/")
	if !infobipBaseURLPattern.MatchString(base) {
		return nil, ErrPhoneVerificationUnavailable
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, ErrPhoneVerificationUnavailable
	}

	res, err := httpclient.Header("Authorization", "App "+c.config.Key).
		AcceptJSON().
		CheckRedirect(func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}).
		ConnectTimeout(3*time.Second).
		Timeout(8*time.Second).
		Body(body, "application/json").
		Post(ctx, base+"/2fa/2/"+path)
	if err != nil || !res.Successful() {
		return nil, ErrPhoneVerificationUnavailable
	}

	var decoded map[string]any
	if err := json.Unmarshal(res.Body, &decoded); err != nil || decoded == nil {
		return map[string]any{}, nil
	}

	return decoded, nil
}

func phoneCallingCode(phone string) string {
	if !e164PhonePattern.MatchString(phone) {
		return ""
	}
	return e164CallingCodeRegexp.FindString(phone)
}
