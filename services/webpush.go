package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

const DefaultPushTTLSeconds = 86400

type WebPushConfig struct {
	Subject    string
	PublicKey  string
	PrivateKey string
}

type PushSubscriptionInput struct {
	Endpoint  string
	PublicKey string
	AuthToken string
}

type PushNotificationPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Tag   string `json:"tag"`
	URL   string `json:"url"`
}

type PushOutcome string

const (
	PushOutcomeSent    PushOutcome = "sent"
	PushOutcomeSkipped PushOutcome = "skipped"
	PushOutcomeFailed  PushOutcome = "failed"
)

// WebPushError represents a temporary, retryable push delivery failure.
type WebPushError struct {
	Status int
	Err    error
}

func (e *WebPushError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("webpush: temporary push delivery failure (status %d): %v", e.Status, e.Err)
	}
	return fmt.Sprintf("webpush: temporary push delivery failure (status %d)", e.Status)
}

func (e *WebPushError) Unwrap() error {
	return e.Err
}

type WebPushClient struct {
	config     WebPushConfig
	HTTPClient webpush.HTTPClient
}

func NewWebPushClient(cfg WebPushConfig) *WebPushClient {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = dialer.DialContext

	return &WebPushClient{
		config: cfg,
		HTTPClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// NotificationTitle mirrors NotificationAccess::title() for workspace notification kinds.
func NotificationTitle(kind string) string {
	switch kind {
	case "approval.created":
		return "New request ready for review"
	case "approval.updated":
		return "Request details updated"
	case "approval.replied":
		return "Clarification reply received"
	case "approval.clarification":
		return "Clarification requested"
	case "approval.approved":
		return "Your request was approved"
	case "approval.rejected":
		return "Your request was rejected"
	case "task.assigned":
		return "New farm task assigned to you"
	case "task.reminder":
		return "Farm task reminder"
	case "operations.digest":
		return "Daily farm digest"
	case "billing.trial_reminder":
		return "Your Farmwell free trial is ending soon"
	case "billing.trial_expired":
		return "Your Farmwell free trial has ended"
	case "billing.past_due":
		return "Action needed: Farmwell subscription payment failed"
	default:
		return "Farmwell notification"
	}
}

// SendWorkspaceNotice sends a formatted workspace notification push matching SendWorkspacePush.php.
func (c *WebPushClient) SendWorkspaceNotice(
	ctx context.Context,
	sub PushSubscriptionInput,
	noticeID int64,
	kind string,
	targetURL string,
) (PushOutcome, int, error) {
	idStr := strconv.FormatInt(noticeID, 10)
	payload := PushNotificationPayload{
		Title: NotificationTitle(kind),
		Body:  "Open Farmwell to review.",
		Tag:   "farmwell-notification-" + idStr,
		URL:   targetURL,
	}
	return c.Send(ctx, sub, payload, DefaultPushTTLSeconds, "farmwell-"+idStr)
}

// Send delivers an encrypted Web Push notification using VAPID credentials.
// Returns PushOutcomeSkipped for expired subscriptions (HTTP 404 or 410).
func (c *WebPushClient) Send(
	ctx context.Context,
	sub PushSubscriptionInput,
	payload PushNotificationPayload,
	ttlSeconds int,
	topic string,
) (PushOutcome, int, error) {
	if c.config.PublicKey == "" || c.config.PrivateKey == "" {
		return "", 0, errors.New("webpush: VAPID public and private keys must be configured")
	}

	message, err := json.Marshal(payload)
	if err != nil {
		return "", 0, fmt.Errorf("webpush: encode payload: %w", err)
	}

	if ttlSeconds <= 0 {
		ttlSeconds = DefaultPushTTLSeconds
	}

	opts := &webpush.Options{
		HTTPClient:      c.HTTPClient,
		Subscriber:      c.config.Subject,
		TTL:             ttlSeconds,
		Topic:           topic,
		VAPIDPublicKey:  c.config.PublicKey,
		VAPIDPrivateKey: c.config.PrivateKey,
	}

	subscription := &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.PublicKey,
			Auth:   sub.AuthToken,
		},
	}

	resp, err := webpush.SendNotificationWithContext(ctx, message, subscription, opts)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		if status == http.StatusNotFound || status == http.StatusGone {
			return PushOutcomeSkipped, status, nil
		}
		return "", status, &WebPushError{Status: status, Err: err}
	}

	status := 0
	if resp != nil {
		status = resp.StatusCode
	}

	if status == http.StatusNotFound || status == http.StatusGone {
		return PushOutcomeSkipped, status, nil
	}
	if status >= 200 && status < 300 {
		return PushOutcomeSent, status, nil
	}
	if status == 0 || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500 {
		return "", status, &WebPushError{Status: status}
	}

	return PushOutcomeFailed, status, nil
}
