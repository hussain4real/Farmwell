package webhooks

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	appmiddleware "app/middleware"
	"app/models"
	"app/services"
)

const maxWebhookBodyBytes = 2 << 20

// Verify handles GET /webhooks/whatsapp for Meta webhook subscription challenges.
func Verify(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc == nil || !svc.WhatsAppConfig.Enabled {
		return web.Abort(http.StatusNotFound)
	}

	q := r.URL.Query()
	mode := firstQueryParam(q, "hub.mode", "hub_mode")
	verifyToken := firstQueryParam(q, "hub.verify_token", "hub_verify_token")
	challenge := firstQueryParam(q, "hub.challenge", "hub_challenge")

	if !services.VerifyWhatsAppWebhookChallenge(mode, verifyToken, svc.WhatsAppConfig.VerifyToken) {
		return web.Abort(http.StatusForbidden)
	}

	return web.Text(challenge).WithHeader("Content-Type", "text/plain")
}

// Receive handles POST /webhooks/whatsapp with constant-time HMAC-SHA256 verification
// and idempotent wamid deduplication before dispatching ProcessWhatsappAssistantMessage.
func Receive(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc == nil || !svc.WhatsAppConfig.Enabled {
		return web.Abort(http.StatusNotFound)
	}

	var rawBody []byte
	if r.Body != nil {
		var err error
		rawBody, err = io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes))
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
	}

	signature := r.Header.Get("X-Hub-Signature-256")
	if !services.VerifyWhatsAppWebhookSignature(rawBody, signature, svc.WhatsAppConfig.AppSecret) {
		return web.Abort(http.StatusForbidden)
	}

	var payload struct {
		Entry []struct {
			Changes []struct {
				Field string `json:"field"`
				Value struct {
					Metadata struct {
						PhoneNumberID string `json:"phone_number_id"`
					} `json:"metadata"`
					Messages []map[string]any `json:"messages"`
					Statuses []map[string]any `json:"statuses"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if len(rawBody) > 0 {
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			return web.Abort(http.StatusBadRequest)
		}
	}

	now := date.Now(r).UTC()
	dispatched := false

	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			messages := change.Value.Messages
			statuses := change.Value.Statuses

			if len(messages) == 0 && len(statuses) == 0 {
				slog.WarnContext(r, "WhatsApp webhook received change without messages or statuses.",
					"field", change.Field,
					"phone_number_id", change.Value.Metadata.PhoneNumberID,
				)
			}

			for _, message := range messages {
				if message == nil {
					continue
				}

				wamid, _ := message["id"].(string)
				waID := services.ResolveWhatsAppSenderID(message)
				msgType, _ := message["type"].(string)
				if msgType == "" {
					msgType = "unknown"
				}

				if wamid == "" || waID == "" {
					slog.WarnContext(r, "WhatsApp webhook skipped message without wamid or sender.",
						"type", msgType,
						"has_id", wamid != "",
						"has_from", waID != "",
					)
					continue
				}

				inserted, err := db.Table("whatsapp_inbound_events").InsertOrIgnore(r, db.Values{
					"wamid":        wamid,
					"wa_id":        waID,
					"message_type": msgType,
					"status":       "queued",
					"created_at":   now,
					"updated_at":   now,
				})
				if err != nil {
					return web.Fail(err)
				}

				if inserted == 1 {
					event, err := model.Query[models.WhatsappInboundEvent]().
						WhereEq("wamid", wamid).
						First(r)
					if err != nil {
						return web.Fail(err)
					}

					if _, err := queue.Dispatch(r, jobs.ProcessWhatsappAssistantMessage{
						EventID: event.ID,
						Payload: message,
					}); err != nil {
						_, _ = db.Table("whatsapp_inbound_events").WhereEq("id", event.ID).Delete(r)
						return web.Fail(err)
					}
					dispatched = true
				}
			}
		}
	}

	res := web.JSON(map[string]string{"status": "ok"})
	if dispatched {
		res.WithHeader(appmiddleware.WakeQueueHeader, "1")
	}

	return res
}

func firstQueryParam(q url.Values, keys ...string) string {
	for _, k := range keys {
		if v := q.Get(k); v != "" {
			return v
		}
	}
	return ""
}
