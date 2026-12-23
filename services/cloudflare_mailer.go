package services

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
)

const defaultCloudflareAPIEndpoint = "https://api.cloudflare.com/client/v4"

// CloudflareMailer implements mail.Transport using Cloudflare's Email Sending REST API.
type CloudflareMailer struct {
	AccountID string
	Key       string
	Endpoint  string
}

var _ mail.Transport = (*CloudflareMailer)(nil)

func NewCloudflareMailer(accountID, key string) *CloudflareMailer {
	return &CloudflareMailer{
		AccountID: accountID,
		Key:       key,
	}
}

type cloudflareNamedAddress struct {
	Address string `json:"address"`
	Name    string `json:"name"`
}

type cloudflareEmailAttachment struct {
	Content     string `json:"content"`
	ContentID   string `json:"content_id,omitempty"`
	Disposition string `json:"disposition"`
	Filename    string `json:"filename"`
	Type        string `json:"type"`
}

type cloudflareEmailPayload struct {
	From        any                         `json:"from"`
	To          []any                       `json:"to,omitempty"`
	CC          []any                       `json:"cc,omitempty"`
	BCC         []any                       `json:"bcc,omitempty"`
	ReplyTo     any                         `json:"reply_to,omitempty"`
	Subject     string                      `json:"subject"`
	HTML        string                      `json:"html,omitempty"`
	Text        string                      `json:"text,omitempty"`
	Headers     map[string]string           `json:"headers,omitempty"`
	Attachments []cloudflareEmailAttachment `json:"attachments,omitempty"`
}

type cloudflareAPIResponse struct {
	Success *bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Messages []string `json:"messages"`
	Result   *struct {
		MessageID string `json:"message_id"`
	} `json:"result"`
}

func (m *CloudflareMailer) Send(ctx context.Context, email *mail.Email) error {
	if strings.TrimSpace(m.AccountID) == "" || strings.TrimSpace(m.Key) == "" {
		return errors.New("cloudflare mail: CLOUDFLARE_ACCOUNT_ID and CLOUDFLARE_KEY must be set")
	}
	if email == nil {
		return errors.New("cloudflare mail: email is required")
	}
	if len(email.To) == 0 && len(email.CC) == 0 && len(email.BCC) == 0 {
		return errors.New("cloudflare mail: at least one recipient is required")
	}
	if email.HTML == "" && email.Text == "" {
		return errors.New("cloudflare mail: at least one of HTML or Text body is required")
	}

	payload, err := buildCloudflareEmailPayload(ctx, email)
	if err != nil {
		return err
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("cloudflare mail: encode payload: %w", err)
	}

	endpoint := strings.TrimRight(cmp.Or(m.Endpoint, defaultCloudflareAPIEndpoint), "/")
	sendURL := endpoint + "/accounts/" + url.PathEscape(m.AccountID) + "/email/sending/send"

	res, err := httpclient.Token(m.Key).
		AcceptJSON().
		Timeout(30*time.Second).
		Body(data, "application/json").
		Post(ctx, sendURL)
	if err != nil {
		return fmt.Errorf("cloudflare mail: send request failed: %w", err)
	}

	var parsed cloudflareAPIResponse
	parseErr := json.Unmarshal(res.Body, &parsed)

	if !res.Successful() {
		return &mail.RejectedError{
			Provider: "Cloudflare",
			Status:   res.Status,
			Err:      fmt.Errorf("cloudflare mail: HTTP %d: %s", res.Status, cloudflareErrorMessage(parsed, parseErr, res.Body)),
		}
	}

	if parseErr == nil && parsed.Success != nil && !*parsed.Success {
		return &mail.RejectedError{
			Provider: "Cloudflare",
			Status:   res.Status,
			Err:      fmt.Errorf("cloudflare mail: rejected: %s", cloudflareErrorMessage(parsed, nil, res.Body)),
		}
	}

	return nil
}

func buildCloudflareEmailPayload(ctx context.Context, email *mail.Email) (cloudflareEmailPayload, error) {
	payload := cloudflareEmailPayload{
		From:    formatCloudflareAddress(email.From),
		To:      formatCloudflareAddresses(email.To),
		CC:      formatCloudflareAddresses(email.CC),
		BCC:     formatCloudflareAddresses(email.BCC),
		Subject: email.Subject,
		HTML:    email.HTML,
		Text:    email.Text,
	}

	if len(email.ReplyTo) > 0 {
		payload.ReplyTo = formatCloudflareAddress(email.ReplyTo[0])
	}
	if len(email.Headers) > 0 {
		payload.Headers = email.Headers
	}

	remaining := int64(mail.AttachmentLimit)
	for _, file := range email.Attachments {
		content, err := file.Read(ctx)
		if err != nil {
			return cloudflareEmailPayload{}, fmt.Errorf("cloudflare mail: read attachment %s: %w", file.Name(), err)
		}
		remaining -= int64(len(content))
		if remaining < 0 {
			return cloudflareEmailPayload{}, fmt.Errorf("cloudflare mail: attachment %s exceeds %d MiB limit", file.Name(), mail.AttachmentLimit>>20)
		}

		disposition := "attachment"
		contentID := file.ContentID()
		if contentID != "" {
			disposition = "inline"
		}

		payload.Attachments = append(payload.Attachments, cloudflareEmailAttachment{
			Content:     base64.StdEncoding.EncodeToString(content),
			ContentID:   contentID,
			Disposition: disposition,
			Filename:    file.Name(),
			Type:        cmp.Or(file.ContentType(), "application/octet-stream"),
		})
	}

	return payload, nil
}

func formatCloudflareAddress(addr mail.Address) any {
	if addr.Name == "" {
		return addr.Email
	}
	return cloudflareNamedAddress{
		Address: addr.Email,
		Name:    addr.Name,
	}
}

func formatCloudflareAddresses(list []mail.Address) []any {
	if len(list) == 0 {
		return nil
	}
	out := make([]any, len(list))
	for i, addr := range list {
		out[i] = formatCloudflareAddress(addr)
	}
	return out
}

func cloudflareErrorMessage(parsed cloudflareAPIResponse, parseErr error, raw []byte) string {
	if parseErr == nil {
		if len(parsed.Errors) > 0 {
			parts := make([]string, 0, len(parsed.Errors))
			for _, item := range parsed.Errors {
				if item.Message != "" {
					parts = append(parts, item.Message)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, "; ")
			}
		}
		if len(parsed.Messages) > 0 {
			return strings.Join(parsed.Messages, "; ")
		}
	}
	text := strings.TrimSpace(string(raw))
	if len(text) > 300 {
		return text[:300]
	}
	if text == "" {
		return "unknown error"
	}
	return text
}
