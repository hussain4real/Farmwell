package classifiers

import (
	"context"

	"app/enums"
)

type usageContextKey struct{}

// UsageContext carries attribution metadata attached to AI agent and classification runs.
type UsageContext struct {
	TeamID          *int64
	UserID          *int64
	Feature         enums.AiUsageFeature
	ClassifierClass string
	InvocationID    string
	ConversationID  *string
	Metadata        map[string]any
	SkipUsage       bool
}

// WithUsageContext attaches AI usage attribution metadata to ctx in a goroutine-safe manner.
func WithUsageContext(ctx context.Context, uc UsageContext) context.Context {
	return context.WithValue(ctx, usageContextKey{}, uc)
}

// UsageContextFrom extracts AI usage attribution metadata from ctx, if present.
func UsageContextFrom(ctx context.Context) (UsageContext, bool) {
	uc, ok := ctx.Value(usageContextKey{}).(UsageContext)
	return uc, ok
}
