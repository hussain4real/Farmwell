package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	authhandlers "app/handlers/auth"
	appmw "app/middleware"
)

// RegisterAuth registers Fortify-compatible session, verification, password reset,
// TOTP 2FA, WebAuthn passkey, and phone OTP routes.
func RegisterAuth(route *routing.Router, _ *config.Config) {
	route.Middleware(appmw.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", authhandlers.ShowLogin).Name("login")
		route.Post("/login", authhandlers.Login).Name("login.store")

		route.Get("/register", authhandlers.ShowRegister).Name("register")
		route.Post("/register", authhandlers.Register).Name("register.store")

		route.Get("/forgot-password", authhandlers.ShowForgotPassword).Name("password.request")
		route.Post("/forgot-password", authhandlers.SendResetLink).Name("password.email")

		route.Get("/reset-password/{token}", authhandlers.ShowResetPassword).Name("password.reset")
		route.Post("/reset-password", authhandlers.ResetPassword).Name("password.update")

		route.Get("/two-factor-challenge", authhandlers.ShowTwoFactorChallenge).Name("two-factor.login")
		route.Post("/two-factor-challenge", authhandlers.TwoFactorChallenge).Name("two-factor.login.store")

		route.Get("/passkeys/login/options", authhandlers.PasskeyLoginOptions).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("passkeys")).
			Name("passkeys.login.options")
		route.Post("/passkeys/login", authhandlers.PasskeyLogin).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("passkeys")).
			Name("passkeys.login")

		route.Prefix("/login/phone").Name("phone-login.").Group(func(route *routing.Router) {
			route.Get("/", authhandlers.ShowPhoneLogin).Name("show")
			route.Post("/code", authhandlers.SendPhoneCode).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("phone-send")).
				Name("send")
			route.Post("/verify", authhandlers.VerifyPhoneCode).
				Middleware(middleware.ThrottlePerMinute(5).WithBucket("phone-verify")).
				Name("verify")
		})
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", authhandlers.Logout).Name("logout")

		route.Get("/email/verify", authhandlers.VerificationNotice).Name("verification.notice")
		route.Post("/email/verification-notification", authhandlers.VerificationResend).
			Middleware(middleware.ThrottlePerMinute(6).WithBucket("verification-resend")).
			Name("verification.send")
		route.Get("/email/verify/{id}/{hash}", authhandlers.VerifyEmail).
			Middleware(middleware.ThrottlePerMinute(6).WithBucket("verification-verify")).
			Name("verification.verify")

		route.Get("/user/confirm-password", authhandlers.ShowConfirmPassword).Name("password.confirm")
		route.Post("/user/confirm-password", authhandlers.ConfirmPassword).
			Middleware(middleware.ThrottlePerMinute(6).WithBucket("password-confirm")).
			Name("password.confirm.store")
		route.Get("/user/confirmed-password-status", authhandlers.ConfirmedPasswordStatus).
			Name("password.confirmation")

		route.Middleware(appmw.RequirePasswordConfirmation{}).Group(func(route *routing.Router) {
			route.Post("/user/two-factor-authentication", authhandlers.EnableTwoFactor).
				Name("two-factor.enable")
			route.Post("/user/confirmed-two-factor-authentication", authhandlers.ConfirmTwoFactor).
				Name("two-factor.confirm")
			route.Delete("/user/two-factor-authentication", authhandlers.DisableTwoFactor).
				Name("two-factor.disable")
			route.Get("/user/two-factor-qr-code", authhandlers.TwoFactorQRCode).
				Name("two-factor.qr-code")
			route.Get("/user/two-factor-secret-key", authhandlers.TwoFactorSecretKey).
				Name("two-factor.secret-key")
			route.Get("/user/two-factor-recovery-codes", authhandlers.TwoFactorRecoveryCodes).
				Name("two-factor.recovery-codes")
			route.Post("/user/two-factor-recovery-codes", authhandlers.RegenerateTwoFactorRecoveryCodes).
				Name("two-factor.regenerate-recovery-codes")

			route.Get("/user/passkeys", authhandlers.ListPasskeys).
				Name("passkeys.index")
			route.Get("/user/passkeys/options", authhandlers.PasskeyRegisterOptions).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("passkeys")).
				Name("passkeys.register.options")
			route.Post("/user/passkeys", authhandlers.StorePasskey).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("passkeys")).
				Name("passkeys.store")
			route.Delete("/user/passkeys/{passkey}", authhandlers.DestroyPasskey).
				Name("passkeys.destroy")
		})
	})
}
