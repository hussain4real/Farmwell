package webhooks

import (
	"io"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	billingactions "app/actions/billing"
	"app/services"
)

// Paystack handles POST /webhooks/paystack with constant-time HMAC-SHA512 verification
// and idempotent event deduplication via billing_webhook_events.
func Paystack(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc == nil || svc.Paystack == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	var rawBody []byte
	if r.Body != nil {
		var err error
		rawBody, err = io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		if len(rawBody) > maxWebhookBodyBytes {
			return web.Abort(http.StatusRequestEntityTooLarge)
		}
	}

	paystackSig := r.Header.Get("Paystack-Signature")
	legacySig := r.Header.Get("X-Paystack-Signature")
	if !svc.Paystack.VerifyWebhookSignature(rawBody, paystackSig, legacySig, date.Now(r).UTC()) {
		return web.Abort(http.StatusUnauthorized)
	}

	duplicate, err := billingactions.ProcessPaystackWebhook(r, rawBody)
	if err != nil {
		return web.Fail(err)
	}
	if duplicate {
		return web.JSON(map[string]string{"status": "duplicate"})
	}

	return web.JSON(map[string]string{"status": "ok"})
}
