package bootstrap

import (
	"fmt"

	"go.laravel.com/middleware"
)

// RateLimiters mirrors the named throttle policies from AppServiceProvider,
// FortifyServiceProvider, and routes/webhooks.php.
var RateLimiters = map[string]middleware.Throttle{
	"platform-admin":     middleware.ThrottlePerMinute(20).WithBucket("platform-admin"),
	"phone-send":         middleware.ThrottlePerMinute(10).WithBucket("phone-send"),
	"phone-verify":       middleware.ThrottlePerMinute(5).WithBucket("phone-verify"),
	"ai-assistant":       middleware.ThrottlePerMinute(20).WithBucket("ai-assistant"),
	"ai-generation":      middleware.ThrottlePerMinute(10).WithBucket("ai-generation"),
	"report-generation":  middleware.ThrottlePerMinute(10).WithBucket("report-generation"),
	"report-downloads":   middleware.ThrottlePerMinute(60).WithBucket("report-downloads"),
	"approval-decisions": middleware.ThrottlePerMinute(20).WithBucket("approval-decisions"),
	"invitations":        middleware.ThrottlePerMinute(10).WithBucket("invitations"),
	"whatsapp-webhook":   middleware.ThrottlePerMinute(120).WithBucket("whatsapp-webhook"),
}

// RateLimiter returns a configured throttle middleware by Farmwell limiter name.
func RateLimiter(name string) middleware.Throttle {
	limiter, ok := RateLimiters[name]
	if !ok {
		panic(fmt.Sprintf("bootstrap: unknown rate limiter %q", name))
	}

	return limiter
}
