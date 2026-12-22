package services

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const (
	KudiSMSLifetimeMinutes = 10
	defaultKudiSMSBaseURL  = "https://my.kudisms.net/api"
)

type KudiSMSConfig struct {
	Key             string
	Sender          string
	ApplicationCode string
	TemplateCode    string
	BaseURL         string
}

type KudiSMSClient struct {
	config KudiSMSConfig
}

func NewKudiSMSClient(cfg KudiSMSConfig) *KudiSMSClient {
	return &KudiSMSClient{config: cfg}
}

// Send initiates an SMS OTP via KudiSMS and returns the verification ID.
func (c *KudiSMSClient) Send(ctx context.Context, phone string) (string, error) {
	if c.config.Sender == "" || c.config.ApplicationCode == "" || c.config.TemplateCode == "" {
		return "", ErrPhoneVerificationUnavailable
	}

	recipient := strings.TrimPrefix(phone, "+")
	if recipient == "" {
		return "", ErrPhoneVerificationUnavailable
	}

	result, err := c.post(ctx, "sendotp", [][2]string{
		{"senderID", c.config.Sender},
		{"recipients", recipient},
		{"appnamecode", c.config.ApplicationCode},
		{"templatecode", c.config.TemplateCode},
		{"otp_type", "NUMERIC"},
		{"otp_length", "6"},
		{"otp_duration", strconv.Itoa(KudiSMSLifetimeMinutes)},
		{"otp_attempts", "2"},
		{"channel", "sms"},
	})
	if err != nil {
		return "", err
	}

	id, _ := result["verification_id"].(string)
	if !kudiSucceeded(result) || id == "" {
		return "", ErrPhoneVerificationUnavailable
	}

	return id, nil
}

// Verify confirms a submitted OTP code with KudiSMS.
func (c *KudiSMSClient) Verify(ctx context.Context, id, code string) (bool, error) {
	result, err := c.post(ctx, "verifyotp", [][2]string{
		{"verification_id", id},
		{"otp", code},
	})
	if err != nil {
		return false, err
	}

	gotID, _ := result["verification_id"].(string)
	return kudiSucceeded(result) && gotID == id, nil
}

func kudiSucceeded(result map[string]any) bool {
	status, _ := result["status"].(string)
	errCode, _ := result["error_code"].(string)
	return status == "success" && errCode == "000"
}

func (c *KudiSMSClient) post(ctx context.Context, path string, fields [][2]string) (map[string]any, error) {
	if c.config.Key == "" {
		return nil, ErrPhoneVerificationUnavailable
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("token", c.config.Key); err != nil {
		return nil, ErrPhoneVerificationUnavailable
	}
	for _, field := range fields {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			return nil, ErrPhoneVerificationUnavailable
		}
	}
	if err := writer.Close(); err != nil {
		return nil, ErrPhoneVerificationUnavailable
	}

	base := strings.TrimRight(cmp.Or(c.config.BaseURL, defaultKudiSMSBaseURL), "/")
	res, err := httpclient.AcceptJSON().
		CheckRedirect(func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}).
		ConnectTimeout(3*time.Second).
		Timeout(8*time.Second).
		Body(buf.Bytes(), writer.FormDataContentType()).
		Post(ctx, base+"/"+path)
	if err != nil || !res.Successful() {
		return nil, ErrPhoneVerificationUnavailable
	}

	var decoded map[string]any
	if err := json.Unmarshal(res.Body, &decoded); err != nil || decoded == nil {
		return map[string]any{}, nil
	}

	return decoded, nil
}
