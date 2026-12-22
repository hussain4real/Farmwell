package auth

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/middleware"
	"app/models"
)

func VerificationNotice(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user != nil && user.HasVerifiedEmail() {
		return redirectAfterAuth(r, user, "/dashboard", http.StatusOK)
	}

	var status any
	if r.HasSession() {
		status = r.Session().Get("status")
	}

	return inertia.Render("auth/VerifyEmail", inertia.Props{
		"status": status,
	})
}

func VerificationResend(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if user.HasVerifiedEmail() {
		return redirectAfterAuth(r, user, "/dashboard", http.StatusNoContent)
	}

	if err := sendVerificationEmail(r, user); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"status": "verification-link-sent"}).WithStatus(http.StatusAccepted)
	}

	r.Session().Flash("status", "verification-link-sent")
	inertia.Flash(r, "status", "verification-link-sent")

	return web.Back()
}

func VerifyEmail(r *web.Request) *web.Response {
	user, err := auth.VerifyEmail[models.User](r)
	switch {
	case errors.Is(err, urls.ErrExpired), errors.Is(err, urls.ErrInvalidSignature), errors.Is(err, auth.ErrInvalidVerificationLink):
		return web.Fail(err)
	case err != nil:
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	target, err := resolveRedirectTarget(r, user, "/dashboard")
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(target + "?verified=1")
}

func sendVerificationEmail(r *web.Request, user *models.User) error {
	if user == nil || user.Email == nil || *user.Email == "" {
		return nil
	}

	return auth.SendVerificationLinkWith(r, user, func(sendCtx context.Context, u *models.User, link string) error {
		if u.Email == nil || *u.Email == "" {
			return nil
		}

		if err := mail.To(mail.Address{Name: u.Name, Email: *u.Email}).
			Queue(sendCtx, auth.VerificationEmail{URL: link}); err != nil {
			return err
		}
		middleware.SignalQueuedWorkAfterCommit(sendCtx)
		return nil
	})
}
