package support

import (
	"context"

	"go.laravel.com/config"
	"go.laravel.com/hash"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// PasswordComplexityRule enforces the production password policy when APP_ENV=production
// and an 8-character minimum in all other environments.
func PasswordComplexityRule() rule.Func {
	return func(ctx context.Context, f validation.Field) error {
		cfg := config.From(ctx)
		if cfg != nil && cfg.App.Env == config.Production {
			return rule.Password.Min(12).MixedCase().Letters().Numbers().Symbols().Validate(ctx, f)
		}
		return rule.Password.Min(8).Validate(ctx, f)
	}
}

// PasswordValidationRules returns the shared password validation rules used by
// registration, password resets, and password updates.
func PasswordValidationRules() []validation.Rule {
	return []validation.Rule{
		rule.Required,
		PasswordComplexityRule(),
		hash.Password,
		rule.Confirmed,
	}
}

// PasswordRulesAttribute returns the HTML data-passwordrules attribute matching the
// active environment's password policy.
func PasswordRulesAttribute(ctx context.Context) string {
	cfg := config.From(ctx)
	if cfg != nil && cfg.App.Env == config.Production {
		return "min:12; required: lower; required: upper; required: digit; required: special;"
	}
	return "min:8"
}
