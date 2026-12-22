package auth

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/middleware"
	"app/models"
	"app/support"
)

type ForgotPasswordForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
	)
}

type ResetPasswordForm struct {
	Token    string `json:"token"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *ResetPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, support.PasswordValidationRules()...),
	)
}

func ShowForgotPassword(r *web.Request) *web.Response {
	var status any
	if r.HasSession() {
		status = r.Session().Get("status")
	}

	return inertia.Render("auth/ForgotPassword", inertia.Props{
		"status": status,
	})
}

func SendResetLink(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = auth.SendResetLinkWith[models.User](
		r,
		form.Email,
		func(ctx context.Context, user *models.User, link string) error {
			if user.Email == nil || *user.Email == "" {
				return nil
			}

			if err := mail.To(mail.Address{Name: user.Name, Email: *user.Email}).
				Queue(ctx, auth.ResetPasswordEmail{URL: link}); err != nil {
				return err
			}
			middleware.SignalQueuedWorkAfterCommit(ctx)
			return nil
		},
	)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "A reset link will be sent if the account exists.")

	return web.Back()
}

func ShowResetPassword(r *web.Request) *web.Response {
	return inertia.Render("auth/ResetPassword", inertia.Props{
		"token":         r.PathValue("token"),
		"email":         r.URL.Query().Get("email"),
		"passwordRules": support.PasswordRulesAttribute(r),
	})
}

func ResetPassword(r *web.Request) *web.Response {
	form, err := r.Validate[ResetPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "Your password has been reset.")

	return web.Redirect("/login?method=email")
}
